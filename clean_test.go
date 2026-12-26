package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// cleanBox prepara versiones de Claude (1.0.3 activa, 1.0.1 abierta), cosas que
// no hay que tocar y siete logs.
func cleanBox(t *testing.T, scenario string) (s *sandbox, versions, logs string) {
	s = newSandbox(t, scenario, "", false)
	settleEvery = time.Millisecond
	// El navegador de mentira es la app del sandbox: no depende de los tuyos
	old := browsers
	browsers = slices.Clone(old)
	for i := range browsers {
		browsers[i].proc = s.app + "/Contents/MacOS/foo"
	}
	t.Cleanup(func() { browsers = old })
	versions, logs = s.home+"/.local/share/claude/versions", s.home+"/Library/Logs/macupdate"
	for _, d := range []string{versions + "/1.0.9", logs, s.home + "/.local/bin"} {
		os.MkdirAll(d, 0o755) // 1.0.9 es una carpeta: no se toca
	}
	for _, v := range []string{"1.0.1", "1.0.2", "1.0.3", "notas.txt", "1.0.0"} {
		os.WriteFile(versions+"/"+v, []byte("x"), 0o755)
	}
	os.Symlink(s.home+"/notas", versions+"/1.0.8") // enlace: no se toca
	os.Symlink(versions+"/1.0.3", s.home+"/.local/bin/claude")
	for i := range 7 {
		os.WriteFile(fmt.Sprintf("%s/macupdate-2026010%d-000000.log", logs, i+1), nil, 0o644)
	}
	os.WriteFile(logs+"/macupdate-mio.log", nil, 0o644)
	return
}

func names(dir string) (out []string) {
	fs, _ := os.ReadDir(dir)
	for _, f := range fs {
		out = append(out, f.Name())
	}
	return
}

func (s *sandbox) clean(t *testing.T, tasks []cleanTask) (evDone, string, runLog) {
	t.Helper()
	s.events = nil
	s.in.runClean(context.Background(), s.home, tasks)
	calls, _ := os.ReadFile(s.home + "/calls")
	d, ok := s.events[len(s.events)-1].(evDone)
	if !ok {
		t.Fatalf("no termina con evDone: %+v", s.events)
	}
	var r runLog
	for _, f := range logFiles(s.home) {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), tuiVersion) {
			r = parseRunLog(string(b))
		}
	}
	return d, string(calls), r
}

func TestCleanPreviewTouchesNothing(t *testing.T) {
	s, versions, logs := cleanBox(t, "ok")
	v, l := names(versions), names(logs)
	tasks := s.in.inspectClean(s.home)
	calls, _ := os.ReadFile(s.home + "/calls")
	for _, bad := range []string{"sudo", "npm cache", "brew autoremove\n", "--prune=all\n"} {
		if strings.Contains(string(calls), bad) {
			t.Errorf("la vista previa ejecuta %q", bad)
		}
	}
	if !slices.Equal(v, names(versions)) || !slices.Equal(l, names(logs)) {
		t.Error("la vista previa borra algo")
	}
	want := []string{"viejalib (dependencia sin uso)|go--1.0 (67.8MB)|foo/1.0 (12 files, 3MB)", "1.0.0|1.0.2", "", "2026-12-23-120000", "", "", "", "",
		"macupdate-20260103-000000.log|macupdate-20260102-000000.log|macupdate-20260101-000000.log"}
	for i, task := range tasks {
		var got []string
		for _, it := range task.items {
			if filepath.IsAbs(it) {
				it = filepath.Base(it)
			}
			got = append(got, it)
		}
		if strings.Join(got, "|") != want[i] || task.ready == (task.id == "safari" || task.id == "chrome" || task.id == "podcasts" || task.id == "dev") || task.on != task.ready {
			t.Errorf("%s: %q %+v", task.id, got, task)
		}
	}
}

func TestCleanRun(t *testing.T) {
	for _, c := range []struct {
		scenario         string
		ok, warns, fails int
		versions, nlogs  int // lo que queda: versiones (de 7 entradas) y logs numerados
		text             string
	}{
		{"ok", 5, 0, 0, 5, 5, "≈70.8MB liberados"},
		{"brewfail", 3, 0, 1, 5, 8, "Permission denied"}, // tras un fallo, los logs se conservan
		{"nowatch", 3, 0, 1, 5, 8, "terminal is required"},
		{"tmstuck", 3, 0, 1, 5, 8, "quedan 1 sin borrar"},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			s, versions, logs := cleanBox(t, c.scenario)
			d, calls, r := s.clean(t, s.in.inspectClean(s.home))
			if d.ok != c.ok || d.warns != c.warns || d.fails != c.fails {
				t.Errorf("%+v\n%s", d, calls)
			}
			left := names(versions)
			if len(left) != c.versions || slices.Contains(left, "1.0.2") || slices.Contains(left, "1.0.0") {
				t.Errorf("versiones: %v", left)
			}
			ls := names(logs)
			n := len(slices.DeleteFunc(slices.Clone(ls), func(f string) bool { return !logFileRe.MatchString(f) }))
			if n != c.nlogs || !slices.Contains(ls, "macupdate-mio.log") || !slices.Contains(ls, "history.tsv") {
				t.Errorf("logs: %v", ls)
			}
			all := ""
			for _, e := range r.entries {
				all += e.msg + " " + strings.Join(e.why, " ") + "\n"
			}
			f, w, _ := r.counts()
			if !r.finished || f != c.fails || w != c.warns || !strings.Contains(all, c.text) {
				t.Errorf("log: %d %d %s", f, w, all)
			}
			hist, _ := os.ReadFile(logs + "/history.tsv")
			if runs, bad := parseHistory(string(hist)); len(runs) != 1 || bad != 0 || runs[0].updates != 0 {
				t.Errorf("una limpieza no cuenta como actualización: %q", hist)
			}
		})
	}
}

// Ante la duda no se borra nada, ni aunque la situación cambie tras confirmar.
func TestCleanDoubts(t *testing.T) {
	for _, c := range []struct {
		scenario, id, warn string
		prepare            func(s *sandbox, versions string)
	}{
		{"nolsof", "claude", "en uso", nil},
		{"tmbusy", "tm", "copia en curso", nil},
		{"ok", "claude", "versión activa", func(s *sandbox, _ string) { os.Remove(s.home + "/.local/bin/claude") }},
		{"ok", "claude", "no está donde", func(s *sandbox, _ string) {
			os.Remove(s.home + "/.local/bin/claude")
			os.WriteFile(s.home+"/otro", nil, 0o755)
			os.Symlink(s.home+"/otro", s.home+"/.local/bin/claude")
		}},
	} {
		t.Run(c.scenario+c.warn, func(t *testing.T) {
			s, versions, _ := cleanBox(t, "ok")
			tasks := s.in.inspectClean(s.home) // todo bien al mirar…
			t.Setenv("CASE", c.scenario)       // …y cambia antes de borrar
			if c.prepare != nil {
				c.prepare(s, versions)
			}
			before := names(versions)
			for i := range tasks {
				tasks[i].on = tasks[i].id == c.id
			}
			d, calls, _ := s.clean(t, tasks)
			if d.warns != 1 || d.ok+d.fails != 0 || !slices.Equal(before, names(versions)) || strings.Contains(calls, "sudo") {
				t.Errorf("%+v %v\n%s", d, names(versions), calls)
			}
			for _, task := range s.in.inspectClean(s.home) {
				if task.id == c.id && (task.ready || task.on || !strings.Contains(task.warn, c.warn)) {
					t.Errorf("%+v", task)
				}
			}
		})
	}
	t.Run("lo que no se enseñó", func(t *testing.T) {
		s, versions, _ := cleanBox(t, "ok")
		tasks := s.in.inspectClean(s.home)
		os.WriteFile(versions+"/1.0.4", nil, 0o755)
		s.clean(t, tasks)
		if !slices.Contains(names(versions), "1.0.4") {
			t.Error("ha borrado algo que no se había enseñado")
		}
	})
	t.Run("limpio", func(t *testing.T) {
		s, _, _ := cleanBox(t, "limpio")
		if a := s.in.inspectClean(s.home); a[0].ready || a[3].ready || a[0].warn+a[3].warn != "" {
			t.Errorf("%+v", a)
		}
	})
}

func TestCleanScreens(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {118, 34}} {
		m := loaded(size[0], size[1])
		m.demo, m.home = false, t.TempDir()
		check := func(what, want string) {
			t.Helper()
			s := ansi.Strip(m.render())
			if lines := strings.Split(s, "\n"); len(lines) != m.h || !strings.Contains(s, want) {
				t.Errorf("%s %v: %d líneas\n%s", what, size, len(lines), s)
			}
			for _, l := range strings.Split(s, "\n") {
				if ansi.StringWidth(l) > m.w {
					t.Errorf("%s: línea ancha %q", what, l)
				}
			}
		}
		many := make([]string, 40)
		for i := range many {
			many[i] = fmt.Sprintf("cosa-%d", i)
		}
		mk := func() []cleanTask {
			return []cleanTask{{id: "brew", label: "Descargas de Homebrew", size: "≈67.8MB", what: "Borra.", ready: true, on: true, items: many},
				{id: "claude", label: "Versiones de Claude", size: "limpio", what: "Nada."}, {id: "logs", label: "Logs antiguos", size: "2 logs", ready: true, on: true}}
		}
		m.trouble = map[string]bool{"brew": true}
		m.gotClean(cleanMsg{m.gen, mk()})
		if m.clean[0].on || m.clean[2].on {
			t.Error("tras una incidencia debe salir sin marcar")
		}
		check("incidencia", "hubo una incidencia")
		m.trouble = nil
		m.gotClean(cleanMsg{m.gen, mk()})
		check("vista previa", "intro limpiar")
		check("vista previa", "más")
		m.key("down")
		m.key("space")
		if m.clean[1].on {
			t.Error("marca algo que no tiene nada que limpiar")
		}
		m.running, m.stop, m.started = true, new(atomic.Bool), time.Now()
		m.event(evPhase{0, phInstall, "en ello"})
		check("en marcha", "en ello…")
		m.event(evPhase{0, phFailed, "brew cleanup falló"})
		m.event(evDone{fails: 1})
		check("final", "pestaña Última")
		m.clean, m.result = mk(), nil
		if m.key("esc"); m.clean != nil || !strings.Contains(m.note, "no se ha borrado nada") {
			t.Error("esc debe cancelar")
		}
	}
}
