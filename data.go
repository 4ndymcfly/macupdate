package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
)

func itoa(n int) string { return strconv.Itoa(n) }

// size usa las mismas unidades que macupdate (base 1024).
func size(n int64) string {
	f, u := float64(n), 0
	for f >= 1024 && u < 4 {
		f, u = f/1024, u+1
	}
	if u < 2 {
		return fmt.Sprintf("%.0f%c", f, "BKMGT"[u])
	}
	return dec(fmt.Sprintf("%.1f%c", f, "BKMGT"[u]))
}

func clock(d time.Duration) string {
	s := int(d.Seconds() + 0.5)
	if s < 60 {
		return fmt.Sprintf("%d s", s)
	}
	return fmt.Sprintf("%dm %02ds", s/60, s%60)
}

// --- Paquetes instalados ----------------------------------------------------

type pkg struct{ kind, name, version, note string }

type inventory struct {
	pkgs []pkg
	errs []string
	logs []string
}

var masInstalled = regexp.MustCompile(`^\s*\d+\s+(.+?)\s+\(([^()]*)\)\s*$`)

func queryInventory(r *runner) inventory {
	var greedy, manual []string
	if src, err := readConfig(r.config); err == nil {
		greedy, manual = caskList(src, "GREEDY_CASKS"), caskList(src, "MANUAL_CASKS")
	}
	kinds := []string{"cask", "formula", "mas"}
	parts, errs := make([][]pkg, 3), make([]string, 3)
	var wg sync.WaitGroup
	for i, kind := range kinds {
		wg.Go(func() {
			args := []string{"brew", "list", "--" + kind, "--versions"}
			if kind == "mas" {
				args = []string{"mas", "list"}
			}
			out, code, err := r.run(args...)
			if kind == "mas" && errors.Is(err, exec.ErrNotFound) {
				return // sin mas no hay lista de la App Store, y no es un fallo
			}
			if err != nil || code != 0 {
				errs[i] = strings.Join(args, " ")
				return
			}
			for _, l := range strings.Split(out, "\n") {
				if kind == "mas" {
					if m := masInstalled.FindStringSubmatch(l); m != nil {
						parts[i] = append(parts[i], pkg{kind, clean(m[1]), clean(m[2]), ""})
					}
				} else if name, ver, ok := strings.Cut(strings.TrimSpace(l), " "); ok {
					p := pkg{kind, clean(name), clean(ver), ""}
					if kind == "cask" && slices.Contains(manual, name) {
						p.note = "solo aviso"
					} else if kind == "cask" && slices.Contains(greedy, name) {
						p.note = "forzada"
					}
					parts[i] = append(parts[i], p)
				}
			}
		})
	}
	wg.Wait()
	inv := inventory{pkgs: slices.Concat(parts...), logs: r.logs}
	for _, e := range errs {
		if e != "" {
			inv.errs = append(inv.errs, e)
		}
	}
	return inv
}

// --- Ficha de un paquete ----------------------------------------------------

type detail struct {
	desc, home, license string
	auto                bool
	deps                int
	open                string // app en marcha
	err                 string
	logs                []string
}

type brewInfo struct {
	desc, home, license string
	auto, admin         bool
	deps                int
	apps                []string // rutas de las .app que instala
}

func caskInfo(r *runner, name string) (brewInfo, error) { return queryInfo(r, "cask", name) }

func queryInfo(r *runner, kind, name string) (i brewInfo, err error) {
	out, code, err := r.run("brew", "info", "--json=v2", "--"+kind, name)
	if err != nil || code != 0 {
		return i, errors.New(tr("brew info no ha respondido bien"))
	}
	var data struct {
		Formulae []struct {
			Desc, Homepage, License string
			Dependencies            []string
		}
		Casks []struct {
			Desc, Homepage string
			AutoUpdates    bool `json:"auto_updates"`
			Artifacts      []map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(out), &data); err != nil {
		return i, errors.New(tr("respuesta de brew info no reconocida"))
	}
	switch {
	case len(data.Formulae) > 0:
		f := data.Formulae[0]
		i.desc, i.home, i.license, i.deps = clean(f.Desc), clean(f.Homepage), clean(f.License), len(f.Dependencies)
	case len(data.Casks) > 0:
		c := data.Casks[0]
		i.desc, i.home, i.auto = clean(c.Desc), clean(c.Homepage), c.AutoUpdates
		for _, a := range c.Artifacts {
			var app []any
			var target string
			json.Unmarshal(a["target"], &target)
			if json.Unmarshal(a["app"], &app) == nil && len(app) > 0 {
				if s, ok := app[0].(string); ok && target == "" {
					target = "/Applications/" + filepath.Base(s)
				}
				if filepath.IsAbs(target) {
					i.apps = append(i.apps, filepath.Clean(target))
				}
			}
			_, pkg := a["pkg"]
			_, inst := a["installer"]
			un := string(a["uninstall"])
			i.admin = i.admin || pkg || inst || strings.Contains(un, `"launchctl"`) || strings.Contains(un, `"pkgutil"`)
		}
	default:
		return i, errors.New(tr("sin información"))
	}
	return i, nil
}

func queryDetail(r *runner, kind, name string) (d detail) {
	defer func() { d.logs = r.logs }()
	i, err := queryInfo(r, kind, name)
	if err != nil {
		d.err = err.Error()
		return
	}
	d.desc, d.home, d.license, d.auto, d.deps = i.desc, i.home, i.license, i.auto, i.deps
	for _, app := range i.apps {
		if _, code, err := r.run("pgrep", "-f", regexp.QuoteMeta(app)+"/Contents/MacOS/"); err == nil && code == 0 {
			d.open = clean(strings.TrimSuffix(filepath.Base(app), ".app"))
		}
	}
	return
}

// --- Historial --------------------------------------------------------------

type runRec struct {
	at      time.Time
	version string
	dur     time.Duration
	updates int
	freed   int64
	status  string
}

// parseHistory lee history.tsv: fecha, versión, segundos, nº, bytes, estado.
func parseHistory(s string) (runs []runRec, bad int) {
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) < 6 {
			bad++
			continue
		}
		at, e1 := time.ParseInLocation("2006-01-02T15:04:05", f[0], time.Local)
		secs, e2 := strconv.Atoi(f[2])
		n, e3 := strconv.Atoi(f[3])
		freed, e4 := strconv.ParseInt(f[4], 10, 64)
		if errors.Join(e1, e2, e3, e4) != nil {
			bad++
			continue
		}
		runs = append(runs, runRec{at, clean(f[1]), time.Duration(secs) * time.Second, n, freed, clean(f[5])})
	}
	return
}

// brewCellar es la carpeta de las fórmulas: Apple Silicon o Intel.
func brewCellar() string {
	if _, err := os.Stat("/opt/homebrew/Cellar"); err != nil {
		return "/usr/local/Cellar"
	}
	return "/opt/homebrew/Cellar"
}

// --- Espacio en disco -------------------------------------------------------

type spaceEntry struct {
	label, note string
	size        int64
	err         bool
}

type space struct {
	total, free int64
	entries     []spaceEntry
}

// diskUsage suma lo que ocupan de verdad los archivos, sin seguir enlaces.
func diskUsage(ctx context.Context, root string) (total int64, bad bool) {
	err := filepath.WalkDir(root, func(_ string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			bad = bad || !errors.Is(err, fs.ErrNotExist)
			return nil
		}
		if info, err := e.Info(); err == nil {
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				total += st.Blocks * 512
			}
		}
		return nil
	})
	return total, bad || err != nil
}

func querySpace(ctx context.Context, home string) space {
	var sp space
	var st syscall.Statfs_t
	if syscall.Statfs("/System/Volumes/Data", &st) == nil {
		sp.total, sp.free = int64(st.Blocks)*int64(st.Bsize), int64(st.Bavail)*int64(st.Bsize)
	}
	type target struct {
		label, note string
		paths       []string
	}
	versions := filepath.Join(home, ".local/share/claude/versions")
	current, _ := os.Readlink(filepath.Join(home, ".local/bin/claude"))
	var now, old []string
	files, _ := os.ReadDir(versions)
	for _, f := range files {
		p := filepath.Join(versions, f.Name())
		if p == current {
			now = append(now, p)
		} else {
			old = append(old, p)
		}
	}
	targets := []target{
		{tr("Fórmulas de Homebrew"), tr("programas instalados"), []string{brewCellar()}},
		{tr("Descargas de Homebrew"), tr("la tecla c las limpia"), []string{filepath.Join(home, "Library/Caches/Homebrew")}},
		{tr("Claude, versión en uso"), tr("se conserva"), now},
		{tr("Claude, otras versiones"), tr("la tecla c borra las que sobran"), old},
		{tr("Caché de npm"), tr("macupdate solo la verifica"), []string{filepath.Join(home, ".npm/_cacache")}},
		{tr("Logs de macupdate"), tr("se guardan los últimos"), []string{filepath.Join(home, "Library/Logs/macupdate")}},
	}
	sp.entries = make([]spaceEntry, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			e := spaceEntry{label: t.label, note: t.note}
			for _, p := range t.paths {
				n, bad := diskUsage(ctx, p)
				e.size, e.err = e.size+n, e.err || bad
			}
			sp.entries[i] = e
		})
	}
	wg.Wait()
	return sp
}

// --- Logs de macupdate ------------------------------------------------------

func logFiles(home string) []string {
	files, _ := filepath.Glob(filepath.Join(home, "Library/Logs/macupdate/macupdate-*.log"))
	slices.Sort(files) // el nombre lleva la fecha
	slices.Reverse(files)
	return files
}
