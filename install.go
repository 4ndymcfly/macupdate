package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// Instalación real de Homebrew, con las mismas reglas que macupdate.sh:
// preguntar antes de cerrar una app de primer plano, cerrar y recargar las de la
// barra de menús, comprobar la versión, y compartir bloqueo, log e historial.

const (
	upgradeLimit = 30 * time.Minute
	tuiVersion   = "panel 2.0.0"
)

// Tiempos de espera; las pruebas los acortan.
var (
	quitWait   = 20 * time.Second
	openWait   = 10 * time.Second
	launchWait = 5 * time.Second
	pollEvery  = 500 * time.Millisecond
)

// mutating es la lista cerrada de órdenes que cambian algo.
func mutating(args []string) bool {
	switch strings.Join(args, " ") {
	case "claude --bare update", "codex update", "codex app-server daemon update",
		"brew autoremove", "brew cleanup --prune=all", "npm cache verify", "go clean -cache", "sudo tmutil deletelocalsnapshots /":
		return true
	}
	switch {
	case len(args) == 4 && args[0] == "sudo": // con los snapshots, lo único que se ejecuta como administrador
		return args[1] == "mas" && args[2] == "upgrade" && regexp.MustCompile(`^\d+$`).MatchString(args[3])
	case len(args) == 2 && args[0] == "brew" && args[1] == "update":
		return true
	case len(args) >= 4 && args[0] == "brew" && (args[1] == "fetch" || args[1] == "upgrade"):
		// Siempre un paquete concreto: nunca «brew upgrade» a secas
		return (args[2] == "--cask" || args[2] == "--formula") && !strings.HasPrefix(args[len(args)-1], "-")
	case len(args) == 3 && args[0] == "osascript" && args[1] == "-e":
		return strings.HasPrefix(args[2], "quit app ")
	case len(args) == 3 && args[0] == "open" && args[1] == "-g":
		return strings.HasPrefix(args[2], "/")
	case len(args) == 3 && args[0] == "launchctl":
		return args[1] == "kickstart"
	}
	return false
}

func brewEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(s string) bool { return strings.HasPrefix(s, "SUDO_ASKPASS=") })
	return append(env,
		"HOMEBREW_NO_AUTO_UPDATE=1", // se instala justo lo que se ha enseñado
		"HOMEBREW_NO_ASK=1",         // con terminal, brew preguntaría y se quedaría esperando
		"HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_INSTALL_CLEANUP=1", "NONINTERACTIVE=1")
}

// --- Apps -------------------------------------------------------------------

type appState struct {
	path string
	kind string // "", UIElement o Foreground; vacío si no está abierta
}

func (a appState) name() string { return strings.TrimSuffix(filepath.Base(a.path), ".app") }

type job struct {
	item
	greedy bool
	apps   []appState
	admin  bool // puede pedir autorización
	host   bool // el panel se ejecuta dentro de esta app
	close  bool // autorizado a cerrar sus apps de primer plano
	err    string
	ok     bool // actualizado y con la versión comprobada
}

// asks dice qué app de primer plano hay que cerrar, si la hay.
func (j job) asks() string {
	for _, a := range j.apps {
		if a.kind == "Foreground" {
			return a.name()
		}
	}
	return ""
}

func shellQuoted(config, name string) []string {
	m := regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(name) + `=\((.*?)\)$`).FindStringSubmatch(uncomment(config))
	if m == nil {
		return nil
	}
	var out []string
	for _, q := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1) {
		out = append(out, q[1])
	}
	return out
}

type installer struct {
	r      *runner // consultas
	src    string  // texto del archivo de configuración
	log    io.Writer
	emit   func(any)
	closed func() bool // se ha cerrado la ventana; puede faltar
	stop   func() bool
	pids   func(app string) []int
}

func (in *installer) running(app string) []int {
	if in.pids != nil {
		return in.pids(app)
	}
	out, _, _ := in.r.run("pgrep", "-f", regexp.QuoteMeta(app)+"/Contents/MacOS/")
	var ids []int
	for _, f := range strings.Fields(out) {
		if n, err := strconv.Atoi(f); err == nil && n != os.Getpid() {
			ids = append(ids, n)
		}
	}
	return ids
}

func (in *installer) appKind(app string, pid int) string {
	for _, k := range []string{"LSUIElement", "LSBackgroundOnly"} {
		if out, _, _ := in.r.run("plutil", "-extract", k, "raw", "-o", "-", app+"/Contents/Info.plist"); strings.TrimSpace(out) == "true" {
			return "UIElement"
		}
	}
	asn, _, _ := in.r.run("lsappinfo", "find", fmt.Sprintf("pid=%d", pid))
	if asn = strings.TrimSpace(asn); asn != "" {
		out, _, _ := in.r.run("lsappinfo", "info", "-only", "ApplicationType", asn)
		if strings.Contains(out, `"UIElement"`) || strings.Contains(out, `"BackgroundOnly"`) {
			return "UIElement"
		}
	}
	return "Foreground"
}

// ancestors son los programas de los que cuelga el panel (el terminal, entre ellos).
func (in *installer) ancestors() []string {
	var out []string
	for pid, n := os.Getppid(), 0; pid > 1 && n < 20; n++ {
		s, code, err := in.r.run("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid))
		f := strings.SplitN(strings.TrimSpace(s), " ", 2)
		if err != nil || code != 0 || len(f) < 2 {
			break
		}
		out = append(out, strings.TrimSpace(f[1]))
		if pid, err = strconv.Atoi(f[0]); err != nil {
			break
		}
	}
	return out
}

// inspect prepara un paquete: qué apps instala, si están abiertas y qué pedirá.
func (in *installer) inspect(it item, parents []string) job {
	j := job{item: it, greedy: it.greedy, admin: it.comp == "mas"}
	if it.kind != "cask" {
		return j
	}
	info, err := caskInfo(in.r, it.name)
	if err != nil {
		j.err = err.Error()
		return j
	}
	j.admin = info.admin
	paths := info.apps
	for _, e := range shellQuoted(in.src, "PKG_APPS") {
		if c, p, ok := strings.Cut(e, ":"); ok && c == it.name {
			paths = append(paths, p)
		}
	}
	for _, p := range paths {
		a := appState{path: p}
		if ids := in.running(p); len(ids) > 0 {
			a.kind = in.appKind(p, ids[0])
		}
		j.apps = append(j.apps, a)
		for _, up := range parents {
			j.host = j.host || strings.HasPrefix(up, p+"/")
		}
	}
	return j
}

// --- Eventos hacia el panel -------------------------------------------------

type (
	evPhase struct { // idx es la posición en la lista de trabajos
		idx   int
		phase phase
		text  string
	}
	evBytes struct {
		idx        int
		got, total int64
	}
	evLog  []string
	evFrac struct { // avance de la descarga, de 0 a 1
		idx  int
		frac float64
	}
	evDone struct {
		ok, warns, fails int
		restart          []string
		dur              time.Duration
		stopped          bool
		freed            int64 // medido en el disco, solo al limpiar
		err              string
	}
)

type phase int

const (
	phWait phase = iota
	phDownload
	phInstall
	phDone
	phSkipped
	phFailed
)

func (in *installer) logf(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	fmt.Fprintln(in.log, s)
	in.emit(evLog(strings.Split(s, "\n")))
}

func (in *installer) stopWhy() string {
	if in.closed != nil && in.closed() {
		return tr("se cerró la ventana")
	}
	return tr("parada a petición tuya")
}

func (in *installer) sub(icon, name, msg string) { in.logf("   %s %-22s %s", icon, name, msg) }

// record deja en el log una consulta, con el mismo formato que macupdate.
func (in *installer) record(out string, code int, args ...string) {
	if out = strings.TrimSpace(out); out == "" {
		out = tr("(sin salida)")
	}
	in.logf(tr("--- consulta: %s (código %d) ---\n%s"), strings.Join(args, " "), code, out)
}

// --- Ejecución --------------------------------------------------------------

var (
	progressRe = regexp.MustCompile(`^\S+ (.+?)\s+(?:#+\s+)?(?:Downloading|Downloaded|Verifying|Verified)\s+([\d.]+)([KMGT]?B)/\s*([\d.]+)([KMGT]?B)`)
	percentRe  = regexp.MustCompile(`^[^A-Za-z]*?(\d+(?:\.\d+)?)%`)
	cursorHome = regexp.MustCompile(`\x1b\[[01]?G`)
	spinnerRe  = regexp.MustCompile(`^[⠀-⣿]`)
)

func toBytes(n, unit string) int64 {
	f, _ := strconv.ParseFloat(n, 64)
	return int64(f * map[string]float64{"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}[unit])
}

// screen convierte lo que brew pinta en un terminal en líneas limpias y avance.
type screen struct {
	mu    sync.Mutex
	part  string
	lines []string
	sizes map[string][2]int64
	pct   float64
}

func (s *screen) feed(b string) (changed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.part += cursorHome.ReplaceAllString(b, "\r") // mas repinta la línea así
	for {
		i := strings.IndexAny(s.part, "\r\n")
		if i < 0 {
			return
		}
		l := strings.TrimSpace(clean(s.part[:i]))
		s.part = s.part[i+1:]
		if m := progressRe.FindStringSubmatch(l); m != nil {
			if s.sizes == nil {
				s.sizes = map[string][2]int64{}
			}
			s.sizes[strings.TrimSpace(m[1])] = [2]int64{toBytes(m[2], m[3]), toBytes(m[4], m[5])}
			changed = true
		}
		if m := percentRe.FindStringSubmatch(l); m != nil {
			s.pct, _ = strconv.ParseFloat(m[1], 64)
			changed = true
			continue
		}
		if l == "" || spinnerRe.MatchString(l) || (len(s.lines) > 0 && s.lines[len(s.lines)-1] == l) {
			continue // fotogramas de animación
		}
		s.lines = append(s.lines, regexp.MustCompile(` {3,}`).ReplaceAllString(l, "  "))
		changed = true
	}
}

func (s *screen) percent() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pct
}

func (s *screen) add(l string) {
	s.mu.Lock()
	s.lines = append(s.lines, l)
	s.mu.Unlock()
}

func (s *screen) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.lines, "\n")
}

func (s *screen) bytes() (got, total int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.sizes {
		got, total = got+v[0], total+v[1]
	}
	return
}

// act ejecuta una orden que cambia algo. brew recibe un pseudoterminal como
// salida, porque solo así dice cuánto ha descargado.
func (in *installer) act(ctx context.Context, watch func(*screen), args ...string) (string, int) {
	if !mutating(args) {
		in.logf(tr("--- salida de: %s (código -1) ---\nError: orden no permitida"), strings.Join(args, " "))
		return "", -1
	}
	ctx, cancel := context.WithTimeout(ctx, upgradeLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = brewEnv()
	// Sesión propia, sin terminal de control: el Apple Watch autoriza sudo igual y,
	// si no responde, sudo falla en vez de escribir «Password:» sobre el panel o
	// quedarse con el teclado. SUDO_ASKPASS no sirve: pam_watchid se inhibe con él.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	sc := &screen{}
	var err error
	if master, slave, perr := pty.Open(); watch != nil && perr == nil {
		pty.Setsize(slave, &pty.Winsize{Rows: 50, Cols: 160})
		cmd.Stdout, cmd.Stderr = slave, slave
		if err = cmd.Start(); err == nil {
			slave.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				buf := make([]byte, 8192)
				var rest []byte
				for {
					n, rerr := master.Read(buf)
					rest = append(rest, buf[:n]...)
					rest = cursorHome.ReplaceAll(rest, []byte("\r"))
					if i := bytes.LastIndexAny(rest, "\r\n"); i >= 0 { // nunca partir un carácter
						if sc.feed(string(rest[:i+1])) {
							watch(sc)
						}
						rest = rest[i+1:]
					}
					if rerr != nil {
						sc.feed(string(rest) + "\n")
						return
					}
				}
			}()
			err = cmd.Wait()
			select { // un hijo que siga vivo no debe bloquear el panel
			case <-done:
			case <-time.After(3 * time.Second):
			}
			go master.Close() // si alguien retiene el terminal, no se espera por él
		} else {
			slave.Close()
			master.Close()
		}
	} else {
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err = cmd.Run()
		sc.feed(out.String() + "\n")
	}
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		code = -1
		sc.add("Error: " + err.Error())
	}
	if ctx.Err() == context.DeadlineExceeded {
		code = 124
		sc.add(tr("Tiempo máximo agotado"))
	}
	out := sc.text()
	in.logf(tr("--- salida de: %s (código %d) ---\n%s"), strings.Join(args, " "), code, out)
	return out, code
}

func (in *installer) wait(d time.Duration, ok func() bool) bool {
	for end := time.Now().Add(d); ; time.Sleep(pollEvery) {
		if ok() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

func (in *installer) quit(ctx context.Context, app string) bool {
	id, code, _ := in.r.run("plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", app+"/Contents/Info.plist")
	target := fmt.Sprintf("quit app id %q", strings.TrimSpace(id))
	if code != 0 || strings.TrimSpace(id) == "" {
		target = fmt.Sprintf("quit app %q", appState{path: app}.name())
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	in.act(ctx, nil, "osascript", "-e", target)
	return in.wait(quitWait, func() bool { return len(in.running(app)) == 0 })
}

// upgrade actualiza un paquete y deja sus apps como estaban.
func (in *installer) upgrade(ctx context.Context, i int, j *job) (lv level, restart string) {
	switch j.comp {
	case "mas":
		return in.upgradeMas(ctx, i, j), ""
	case "claude", "codex":
		return in.upgradeCLI(ctx, i, j)
	}
	set := func(p phase, text string) { in.emit(evPhase{i, p, text}) }
	skip := func(msg string) (level, string) {
		in.sub("⚠", j.name, msg)
		set(phSkipped, msg)
		return lvWarn, ""
	}
	if j.err != "" {
		return skip(tr("omitida: ") + j.err)
	}
	if j.host {
		return skip(tr("omitida: el panel se ejecuta dentro de esta app (actualízala desde otro terminal)"))
	}
	watch := func(s *screen) {
		if got, total := s.bytes(); total > 0 {
			in.emit(evBytes{i, got, total})
		}
	}
	kind := "--" + j.kind
	// 1. Descargar con la app todavía abierta
	set(phDownload, "")
	if j.kind == "cask" {
		if _, code := in.act(ctx, watch, "brew", "fetch", kind, j.name); code != 0 {
			in.sub("✘", j.name, tr("no se pudo descargar"))
			set(phFailed, tr("no se pudo descargar"))
			return lvFail, ""
		}
	}
	// 2. Cerrar lo que esté abierto ahora (puede haber cambiado desde la pregunta)
	var reopen, closed []appState
	var before []int
	giveUp := func(msg string) (level, string) {
		lv, _ := skip(msg)
		in.reopen(ctx, reopen)
		return lv, ""
	}
	for _, a := range j.apps {
		ids := in.running(a.path)
		if len(ids) == 0 {
			a.kind = ""
			closed = append(closed, a)
			continue
		}
		a.kind = in.appKind(a.path, ids[0])
		if a.kind == "Foreground" && !j.close {
			return giveUp(tr("omitida: ") + a.name() + tr(" está abierta"))
		}
		set(phInstall, tr("cerrando ")+a.name())
		if !in.quit(ctx, a.path) {
			return giveUp(tr("omitida: ") + a.name() + tr(" no se ha cerrado"))
		}
		in.logf(tr("cerrada para actualizar: %s (%s)"), a.path, a.kind)
		reopen = append(reopen, a)
		before = append(before, ids...)
	}
	// 3. Instalar
	text := tr("instalando")
	if j.admin {
		text = tr("instalando · autoriza si lo pide")
	}
	if j.kind == "cask" {
		set(phInstall, text)
	}
	installing := j.kind == "cask"
	args := []string{"brew", "upgrade", kind}
	if j.greedy {
		args = append(args, "--greedy-auto-updates")
	}
	_, code := in.act(ctx, func(s *screen) {
		if !installing {
			watch(s)
			if strings.Contains(s.text(), "==> Pouring") {
				installing = true
				set(phInstall, text)
			}
		}
	}, append(args, j.name)...)
	// 4. Comprobar la versión instalada
	switch {
	case code != 0:
		lv = lvFail
		in.sub("✘", j.name, tr("no se pudo actualizar"))
		set(phFailed, tr("no se pudo actualizar"))
	default:
		q := []string{"brew", "list", kind, "--versions", j.name}
		have, qcode, _ := in.r.run(q...)
		in.record(have, qcode, q...)
		if slices.Contains(strings.Fields(have), j.new) {
			in.done(i, j, j.new)
		} else {
			lv = lvWarn
			msg := tr("versión sin confirmar (instalado: ") + strings.TrimSpace(have) + ")"
			in.sub("⚠", j.name, msg)
			set(phFailed, msg)
		}
	}
	// 5. Cada app vuelve a su estado de antes, aunque haya fallado
	if lv2 := in.closeLaunched(ctx, *j, closed); lv2 > lv {
		lv = lv2
	}
	if lv2 := in.reopen(ctx, reopen); lv2 > lv {
		lv = lv2
	}
	for _, pid := range before {
		if syscall.Kill(pid, 0) == nil && len(j.apps) > 0 {
			restart = j.apps[0].name()
		}
	}
	return
}

func (in *installer) reopen(ctx context.Context, apps []appState) (lv level) {
	for _, a := range apps {
		up := func() bool { return len(in.running(a.path)) > 0 }
		if up() { // algunos instaladores la relanzan
			continue
		}
		if _, err := os.Stat(a.path); err != nil {
			in.sub("⚠", a.name(), tr("no se pudo reabrir (ya no está en ")+filepath.Dir(a.path)+")")
			lv = lvWarn
			continue
		}
		in.act(ctx, nil, "open", "-g", a.path)
		switch {
		case !in.wait(openWait, up):
			in.sub("⚠", a.name(), tr("no se pudo reabrir (ábrela a mano)"))
			lv = lvWarn
		case a.kind == "UIElement":
			in.sub("↺", a.name(), tr("cargada de nuevo en la barra de menús"))
		default:
			in.sub("↺", a.name(), tr("reabierta"))
		}
	}
	return
}

func (in *installer) closeLaunched(ctx context.Context, j job, closed []appState) (lv level) {
	launched := func() bool {
		return slices.ContainsFunc(closed, func(a appState) bool { return len(in.running(a.path)) > 0 })
	}
	pkg := slices.ContainsFunc(shellQuoted(in.src, "PKG_APPS"), func(e string) bool { return strings.HasPrefix(e, j.name+":") })
	if len(closed) == 0 || (!pkg && !launched()) || (pkg && !in.wait(launchWait, launched)) {
		return
	}
	for _, a := range closed {
		if len(in.running(a.path)) == 0 {
			continue
		}
		if in.quit(ctx, a.path) {
			in.sub("⏹", a.name(), tr("cerrada (la abrió el instalador)"))
		} else {
			in.sub("⚠", a.name(), tr("la abrió el instalador y no se ha cerrado"))
			lv = lvWarn
		}
	}
	return
}

// relaunch recupera los agentes de RELAUNCH_CASKS, que el cask descarga.
func (in *installer) relaunch(ctx context.Context, done []string) (lv level) {
	for _, e := range shellQuoted(in.src, "RELAUNCH_CASKS") {
		f := strings.SplitN(e, ":", 3)
		if len(f) < 3 || !slices.Contains(done, f[0]) {
			continue
		}
		up := func() bool {
			_, code, err := in.r.run("pgrep", "-f", regexp.QuoteMeta(f[2])+"/")
			return err == nil && code == 0
		}
		if up() {
			continue
		}
		if _, code := in.act(ctx, nil, "launchctl", "kickstart", fmt.Sprintf("gui/%d/%s", os.Getuid(), f[1])); code != 0 {
			in.act(ctx, nil, "open", "-g", f[2])
		}
		if in.wait(openWait, up) {
			in.sub("↺", f[0], tr("relanzada en la barra de menús"))
		} else {
			in.sub("⚠", f[0], tr("no se pudo relanzar (ábrela a mano)"))
			lv = lvWarn
		}
	}
	return
}

// lock toma el mismo bloqueo que macupdate.sh (zsystem flock usa fcntl).
func lock(home string) (*os.File, error) {
	dir := filepath.Join(home, "Library/Logs/macupdate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &syscall.Flock_t{Type: syscall.F_WRLCK}); err != nil {
		f.Close()
		return nil, errors.New(tr("macupdate ya está en marcha en otra ventana"))
	}
	return f, nil
}

// runJobs hace la actualización completa; lo último que emite es evDone.
func (in *installer) runJobs(ctx context.Context, home string, jobs []job) {
	end, err := in.begin(home)
	if err != nil {
		in.emit(evDone{err: err.Error()})
		return
	}
	var d evDone
	var okNames, updated []string
	for from := 0; from < len(jobs) && !d.stopped; {
		comp, to := jobs[from].comp, from
		for to < len(jobs) && jobs[to].comp == comp {
			to++
		}
		label, start, n, ok := logName(comp), time.Now(), to-from, 0
		in.logf("↻ %-13s %s", label, plural(n, tr("pendiente"), tr("pendientes")))
		for i := from; i < to; i++ {
			if in.stop() {
				d.stopped = true
				in.logf(tr("   %s: %d sin empezar"), in.stopWhy(), len(jobs)-i)
				break
			}
			j := &jobs[i]
			lv, restart := in.upgrade(ctx, i, j)
			if restart != "" {
				d.restart = append(d.restart, restart)
			}
			switch lv {
			case lvFail:
				d.fails++
			case lvWarn:
				d.warns++
			}
			if j.ok {
				ok++
				okNames = append(okNames, j.name)
				updated = append(updated, fmt.Sprintf("%s  %s → %s", j.name, j.old, j.new))
			}
		}
		if comp == "brew" && in.relaunch(ctx, okNames) == lvWarn {
			d.warns++
		}
		if d.ok += ok; ok == n {
			in.logf("✔ %-13s %s", label, plural(ok, tr("actualizado"), tr("actualizados")))
		} else {
			in.logf(tr("⚠ %-13s %d de %d actualizados"), label, ok, n)
		}
		in.logf("%s — %d s\n", label, int(time.Since(start).Seconds()))
		from = to
	}
	end(&d, updated, d.ok, tr("✔ Todo actualizado"))
}

// begin toma el bloqueo compartido con macupdate y abre el log. Devuelve la
// función que escribe el resumen y el historial, y avisa de que se ha acabado.
func (in *installer) begin(home string) (end func(d *evDone, updated []string, updates int, good string), err error) {
	t0 := time.Now()
	lk, err := lock(home)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, "Library/Logs/macupdate")
	f, err := os.OpenFile(filepath.Join(dir, "macupdate-"+t0.Format("20060102-150405")+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		lk.Close()
		return nil, errors.New(tr("no se pudo crear el log: ") + err.Error())
	}
	in.log = f
	in.logf(" macupdate %s — %s", tuiVersion, t0.Format(tr("02/01/2006 15:04")))
	return func(d *evDone, updated []string, updates int, good string) {
		defer func() {
			in.emit(*d)
			notify(notice(*d, good == tr("✔ Todo limpio"))) // también con la ventana cerrada
		}()
		defer lk.Close()
		defer f.Close()
		d.dur = time.Since(t0)
		secs := int(d.dur.Seconds())
		state, verdict := "ok", good
		if d.fails > 0 {
			state, verdict = "errores", tr("✘ Terminado con errores")
		} else if d.warns > 0 {
			state, verdict = "avisos", tr("⚠ Terminado con avisos")
		}
		in.logf("%s", tr("╭─ Resumen ─╮"))
		for _, u := range updated {
			in.logf("│   • %s │", u)
		}
		if d.freed > 0 {
			in.logf(tr("│ Liberado     %s │"), size(d.freed))
		}
		if len(d.restart) > 0 {
			in.logf(tr("│ Reinicia     %s │"), strings.Join(d.restart, ", "))
		}
		in.logf(tr("│ Duración     %dm %ds │\n╰─╯\n%s"), secs/60, secs%60, verdict)
		if h, err := os.OpenFile(filepath.Join(dir, "history.tsv"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(h, "%s\t%s\t%d\t%d\t%d\t%s\n", time.Now().Format("2006-01-02T15:04:05"), tuiVersion, secs, updates, d.freed, state)
			h.Close()
		}
	}, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}
