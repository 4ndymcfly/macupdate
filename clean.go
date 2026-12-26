package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// cleanTask es una limpieza: lo que se ha visto que sobra y si se quiere borrar.
type cleanTask struct {
	id, label string
	what      string   // qué hace, en una frase
	size      string   // cuánto ocupa, o el estado si no hay nada que hacer
	items     []string // lo que se borraría
	ready     bool     // hay algo que hacer
	on        bool
	warn      string // por qué no se puede o por qué sale sin marcar
	phase     phase
	text      string
}

var (
	settleEvery  = time.Second // entre medidas del espacio libre
	claudeVer    = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	logFileRe    = regexp.MustCompile(`^macupdate-\d+-\d+\.log$`)
	wouldFree    = regexp.MustCompile(`would free approximately (\S+) of disk`)
	freedRe      = regexp.MustCompile(`freed approximately (\S+) of disk`)
	orphansRe    = regexp.MustCompile(`Would autoremove (\d+)`)
	autoremoved  = regexp.MustCompile(`Autoremoving (\d+)`)
	snapDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}$`)
	errTMRunning = textErr("hay una copia en curso")
)

// inspectClean mira qué se podría limpiar, sin tocar nada.
func (in *installer) inspectClean(home string) []cleanTask {
	tasks := []cleanTask{in.seeBrew(), in.seeClaude(home), seeNpm(), in.seeTM()}
	for _, b := range browsers {
		tasks = append(tasks, seeBrowser(b, home))
	}
	tasks = append(tasks, in.seeDev(home))
	tasks = append(tasks, in.seeLogs(home)) // los últimos: si algo falla, se conservan
	for i := range tasks {
		tasks[i].on = tasks[i].ready
	}
	return tasks
}

func (in *installer) seeBrew() cleanTask {
	t := cleanTask{id: "brew", label: tr("Descargas de Homebrew"), size: tr("limpio"),
		what: tr("Borra descargas, versiones viejas de fórmulas y dependencias que ya no usa nadie.")}
	orphans, c1, e1 := in.r.run("brew", "autoremove", "--dry-run")
	cache, c2, e2 := in.r.run("brew", "cleanup", "--prune=all", "--dry-run")
	if e1 != nil || e2 != nil || c1 != 0 || c2 != 0 {
		t.size, t.warn = "?", tr("no se pudo consultar")
		return t
	}
	if orphansRe.MatchString(orphans) {
		for _, l := range strings.Split(orphans, "\n") {
			if l = strings.TrimSpace(clean(l)); l != "" && !strings.Contains(l, " ") {
				t.items = append(t.items, l+tr(" (dependencia sin uso)"))
			}
		}
		t.ready, t.size = true, tr("sin medir")
	}
	for _, l := range strings.Split(cache, "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(clean(l)), "Would remove: "); ok {
			if _, name, ok := strings.Cut(p, "/Cellar/"); ok {
				p = name // fórmula/versión
			} else {
				p = strings.TrimPrefix(p, filepath.Dir(p)+"/")
			}
			t.items = append(t.items, p)
			t.ready, t.size = true, tr("sin medir")
		}
	}
	if m := wouldFree.FindStringSubmatch(cache); m != nil {
		t.ready, t.size = true, "≈"+m[1]
	}
	return t
}

// oldClaude devuelve las versiones de Claude que sobran: ni la activa ni las que
// tenga abiertas algún proceso. Ante cualquier duda devuelve un error y nada.
func (in *installer) oldClaude(home string) (old []string, inUse int, err error) {
	link := filepath.Join(home, ".local/bin/claude")
	dir := filepath.Join(home, ".local/share/claude/versions")
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return nil, 0, errors.New(tr("no se encuentra la versión activa"))
	}
	active, err := filepath.EvalSymlinks(link)
	if err != nil {
		return nil, 0, errors.New(tr("no se encuentra la versión activa"))
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil || filepath.Dir(active) != dir {
		return nil, 0, errors.New(tr("la versión activa no está donde se esperaba"))
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, err
	}
	for _, f := range files {
		p := filepath.Join(dir, f.Name())
		if f.Type().IsRegular() && claudeVer.MatchString(f.Name()) && p != active {
			old = append(old, p)
		}
	}
	if len(old) == 0 {
		return nil, 0, nil
	}
	out, _, err := in.r.run("lsof", "-nP", "-Fn", "-u", strconv.Itoa(os.Getuid()))
	open := strings.Split(out, "\n")
	if err != nil || !slices.ContainsFunc(open, func(l string) bool { return strings.HasPrefix(l, "n/") }) {
		return nil, 0, errors.New(tr("no se pudo saber cuáles están en uso"))
	}
	n := len(old)
	old = slices.DeleteFunc(old, func(p string) bool { return slices.Contains(open, "n"+p) })
	return old, n - len(old), nil
}

func (in *installer) seeClaude(home string) cleanTask {
	t := cleanTask{id: "claude", label: tr("Versiones de Claude"), size: tr("limpio"),
		what: tr("Borra las versiones antiguas. Conserva la activa y las que tengas abiertas.")}
	old, inUse, err := in.oldClaude(home)
	if err != nil {
		t.size, t.warn = "?", err.Error()+tr(": se conserva todo")
		return t
	}
	if inUse > 0 {
		t.size = fmt.Sprintf(tr("limpio (%d en uso)"), inUse)
	}
	if len(old) > 0 {
		t.ready, t.items, t.size = true, old, size(sizeOf(old))
	}
	return t
}

func seeNpm() cleanTask {
	t := cleanTask{id: "npm", label: tr("Caché de npm"), size: tr("verificar"), ready: true,
		what: tr("Comprueba la caché y retira lo dañado o huérfano. Conserva lo válido.")}
	if _, err := exec.LookPath("npm"); err != nil {
		t.ready, t.size = false, tr("npm no está instalado")
	}
	return t
}

// snapshots lista los de Time Machine en el disco principal. Con una copia en
// curso, o si no se sabe, devuelve un error: el snapshot está en uso.
func (in *installer) snapshots() ([]string, error) {
	st, _, _ := in.r.run("tmutil", "status")
	if strings.Contains(st, "Running = 1;") {
		return nil, errTMRunning
	}
	if !strings.Contains(st, "Running = 0;") {
		return nil, errors.New(tr("estado de Time Machine desconocido"))
	}
	return in.snapshotDates()
}

func (in *installer) snapshotDates() (dates []string, err error) {
	out, code, err := in.r.run("tmutil", "listlocalsnapshotdates", "/")
	if err != nil || code != 0 || strings.TrimSpace(out) == "" {
		return nil, errors.New(tr("no se pudieron consultar los snapshots"))
	}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l == "" || strings.HasPrefix(l, "Snapshot dates for") {
			continue
		}
		if !snapDate.MatchString(l) {
			return nil, errors.New(tr("respuesta de tmutil no reconocida"))
		}
		dates = append(dates, l)
	}
	return dates, nil
}

func (in *installer) seeTM() cleanTask {
	t := cleanTask{id: "tm", label: "Time Machine", size: tr("sin snapshots"),
		what: tr("Borra los snapshots locales del disco principal. No toca las copias del disco externo.")}
	dates, err := in.snapshots()
	if err != nil {
		t.size, t.warn = "?", err.Error()
		return t
	}
	if len(dates) > 0 {
		t.ready, t.items, t.size = true, dates, plural(len(dates), tr("snapshot"), tr("snapshots"))+tr(" · pide permiso")
	}
	return t
}

// oldLogs son los que sobran al contar el log que creará la propia limpieza.
func (in *installer) oldLogs(home string, extra int) []string {
	keep := 5
	if m := regexp.MustCompile(`(?m)^LOG_KEEP=(\d+)`).FindStringSubmatch(in.src); m != nil {
		keep, _ = strconv.Atoi(m[1])
	}
	files := slices.DeleteFunc(logFiles(home), func(p string) bool {
		fi, err := os.Lstat(p)
		return err != nil || !fi.Mode().IsRegular() || !logFileRe.MatchString(filepath.Base(p))
	})
	if keep = max(1, keep) - extra; len(files) <= keep {
		return nil
	}
	return files[keep:]
}

func (in *installer) seeLogs(home string) cleanTask {
	t := cleanTask{id: "logs", label: tr("Logs antiguos"), size: tr("limpio"),
		what: tr("Borra los logs de macupdate más viejos y conserva los últimos.")}
	if old := in.oldLogs(home, 1); len(old) > 0 {
		t.ready, t.items, t.size = true, old, plural(len(old), "log", "logs")
	}
	return t
}

func sizeOf(files []string) (n int64) {
	for _, f := range files {
		if fi, err := os.Lstat(f); err == nil {
			n += fi.Size()
		}
	}
	return
}

func freeBytes() int64 {
	var st syscall.Statfs_t
	if syscall.Statfs("/System/Volumes/Data", &st) != nil {
		return 0
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

// --- Borrado ----------------------------------------------------------------

// remove borra archivos sueltos, nunca carpetas, y lo deja en el log.
func (in *installer) remove(files []string) error {
	var errs []error
	for _, f := range files {
		if err := syscall.Unlink(f); err != nil { // unlink no borra carpetas
			errs = append(errs, fmt.Errorf("%s: %w", f, err))
		}
	}
	err, code := errors.Join(errs...), 0
	msg := strings.Join(files, "\n")
	if err != nil {
		code, msg = 1, "Error: "+err.Error()
	}
	in.logf(tr("--- salida de: borrar %s (código %d) ---\n%s"), plural(len(files), tr("archivo"), tr("archivos")), code, msg)
	return err
}

// both se queda con lo que ya se enseñó y además sigue sobrando ahora.
func both(shown, now []string) []string {
	return slices.DeleteFunc(slices.Clone(now), func(p string) bool { return !slices.Contains(shown, p) })
}

// cleanOne hace una limpieza. Vuelve a comprobarlo todo: la vista previa puede
// tener minutos. Devuelve lo que ha hecho y, si algo va mal, el nivel.
func (in *installer) cleanOne(ctx context.Context, home string, t cleanTask) (string, level) {
	if b, ok := browserByID(t.id); ok {
		return in.cleanBrowser(b, home, t.items)
	}
	switch t.id {
	case "dev":
		return in.cleanDev(ctx, home, t.items)
	case "brew":
		out, code := in.act(ctx, nil, "brew", "autoremove")
		if code != 0 {
			return tr("brew autoremove falló"), lvFail
		}
		extra := ""
		if m := autoremoved.FindStringSubmatch(out); m != nil {
			extra = " + " + m[1] + tr(" sin uso")
		}
		if out, code = in.act(ctx, nil, "brew", "cleanup", "--prune=all"); code != 0 {
			return tr("brew cleanup falló"), lvFail
		}
		if m := freedRe.FindStringSubmatch(out); m != nil {
			return "≈" + m[1] + tr(" liberados") + extra, lvOK
		}
		return tr("limpio") + extra, lvOK
	case "claude":
		now, _, err := in.oldClaude(home)
		if err != nil {
			return err.Error() + tr(": se conserva todo"), lvWarn
		}
		old := both(t.items, now)
		n := sizeOf(old)
		if len(old) == 0 {
			return tr("nada que borrar: ahora están en uso"), lvOK
		}
		if in.remove(old) != nil {
			return tr("no se pudieron borrar todas"), lvFail
		}
		return plural(len(old), tr("versión borrada"), tr("versiones borradas")) + " · " + size(n), lvOK
	case "npm":
		if _, code := in.act(ctx, nil, "npm", "cache", "verify"); code != 0 {
			return tr("npm cache verify falló"), lvFail
		}
		return tr("verificada"), lvOK
	case "tm":
		dates, err := in.snapshots()
		if err != nil {
			return tr("omitido: ") + err.Error(), lvWarn
		}
		if len(dates) == 0 {
			return tr("ya no quedaba ninguno"), lvOK
		}
		// Siempre «/», nunca una fecha: con fecha, tmutil actúa en todos los discos
		if _, code := in.act(ctx, nil, "sudo", "tmutil", "deletelocalsnapshots", "/"); code != 0 {
			return tr("no se pudieron borrar"), lvFail
		}
		left, err := in.snapshotDates()
		if err != nil {
			return tr("borrado sin verificar"), lvWarn
		}
		if len(left) > 0 {
			return fmt.Sprintf(tr("quedan %d sin borrar"), len(left)), lvFail
		}
		return plural(len(dates), tr("snapshot borrado"), tr("snapshots borrados")), lvOK
	case "logs":
		old := both(t.items, in.oldLogs(home, 0))
		if in.remove(old) != nil {
			return tr("no se pudieron borrar todos"), lvWarn
		}
		return plural(len(old), tr("borrado"), tr("borrados")), lvOK
	}
	return tr("tarea desconocida"), lvFail
}

// runClean hace las limpiezas marcadas; lo último que emite es evDone.
func (in *installer) runClean(ctx context.Context, home string, tasks []cleanTask) {
	end, err := in.begin(home)
	if err != nil {
		in.emit(evDone{err: err.Error()})
		return
	}
	var d evDone
	t0, before, n := time.Now(), freeBytes(), 0
	for _, t := range tasks {
		if t.on {
			n++
		}
	}
	in.logf("↻ %-13s %s", tr("Limpieza"), plural(n, tr("tarea"), tr("tareas")))
	for i, t := range tasks {
		if !t.on {
			continue
		}
		if in.stop() {
			d.stopped = true
			in.logf("   %s", in.stopWhy())
			break
		}
		if t.id == "logs" && d.fails > 0 { // tras un error, los logs hacen falta
			in.sub("⏭", t.label, tr("se conservan porque algo ha fallado"))
			in.emit(evPhase{i, phSkipped, tr("se conservan: algo ha fallado")})
			continue
		}
		text := tr("en ello")
		if t.id == "tm" {
			text = tr("esperando tu autorización")
		}
		in.emit(evPhase{i, phInstall, text})
		msg, lv := in.cleanOne(ctx, home, t)
		switch lv {
		case lvFail:
			d.fails++
			in.sub("✘", t.label, msg)
			in.emit(evPhase{i, phFailed, msg})
		case lvWarn:
			d.warns++
			in.sub("⚠", t.label, msg)
			in.emit(evPhase{i, phSkipped, msg})
		default:
			d.ok++
			in.sub("✔", t.label, msg)
			in.emit(evPhase{i, phDone, msg})
		}
	}
	after := freeBytes() // APFS tarda en devolver el espacio: se espera a que se asiente
	for range 10 {
		time.Sleep(settleEvery)
		prev := after
		if after = freeBytes(); after-prev < 1<<20 && prev-after < 1<<20 {
			break
		}
	}
	d.freed = max(0, after-before)
	icon, msg := "✔", plural(n, tr("hecha"), tr("hechas"))
	if d.ok < n {
		icon, msg = "⚠", fmt.Sprintf(tr("%d de %d hechas"), d.ok, n)
	}
	in.logf("%s %-13s %s", icon, tr("Limpieza"), msg)
	in.logf("Limpieza — %d s\n", int(time.Since(t0).Seconds()))
	end(&d, nil, 0, tr("✔ Todo limpio"))
}
