package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const (
	safariCache = "Library/Containers/com.apple.Safari/Data/Library/Caches/com.apple.Safari/"
	chromeCache = "Library/Caches/Google/Chrome/"
	chromeData  = "Library/Application Support/Google/Chrome/Default/"
	podGroup    = "Library/Group Containers/243LU875E5.groups.com.apple.podcasts/"
	podData     = "Library/Containers/com.apple.podcasts/Data/"
)

var cacheFiles = []string{safariCache + "WebKitCache/Version 18/Records/a", safariCache + "WebKitCache/Version 18/salt",
	chromeCache + "Default/Cache/Cache_Data/x", chromeCache + "Profile 1/Code Cache/js/y",
	podGroup + "Library/Cache/Assets/StreamedMedia/a.mp3", podData + "tmp/StreamedMedia/b.mp3", podGroup + "Library/Cache/C.m4a"}

var personal = []string{safariCache + "TabSnapshots/t", safariCache + "Cache.db", "Library/Safari/History.db",
	"Library/Containers/com.apple.Safari/Data/Library/Cookies/Cookies.binarycookies",
	"Library/Containers/com.apple.Safari/Data/Library/WebKit/WebsiteData/Default/w",
	chromeCache + "Default/otra/z", chromeData + "History", chromeData + "Cookies", chromeData + "Login Data", chromeData + "Web Data",
	podGroup + "Documents/MTLibrary.sqlite", podGroup + "Library/Cache/Assets/Artwork/c.heic", podGroup + "Library/Cache/otro.json",
	podGroup + "Library/Preferences/p.plist", podData + "Documents/PodcastsDB.plist", podData + "tmp/x.heic"}

func browserBox(t *testing.T) *sandbox {
	s, _, _ := cleanBox(t, "ok")
	for _, f := range slices.Concat(cacheFiles, personal) {
		os.MkdirAll(filepath.Dir(filepath.Join(s.home, f)), 0o755)
		os.WriteFile(filepath.Join(s.home, f), make([]byte, 5000), 0o644)
	}
	return s
}

func (s *sandbox) left(files []string) (n int) {
	for _, f := range files {
		if _, err := os.Lstat(filepath.Join(s.home, f)); err == nil {
			n++
		}
	}
	return
}

func onlyBrowsers(tasks []cleanTask) []cleanTask {
	for i := range tasks {
		_, ok := browserByID(tasks[i].id)
		tasks[i].on = ok && tasks[i].ready
	}
	return tasks
}

func TestBrowserCache(t *testing.T) {
	s := browserBox(t)
	outside := s.home + "/fuera"
	os.WriteFile(outside, []byte("x"), 0o644)
	os.Symlink(outside, filepath.Join(s.home, safariCache, "WebKitCache/enlace"))
	tasks := onlyBrowsers(s.in.inspectClean(s.home))
	if s.left(cacheFiles) != len(cacheFiles) || !tasks[4].on || !tasks[5].on || !tasks[6].on || len(tasks[5].items) != 2 || len(tasks[6].items) != 3 {
		t.Fatalf("vista previa: %+v", tasks[4:7])
	}
	d, _, _ := s.clean(t, tasks)
	if d.ok != 3 || d.warns+d.fails != 0 || s.left(cacheFiles) != 0 || s.left(personal) != len(personal) {
		t.Errorf("%+v caché=%d personal=%d", d, s.left(cacheFiles), s.left(personal))
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("ha seguido un enlace")
	}
	if again := s.in.inspectClean(s.home); again[4].ready || again[5].ready || again[6].ready {
		t.Error("debe quedar limpio")
	}
}

// Si se abre después de confirmar, su caché tampoco se toca.
func TestBrowserOpensLate(t *testing.T) {
	s := browserBox(t)
	tasks := onlyBrowsers(s.in.inspectClean(s.home))
	s.launch(t)
	if d, _, _ := s.clean(t, tasks); d.warns != 3 || s.left(cacheFiles) != len(cacheFiles) {
		t.Errorf("%+v quedan %d", d, s.left(cacheFiles))
	}
}

func (s *sandbox) launch(t *testing.T) {
	t.Helper()
	s.in.log = io.Discard
	s.in.act(t.Context(), nil, "open", "-g", s.app)
	if !s.in.wait(openWait, s.open) {
		t.Fatal("la app de prueba no arranca")
	}
}

func TestBrowserDoubts(t *testing.T) {
	s := browserBox(t)
	cache := filepath.Join(s.home, safariCache, "WebKitCache")
	os.Rename(cache, s.home+"/otra")
	os.Symlink(s.home+"/otra", cache)
	os.Chmod(filepath.Join(s.home, chromeCache), 0)
	defer os.Chmod(filepath.Join(s.home, chromeCache), 0o755)
	tasks := s.in.inspectClean(s.home)
	if tasks[4].ready || !strings.Contains(tasks[4].warn, "no está donde") || tasks[5].ready || !strings.Contains(tasks[5].warn, "permiso") {
		t.Errorf("%+v", tasks[4:6])
	}
	// Sin permiso en una sola de las carpetas de Podcasts tampoco se borra nada
	os.Chmod(filepath.Join(s.home, podData, "tmp"), 0)
	defer os.Chmod(filepath.Join(s.home, podData, "tmp"), 0o755)
	if p := s.in.inspectClean(s.home)[6]; p.ready || !strings.Contains(p.warn, "permiso") {
		t.Errorf("%+v", p)
	}
	// Rutas reales de los procesos
	re := regexp.MustCompile(regexp.QuoteMeta("/Safari.app/Contents/MacOS/Safari") + "( |$)")
	if !re.MatchString("/System/Cryptexes/App/System/Applications/Safari.app/Contents/MacOS/Safari") ||
		re.MatchString("/Applications/AdGuard for Safari.app/Contents/MacOS/AdGuard Mini") {
		t.Error("no distingue Safari")
	}
}

// El primer intro pide cerrarlos sin borrar nada; el segundo vuelve a mirar.
func TestBrowserMustClose(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {118, 34}} {
		for _, closes := range []bool{true, false} {
			s := browserBox(t)
			m := loaded(size[0], size[1])
			m.demo, m.home, m.config = false, s.home, s.home+"/config.zsh"
			m.after = []string{"Actualización: 1 de 1", "  Reinicia: Kitty"}
			m.trouble = map[string]bool{"brew": true, "claude": true, "codex": true}
			m.gotClean(m.inspectNow())
			if len(m.clean) != 9 || !m.clean[4].on || !m.clean[5].on || !m.clean[6].on {
				t.Fatalf("las cachés deben salir siempre marcadas: %+v", m.clean)
			}
			for i := range m.clean { // con cualquier línea elegida se ven todas y las teclas
				m.cleanCur = i
				if scr := ansi.Strip(m.render()); !strings.Contains(scr, "intro limpiar") || !strings.Contains(scr, "Logs antiguos") || !strings.Contains(scr, "Reinicia") {
					t.Errorf("%v línea %d\n%s", size, i, scr)
				}
			}
			m.cleanCur = 0
			m.clean[8].on = true // logs: lo demás se limpia en los dos casos
			s.launch(t)
			for _, k := range []string{"enter", "down", "enter"} { // moverse obliga a volver a pedirlo
				if m.key(k); m.running || s.left(cacheFiles) != len(cacheFiles) || len(s.in.oldLogs(s.home, 0)) != 2 {
					t.Fatal("ha empezado sin pedir que se cierren")
				}
			}
			scr := ansi.Strip(m.render())
			for _, w := range []string{"Cierra Safari, Chrome y Podcasts con ⌘Q y pulsa intro.", "Caché de Safari", "Caché de Chrome", "Episodios de Podcasts", "Logs antiguos", "intro limpiar"} {
				if !strings.Contains(scr, w) {
					t.Errorf("%v falta %q\n%s", size, w, scr)
				}
			}
			if n := len(strings.Split(scr, "\n")); n != m.h {
				t.Errorf("%d líneas", n)
			}
			want := len(cacheFiles)
			if closes {
				want = 0
				s.in.quit(t.Context(), s.app)
			}
			if m.key("enter"); !m.running {
				t.Fatal("el segundo intro debe seguir")
			}
			m.bg.wg.Wait()
			if s.left(cacheFiles) != want || s.left(personal) != len(personal) || len(s.in.oldLogs(s.home, 0)) != 0 {
				t.Errorf("cerrados=%v: caché %d, personal %d, logs %v", closes, s.left(cacheFiles), s.left(personal), s.in.oldLogs(s.home, 0))
			}
			// Desmarcados, no hace falta cerrarlos
			for i := range m.clean {
				m.clean[i].on = m.clean[i].id == "logs"
			}
			if open, err := s.in.openBrowsers(m.clean); err != nil || len(open) > 0 {
				t.Error("desmarcados no deben pedir nada")
			}
		}
	}
}
