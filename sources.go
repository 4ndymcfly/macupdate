package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type status int

const (
	stRunning status = iota
	stOK
	stPending
	stWarn
	stFail
	stOff // el programa no está instalado: no es un fallo
)

// item es una actualización pendiente.
type item struct {
	comp, name, old, new string
	id                   string // solo App Store
	kind                 string // formula, cask, mas o vacío
	greedy               bool   // salió en la consulta --greedy-auto-updates
	manual               bool   // solo aviso: se instala a mano
}

// result es lo que devuelve la consulta de un componente.
type result struct {
	comp  string
	st    status
	text  string
	items []item
	logs  []string
	dur   time.Duration
}

type component struct {
	id, label string
	query     func(*runner) result
}

// El orden es el de las tarjetas: tres por fila.
var components = []component{
	{"brew", "Homebrew", queryBrew},
	{"mas", "App Store", queryMas},
	{"claude", "Claude", queryClaude},
	{"tm", "Time Machine", queryTM},
	{"macos", "macOS", queryMacOS},
	{"codex", "Codex", queryCodex},
}

// --- Ejecución (solo consultas) ---------------------------------------------

const queryLimit = 120 * time.Second

var errNotReadOnly = textErr("orden bloqueada: no es una consulta")

// readOnly es la lista cerrada de consultas. Lo que cambia algo está en mutating.
func readOnly(args []string) bool {
	if len(args) < 2 {
		return false
	}
	if len(args) == 2 && args[1] == "--version" {
		return slices.Contains([]string{"claude", "codex"}, filepath.Base(args[0]))
	}
	switch strings.Join(args, " ") {
	case "go env GOCACHE", "brew autoremove --dry-run", "brew cleanup --prune=all --dry-run", "tmutil status":
		return true
	}
	switch args[0] + " " + args[1] {
	case "brew outdated", "brew list", "brew info", "mas outdated", "mas list", "npm view", "pgrep -f", "lsof -nP",
		"plutil -extract", "lsappinfo find", "lsappinfo info", "ps -o",
		"softwareupdate -l", "sw_vers -productVersion", "tmutil listlocalsnapshotdates":
		return true
	}
	return false
}

// runner ejecuta consultas y guarda lo que ha hecho para el panel de registro.
type runner struct {
	ctx    context.Context
	config string // archivo con las listas de casks
	home   string
	exec   func(ctx context.Context, args []string) (stdout, stderr string, code int, err error)
	mu     sync.Mutex
	logs   []string
}

func (r *runner) run(args ...string) (string, int, error) {
	out, _, code, err := r.runBoth(args...)
	return out, code, err
}

// runBoth devuelve también stderr, para las órdenes que responden por ahí.
func (r *runner) runBoth(args ...string) (string, string, int, error) {
	if !readOnly(args) {
		return "", "", -1, errNotReadOnly
	}
	ctx, cancel := context.WithTimeout(r.ctx, queryLimit)
	defer cancel()
	out, errOut, code, err := r.exec(ctx, args)
	lines := []string{fmt.Sprintf(tr("$ %s  (código %d)"), strings.Join(args, " "), code)}
	for _, l := range strings.Split(strings.TrimSpace(out+"\n"+errOut), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, "  "+l)
		}
	}
	if err != nil {
		lines = append(lines, "  "+err.Error())
	}
	r.mu.Lock()
	r.logs = append(r.logs, lines...)
	r.mu.Unlock()
	return out, errOut, code, err
}

func execCommand(ctx context.Context, args []string) (string, string, int, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	// Sin esto, brew podría actualizar sus índices y mas reindexar Spotlight.
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "MAS_NO_AUTO_INDEX=1", "HOMEBREW_NO_COLOR=1")
	cmd.WaitDelay = 2 * time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.String(), errOut.String(), -1, fmt.Errorf(tr("interrumpida: %w"), ctx.Err())
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), errOut.String(), exit.ExitCode(), nil // el código lo valora quien llama
	}
	if err != nil {
		return "", "", -1, err
	}
	return out.String(), errOut.String(), 0, nil
}

// --- Homebrew ---------------------------------------------------------------

var brewLine = regexp.MustCompile(`^(\S+) \((.*)\) (?:<|!=) (\S.*)$`)

func parseBrew(out string) (items []item, unknown []string) {
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if m := brewLine.FindStringSubmatch(l); m != nil {
			items = append(items, item{comp: "brew", name: clean(m[1]), old: clean(m[2]), new: clean(m[3])})
		} else {
			unknown = append(unknown, l)
		}
	}
	return
}

func queryBrew(r *runner) result {
	res := result{comp: "brew"}
	src, err := readConfig(r.config)
	if err != nil {
		return fail(res, tr("no se pudo leer la configuración: ")+err.Error())
	}
	greedy, manual := caskList(src, "GREEDY_CASKS"), caskList(src, "MANUAL_CASKS")

	var lists [3][]item
	var errs [3]error
	outdated := func(i int, named bool, args ...string) {
		out, code, err := r.run(append([]string{"brew", "outdated", "--verbose"}, args...)...)
		found, unknown := parseBrew(out)
		// Con nombres explícitos, brew devuelve 1 si alguno está pendiente.
		switch {
		case err != nil:
			errs[i] = err
		case code != 0 && !(named && code == 1 && len(found) > 0):
			errs[i] = fmt.Errorf(tr("brew outdated devolvió %d"), code)
		case len(unknown) > 0:
			errs[i] = fmt.Errorf(tr("línea no reconocida: %s"), unknown[0])
		}
		lists[i] = found
	}
	var wg sync.WaitGroup
	wg.Go(func() { outdated(0, false, "--formula") })
	wg.Go(func() { outdated(1, false, "--cask") })
	wg.Go(func() {
		out, code, err := r.run("brew", "list", "--cask", "-1")
		if err != nil || code != 0 {
			errs[2] = errors.New(tr("no se pudieron listar los casks"))
			return
		}
		args := []string{"--cask", "--greedy-auto-updates"}
		for _, c := range strings.Fields(out) {
			if slices.Contains(greedy, c) {
				args = append(args, c)
			}
		}
		if len(args) > 2 {
			outdated(2, true, args...)
		}
	})
	wg.Wait()

	// Un cask puede salir en la consulta normal y en la greedy: cuenta una vez.
	seen := map[string]bool{}
	for i, l := range lists {
		for _, it := range l {
			key := fmt.Sprint(i == 0, it.name)
			if seen[key] {
				continue
			}
			seen[key] = true
			it.kind = "formula"
			if i > 0 {
				it.kind = "cask"
				it.greedy = i == 2
			}
			it.manual = i > 0 && slices.Contains(manual, it.name)
			res.items = append(res.items, it)
		}
	}
	if err := errors.Join(errs[:]...); err != nil {
		return fail(res, strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	if t := indexTime(r.home); len(res.items) == 0 && !t.IsZero() && stale(t) {
		res.st, res.text = stWarn, tr("lista ")+ago(t)+tr(": puede haber novedades")
		return res
	}
	return pendingOr(res, tr("al día"))
}

// --- App Store --------------------------------------------------------------

var masLine = regexp.MustCompile(`^\s*(\d+)\s+(.+?)\s+\((.*) -> (.*)\)\s*$`)

func queryMas(r *runner) result {
	res := result{comp: "mas"}
	out, code, err := r.run("mas", "outdated")
	if errors.Is(err, exec.ErrNotFound) {
		return off(res, tr("falta mas: brew install mas"))
	}
	if err != nil || code != 0 {
		return fail(res, tr("no se pudo consultar"))
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		m := masLine.FindStringSubmatch(l)
		if m == nil {
			return fail(res, tr("respuesta no reconocida"))
		}
		res.items = append(res.items, item{comp: "mas", kind: "mas", id: m[1], name: clean(m[2]), old: clean(m[3]), new: clean(m[4])})
	}
	return pendingOr(res, tr("al día"))
}

// --- CLIs de IA -------------------------------------------------------------

var verRe = regexp.MustCompile(`\d+(?:\.\d+)+`)

func (r *runner) version(args ...string) string {
	out, code, err := r.run(args...)
	if err != nil || code != 0 {
		return ""
	}
	return verRe.FindString(out)
}

func queryClaude(r *runner) result {
	return queryCLI(r, "claude", "claude", "@anthropic-ai/claude-code")
}

func queryCodex(r *runner) result {
	res := queryCLI(r, "codex", "codex", "@openai/codex")
	bin := filepath.Join(r.home, ".codex/packages/app-server-daemon/current/bin/codex")
	if res.st == stFail || res.st == stOff {
		return res
	}
	if _, err := os.Stat(bin); err != nil {
		return res // sin servidor instalado
	}
	cli, srv := r.version("codex", "--version"), r.version(bin, "--version")
	if srv == "" {
		res.st, res.text = stWarn, tr("versión del servidor desconocida")
	} else if srv != cli {
		res.items = append(res.items, item{comp: "codex", name: tr("codex (servidor)"), old: srv, new: cli})
		res = pendingOr(res, "")
	}
	return res
}

func queryCLI(r *runner, id, bin, pkg string) result {
	res := result{comp: id}
	if _, _, err := r.run(bin, "--version"); errors.Is(err, exec.ErrNotFound) {
		return off(res, tr("no está instalado"))
	}
	var have, latest string
	var wg sync.WaitGroup
	wg.Go(func() { have = r.version(bin, "--version") })
	wg.Go(func() { latest = r.version("npm", "view", pkg, "version") })
	wg.Wait()
	switch {
	case have == "":
		return fail(res, tr("no responde"))
	case latest == "":
		res.st, res.text = stWarn, have+tr(" · sin saber si hay nueva")
		return res
	case have != latest:
		res.items = []item{{comp: id, name: id, old: have, new: latest}}
	}
	return pendingOr(res, have+tr(" · al día"))
}

// --- macOS y Time Machine ---------------------------------------------------

var macLine = regexp.MustCompile(`(?m)^\s*Title: ([^,]+), Version: ([^,]+),`)

func queryMacOS(r *runner) result {
	res := result{comp: "macos"}
	var have, out, errOut string
	var code int
	var err error
	var wg sync.WaitGroup
	wg.Go(func() { have = r.version("sw_vers", "-productVersion") })
	wg.Go(func() { out, errOut, code, err = r.runBoth("softwareupdate", "-l") })
	wg.Wait()
	if err != nil || code != 0 {
		return fail(res, tr("no se pudo consultar"))
	}
	for _, m := range macLine.FindAllStringSubmatch(out, -1) {
		res.items = append(res.items, item{comp: "macos", name: clean(m[1]), old: have, new: clean(m[2]), manual: true})
	}
	// Que no haya títulos no basta: tiene que decir que no hay nada (sale por stderr).
	if len(res.items) == 0 && !strings.Contains(out+errOut, "No new software available") {
		return fail(res, tr("respuesta no reconocida"))
	}
	return pendingOr(res, have+tr(" · al día"))
}

var snapLine = regexp.MustCompile(`(?m)^\d{4}-\d{2}-\d{2}-\d{6}`)

func queryTM(r *runner) result {
	res := result{comp: "tm"}
	out, code, err := r.run("tmutil", "listlocalsnapshotdates", "/")
	if err != nil || code != 0 {
		return fail(res, tr("no se pudo consultar"))
	}
	if n := len(snapLine.FindAllString(out, -1)); n > 0 {
		res.st, res.text = stPending, plural(n, tr("snapshot local"), tr("snapshots locales"))
		return res
	}
	res.st, res.text = stOK, tr("sin snapshots locales")
	return res
}

func fail(res result, text string) result {
	res.st, res.text = stFail, text
	return res
}

func off(res result, text string) result {
	res.st, res.text = stOff, text
	return res
}

func pendingOr(res result, ok string) result {
	res.st, res.text = stOK, ok
	if n := len(res.items); n > 0 {
		res.st, res.text = stPending, plural(n, tr("pendiente"), tr("pendientes"))
	}
	return res
}

// query ejecuta un componente con su propio registro y cronómetro.
func query(ctx context.Context, c component, config string) result {
	r := newRunner(ctx, config)
	t0 := time.Now()
	res := c.query(r)
	res.dur, res.logs = time.Since(t0), r.logs
	return res
}

func newRunner(ctx context.Context, config string) *runner {
	home, _ := os.UserHomeDir()
	return &runner{ctx: ctx, config: config, home: home, exec: execCommand}
}
