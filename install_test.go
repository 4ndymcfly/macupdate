package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestMutating(t *testing.T) {
	for _, bad := range []string{"brew upgrade", "brew upgrade --cask", "brew upgrade --cask --greedy", "brew upgrade foo bar",
		"brew uninstall --cask x", "sudo true", "sudo mas uninstall 1", "sudo tmutil deletelocalsnapshots 2026-12-23-120000", "sudo tmutil delete /", "npm cache clean", "brew cleanup", "sudo mas upgrade x", "claude update", "codex exec x", "osascript -e do", "open -g x", "mas upgrade 1", "launchctl bootout x"} {
		if mutating(strings.Fields(bad)) {
			t.Errorf("no debería permitirse: %s", bad)
		}
	}
	for _, good := range []string{"sudo mas upgrade 42", "claude --bare update", "codex update", "brew update", "brew fetch --cask x", "brew upgrade --cask --greedy-auto-updates x", "brew upgrade --formula a/b/c"} {
		if !mutating(strings.Fields(good)) || readOnly(strings.Fields(good)) {
			t.Errorf("mal clasificada: %s", good)
		}
	}
}

// Salida real de «brew fetch --cask codexbar» en un pseudoterminal (2026-12-23).
func TestScreen(t *testing.T) {
	var s screen
	s.feed("\x1b[34m==>\x1b[0m \x1b[1mFetching codexbar from homebrew/cask\x1b[0m\r\n")
	s.feed("\x1b[34m⠖\x1b[0m Cask codexbar (0.88.1) ########################             Downloading  32.6MB/ 88.6MB\x1b[K\r")
	if g, n := s.bytes(); g != 32600000 || n != 88600000 {
		t.Errorf("%d de %d", g, n)
	}
	s.feed("⠙ Cask codexbar (0.88.1)      Downloading  61.4KB/-------\r")
	s.feed("✔︎ Cask codexbar (0.88.1)      Verified     88.6MB/ 88.6MB\r\n")
	if g, n := s.bytes(); g != n || len(s.lines) != 2 {
		t.Errorf("%d de %d %q", g, n, s.lines)
	}
}

const mock = `#!/bin/zsh -f
name=${0:t}; echo "$name $*" >> "$HOME/calls"
app="$HOME/Apps/Foo.app"
case "$name $*" in
  'brew info --json=v2 --cask foo') print -r -- "{\"casks\":[{\"artifacts\":[{\"app\":[\"Foo.app\"],\"target\":\"$app\"}]}]}" ;;
  'brew fetch --cask foo')
    [[ -t 1 && ! -t 0 && $HOMEBREW_NO_ASK == 1 && $HOMEBREW_NO_AUTO_UPDATE == 1 && -z $SUDO_ASKPASS ]] && ! { : </dev/tty } 2>/dev/null || { echo "Error: entorno"; exit 9; }
    [[ $CASE != nofetch ]] || { echo "Error: Could not resolve host: x"; exit 1; }
    printf '⠙ Cask foo (2.0) ###   Downloading  40.0MB/ 80.0MB\r'; sleep 0.1
    printf '✔︎ Cask foo (2.0)   Verified  80.0MB/ 80.0MB\n' ;;
  'brew upgrade --cask foo'|'brew upgrade --cask --greedy-auto-updates foo')
    pgrep -qf -- "$app/Contents/MacOS/" && echo ABIERTA >> "$HOME/calls"
    [[ $CASE != noupgrade ]] || { echo "Error: It seems there is already an App at x"; exit 1; }
    [[ $CASE != launches ]] || { nohup "$app/Contents/MacOS/foo" >/dev/null 2>&1 &! ; sleep 0.3; }
    [[ $CASE != slow ]] || sleep 2
    echo '==> Upgrading foo' ;;
  'brew outdated --verbose --cask') [[ $CASE == slow ]] && print -l 'foo (1.0) != 2.0' 'zeta (1.0) != 2.0' ;;
  'npm view '*) echo 1.0 ;;
  'softwareupdate -l') echo 'No new software available.' ;;
  'brew autoremove --dry-run') [[ $CASE == limpio ]] || printf '==> Would autoremove 1 unneeded formula:\nviejalib\n' ;;
  'brew cleanup --prune=all --dry-run') [[ $CASE == limpio ]] || printf 'Would remove: %s/x/go--1.0 (67.8MB)\nWould remove: /opt/homebrew/Cellar/foo/1.0 (12 files, 3MB)\n==> This operation would free approximately 70.8MB of disk space.\n' $HOME ;;
  'brew autoremove') echo '==> Autoremoving 1 unneeded formula:' ;;
  'brew cleanup --prune=all') [[ $CASE != brewfail ]] || { echo 'Error: Permission denied'; exit 1; }
    echo '==> This operation has freed approximately 70.8MB of disk space.' ;;
  'go env GOCACHE') [[ $CASE == gootra ]] && echo /otra || echo "$HOME/Library/Caches/go-build" ;;
  'go clean -cache') [[ $CASE != gofail ]] || exit 1; mv "$HOME/Library/Caches/go-build" "$HOME/go-vaciada" ;;
  'npm cache verify') echo 'Cache verified' ;;
  'lsof '*) [[ $CASE != nolsof ]] || exit 1
    print -l p1 n/dev/null n$HOME/.local/share/claude/versions/1.0.1 ;;
  'tmutil status') [[ $CASE == tmbusy ]] && echo 'Running = 1;' || echo 'Running = 0;' ;;
  'tmutil listlocalsnapshotdates /') echo 'Snapshot dates for disk /:'; [[ $CASE == limpio || -f $HOME/nosnap ]] || echo 2026-12-23-120000 ;;
  'sudo tmutil deletelocalsnapshots /') [[ $CASE != nowatch ]] || { echo 'sudo: a terminal is required to read the password'; exit 1; }
    [[ $CASE == tmstuck ]] || touch $HOME/nosnap ;;
  'brew list --cask --versions foo') [[ $CASE == wrong ]] && echo 'foo 1.0' || echo 'foo 2.0' ;;
  'brew update') [[ $CASE != noupdate ]] || { echo 'Error: Could not resolve host: x'; exit 1; }
    mkdir -p $HOME/Library/Caches/Homebrew/api/internal; touch $HOME/Library/Caches/Homebrew/api/internal/packages.x.jws.json ;;
  'brew upgrade --formula bar') printf '==> Pouring bar\n' ;;
  'brew list --formula --versions bar') echo 'bar 1.0 2.0' ;;
  'lsappinfo find '*) echo ASN:0x0 ;;
  'lsappinfo info '*) echo "type=\"$KIND\"" ;;
  'osascript -e quit app '*) [[ $CASE == stuck ]] || pkill -f -- "$app/Contents/MacOS/" ;;
  'open -g '*) nohup "$2/Contents/MacOS/foo" >/dev/null 2>&1 &! ;;
  'plutil '*Bundle.app*) [[ $CASE == spotlight ]] && echo 5.1 || exit 1 ;;
  'plutil '*) exit 1 ;;
  'sudo mas upgrade 42')
    { : </dev/tty } 2>/dev/null && { echo "Error: hay terminal"; exit 9; }
    [[ $CASE != nowatch ]] || { echo "sudo: a terminal is required to read the password; either use the -S option"; exit 1; }
    printf '==> Downloading Mi App (5.1)\n'
    for p in 25.0 50.0 75.0; do printf '\e[2K\e[0G####---- %s%% downloading' $p; sleep 0.1; done
    printf '\e[2K\e[0G==> Downloaded Mi App (5.1)\n==> Updating Mi App (5.1)\n==> Updated Mi App (5.1) in /x/Bundle.app\n' ;;
  'mas list') [[ $CASE == (spotlight|masunsure) ]] && echo '42  Mi App  (5.0)' || echo ' 42  Mi App  (5.1)' ;;
  'claude --version') [[ -f $HOME/cl ]] && echo '2.0 (Claude Code)' || echo '1.0 (Claude Code)' ;;
  'claude --bare update')
    [[ $CASE != clfail ]] || { echo 'Error: ETIMEDOUT'; exit 1; }
    [[ $CASE == clsame ]] || touch $HOME/cl ;;
  'codex --version') [[ -f $HOME/cx ]] && echo 'codex-cli 2.0' || echo 'codex-cli 1.0' ;;
  'codex update') [[ $CASE != cxfail ]] || { echo 'npm error EACCES: permission denied'; exit 1; }
    touch $HOME/cx
    [[ $CASE != (cxretry|cxbroken) ]] || { echo 'CLI update succeeded, but the background server update failed'; exit 1; }
    touch $HOME/srv ;;
  'codex app-server daemon update') [[ $CASE != cxbroken ]] || { echo 'Error: No route to host (os error 65)'; exit 1; }
    touch $HOME/srv ;;
esac
exit 0
`

type sandbox struct {
	home, app string
	in        *installer
	events    []any
}

func newSandbox(t *testing.T, scenario, kind string, open bool) *sandbox {
	t.Helper()
	quitWait, openWait, launchWait, pollEvery = time.Second, 3*time.Second, time.Second, 50*time.Millisecond
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &sandbox{home: home, app: home + "/Apps/Foo.app"}
	bin := home + "/bin"
	os.MkdirAll(bin, 0o755)
	os.MkdirAll(s.app+"/Contents/MacOS", 0o755)
	os.WriteFile(bin+"/mock", []byte(mock), 0o755)
	os.WriteFile(s.app+"/Contents/MacOS/foo", []byte("#!/bin/zsh -f\nwhile :; do sleep 0.2; done\n"), 0o755)
	for _, c := range []string{"brew", "lsappinfo", "osascript", "open", "plutil", "launchctl", "sudo", "mas", "claude", "codex", "tmutil", "npm", "lsof", "softwareupdate", "go"} {
		os.Symlink("mock", bin+"/"+c)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("CASE", scenario)
	t.Setenv("KIND", kind)
	t.Cleanup(func() { exec.Command("/usr/bin/pkill", "-f", "--", regexp.QuoteMeta(home)+"/Apps/").Run() })
	s.in = &installer{r: newRunner(context.Background(), ""), emit: func(e any) { s.events = append(s.events, e) }, stop: func() bool { return false }}
	if open {
		exec.Command("/bin/zsh", "-fc", `nohup "$1" >/dev/null 2>&1 &!`, "x", s.app+"/Contents/MacOS/foo").Run()
		if !s.in.wait(3*time.Second, s.open) {
			t.Fatal("la app de prueba no arranca")
		}
	}
	return s
}

func (s *sandbox) open() bool { return len(s.in.running(s.app)) > 0 }

func (s *sandbox) run(t *testing.T, consent bool, items ...item) (evDone, string, runLog) {
	t.Helper()
	var jobs []job
	for _, it := range items {
		j := s.in.inspect(it, s.in.ancestors())
		j.close = consent
		jobs = append(jobs, j)
	}
	s.events = nil
	s.in.runJobs(context.Background(), s.home, jobs)
	calls, _ := os.ReadFile(s.home + "/calls")
	var r runLog
	if fs := logFiles(s.home); len(fs) == 1 {
		b, _ := os.ReadFile(fs[0])
		r = parseRunLog(string(b))
	}
	d, ok := s.events[len(s.events)-1].(evDone)
	if !ok {
		t.Fatalf("no termina con evDone: %+v", s.events)
	}
	return d, string(calls), r
}

var foo = item{comp: "brew", kind: "cask", name: "foo", old: "1.0", new: "2.0"}
var bar = item{comp: "brew", kind: "formula", name: "bar", old: "1.0", new: "2.0"}

func TestInstall(t *testing.T) {
	for _, c := range []struct {
		scenario, kind    string
		open, consent     bool
		ok, warns, fails  int
		upgraded, openEnd bool
		text              string // debe estar en el porqué o el mensaje del log
	}{
		{"closed", "Foreground", false, false, 1, 0, 0, true, false, "1.0 → 2.0"},
		{"denied", "Foreground", true, false, 0, 1, 0, false, true, "Foo está abierta"},
		{"allowed", "Foreground", true, true, 1, 0, 0, true, true, "1.0 → 2.0"},
		{"menubar", "UIElement", true, false, 1, 0, 0, true, true, "1.0 → 2.0"},
		{"stuck", "Foreground", true, true, 0, 1, 0, false, true, "no se ha cerrado"},
		{"nofetch", "Foreground", true, true, 0, 0, 1, false, true, "Could not resolve host"},
		{"noupgrade", "Foreground", true, true, 0, 0, 1, true, true, "already an App"},
		{"wrong", "Foreground", false, false, 0, 1, 0, true, false, "versión sin confirmar"},
		{"launches", "Foreground", false, false, 1, 0, 0, true, false, "1.0 → 2.0"},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			s := newSandbox(t, c.scenario, c.kind, c.open)
			d, calls, r := s.run(t, c.consent, foo)
			if d.ok != c.ok || d.warns != c.warns || d.fails != c.fails {
				t.Errorf("%+v", d)
			}
			if strings.Contains(calls, "brew upgrade") != c.upgraded || strings.Contains(calls, "ABIERTA") {
				t.Errorf("órdenes:\n%s", calls)
			}
			if s.open() != c.openEnd {
				t.Errorf("abierta al final: %v", s.open())
			}
			if strings.Count(calls, "display notification") != 1 || !strings.Contains(calls, " · "+plural(c.ok, "actualizado", "actualizados")) {
				t.Errorf("aviso:\n%s", calls)
			}
			if (c.scenario == "nofetch" || c.scenario == "denied") && strings.Contains(calls, "quit app") {
				t.Error("no debía cerrar la app")
			}
			f, w, _ := r.counts()
			if e := find(r, "foo"); !r.finished || f != c.fails || w != c.warns || !strings.Contains(e.msg+strings.Join(e.why, " "), c.text) {
				t.Errorf("log: %d %d %+v", f, w, r)
			}
			hist, _ := os.ReadFile(s.home + "/Library/Logs/macupdate/history.tsv")
			if runs, bad := parseHistory(string(hist)); len(runs) != 1 || bad != 0 || runs[0].updates != c.ok {
				t.Errorf("historial: %q", hist)
			}
		})
	}
}

func TestInstallProgressAndStop(t *testing.T) {
	s := newSandbox(t, "closed", "Foreground", false)
	it := foo
	it.greedy = true
	n := 0
	s.in.stop = func() bool { n++; return n > 2 } // deja pasar dos
	d, calls, _ := s.run(t, false, it, bar, bar)
	if !d.stopped || d.ok != 2 || strings.Count(calls, "brew upgrade --formula bar") != 1 || !strings.Contains(calls, "--greedy-auto-updates foo") {
		t.Errorf("%+v\n%s", d, calls)
	}
	var half, full bool
	for _, e := range s.events {
		if b, ok := e.(evBytes); ok {
			half = half || b.got == 40e6 && b.total == 80e6
			full = full || b.got == 80e6
		}
	}
	if !half || !full {
		t.Error("no llega el avance de la descarga")
	}
}

func TestInstallHostAndLock(t *testing.T) {
	s := newSandbox(t, "closed", "Foreground", false)
	if j := s.in.inspect(foo, []string{s.app + "/Contents/MacOS/foo"}); !j.host {
		t.Error("no reconoce la app que contiene el panel")
	}
	// El bloqueo debe ser el mismo que usa macupdate.sh con zsystem
	os.MkdirAll(s.home+"/Library/Logs/macupdate", 0o755)
	c := exec.Command("/bin/zsh", "-fc", `zmodload zsh/system; : >> "$1"; zsystem flock -t 0 -f fd "$1" && echo listo && read`, "x", s.home+"/Library/Logs/macupdate/.lock")
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	c.Start()
	out.Read(make([]byte, 6))
	d, calls, _ := s.run(t, true, foo)
	if !strings.Contains(d.err, "ya está en marcha") || strings.Contains(calls, "upgrade") {
		t.Errorf("%+v %s", d, calls)
	}
	in.Close()
	c.Wait()
	// Y al revés: con el panel dentro, el script no puede entrar
	lk, err := lock(s.home)
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	if exec.Command("/bin/zsh", "-fc", `zmodload zsh/system; zsystem flock -t 0 -f fd "$1"`, "x", lk.Name()).Run() == nil {
		t.Error("macupdate.sh podría entrar a la vez")
	}
}

// La confirmación, el progreso y el resumen, en varios tamaños de ventana.
func TestInstallScreens(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {118, 34}} {
		for _, open := range []int{0, 2, 18} {
			m := loaded(size[0], size[1])
			m.demo = false
			m.rows, m.jobRow, m.home = nil, nil, t.TempDir()
			for i := range 20 {
				m.rows = append(m.rows, row{item: item{comp: "brew", kind: "cask", name: fmt.Sprintf("app-%d", i), old: "1", new: "2"}, on: true})
				m.jobRow = append(m.jobRow, i)
				m.plan = append(m.plan, job{item: m.rows[i].item, apps: []appState{{fmt.Sprintf("/Applications/Abierta%d.app", i), map[bool]string{true: "Foreground"}[i < open]}}})
			}
			check := func(what, want string) {
				t.Helper()
				lines := strings.Split(m.render(), "\n")
				if len(lines) != m.h || !strings.Contains(ansi.Strip(m.render()), want) {
					t.Errorf("%s %v: %d líneas\n%s", what, size, len(lines), ansi.Strip(m.render()))
				}
				for _, l := range lines {
					if ansi.StringWidth(l) > m.w {
						t.Errorf("%s: línea ancha %q", what, ansi.Strip(l))
					}
				}
			}
			check("confirmación", "intro empezar")
			for range open {
				m.key("down")
			}
			if open > 0 { // la app marcada debe verse, por larga que sea la lista
				check("cursor", fmt.Sprintf("▌ ○ Abierta%d ", open-1))
				m.key("space")
				if m.plan[0].close || !m.plan[open-1].close {
					t.Error("marca la app equivocada")
				}
			}
			m.plan, m.running, m.stop, m.started = nil, true, new(atomic.Bool), time.Now()
			m.event(evPhase{0, phDownload, ""})
			m.event(evBytes{0, 30e6, 60e6})
			m.Update(liveTick{})
			check("descarga", " 40%")
			if m.key("q"); !m.running || !strings.Contains(m.note, "en marcha") {
				t.Error("q no debe cortar una instalación")
			}
			m.key("s")
			if !m.stop.Load() {
				t.Error("s no para")
			}
			m.event(evPhase{0, phInstall, "instalando"})
			check("instalación", "instalando…")
			m.event(evPhase{0, phFailed, "no se pudo actualizar"})
			m.event(evDone{fails: 1, stopped: true, dur: time.Second})
			check("resumen", "pestaña Última")
		}
	}
}

func TestInstallOthers(t *testing.T) {
	mas := item{comp: "mas", kind: "mas", id: "42", name: "Mi App", old: "5.0", new: "5.1"}
	cl := item{comp: "claude", name: "claude", old: "1.0", new: "2.0"}
	cx := item{comp: "codex", name: "codex", old: "1.0", new: "2.0"}
	srv := item{comp: "codex", name: "codex (servidor)", old: "1.0", new: "2.0"}
	for _, c := range []struct {
		scenario         string
		it               item
		ok, warns, fails int
		text, restart    string
	}{
		{"masok", mas, 1, 0, 0, "5.0 → 5.1", ""},
		{"spotlight", mas, 1, 0, 0, "5.0 → 5.1", ""},
		{"masunsure", mas, 0, 1, 0, "sin confirmar", ""},
		{"nowatch", mas, 0, 0, 1, "terminal is required", ""},
		{"clok", cl, 1, 0, 0, "1.0 → 2.0", "sesiones de claude"},
		{"clsame", cl, 0, 1, 0, "sigue en 1.0", ""},
		{"clfail", cl, 0, 0, 1, "ETIMEDOUT", ""},
		{"cxok", cx, 1, 0, 0, "1.0 → 2.0", "sesiones de codex"},
		{"cxretry", cx, 1, 0, 0, "1.0 → 2.0", "sesiones de codex"},
		{"cxbroken", cx, 1, 1, 0, "1.0 → 2.0", "sesiones de codex"},
		{"cxfail", cx, 0, 0, 1, "EACCES", ""},
		{"srvok", srv, 1, 0, 0, "1.0 → 2.0", ""},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			s := newSandbox(t, c.scenario, "", false)
			retryWait = 0
			dir := s.home + "/.codex/packages/app-server-daemon/current/bin"
			os.MkdirAll(dir, 0o755)
			os.WriteFile(dir+"/codex", []byte("#!/bin/zsh -f\n[[ -f $HOME/srv ]] && echo codex-cli 2.0 || echo codex-cli 1.0\n"), 0o755)
			if c.it == srv {
				os.WriteFile(s.home+"/cx", nil, 0o644)
			}
			d, calls, r := s.run(t, false, c.it)
			if d.ok != c.ok || d.warns != c.warns || d.fails != c.fails || strings.Join(d.restart, "") != c.restart {
				t.Errorf("%+v\n%s", d, calls)
			}
			f, w, _ := r.counts()
			e := find(r, c.it.name)
			if !r.finished || f != c.fails || w != c.warns || e.comp != logName(c.it.comp) || !strings.Contains(e.msg+strings.Join(e.why, " "), c.text) {
				t.Errorf("log: %d %d %+v", f, w, r)
			}
			if c.scenario == "nowatch" && !strings.Contains(strings.Join(e.hints, " "), "Apple Watch") {
				t.Errorf("sin pista: %+v", e)
			}
			var half bool
			for _, ev := range s.events {
				if x, ok := ev.(evFrac); ok && x.frac == 0.5 {
					half = true
				}
			}
			if half != (c.it == mas && c.scenario != "nowatch") {
				t.Error("avance de la descarga de App Store:", half)
			}
		})
	}
	t.Run("todos", func(t *testing.T) {
		s := newSandbox(t, "closed", "Foreground", false)
		d, _, r := s.run(t, false, bar, foo, mas, cl, cx)
		if f, w, _ := r.counts(); d.ok != 5 || f+w != 0 || find(r, "Mi App").comp != "App Store" || find(r, "claude").comp != "claude" {
			t.Errorf("%+v %+v", d, r)
		}
	})
}
