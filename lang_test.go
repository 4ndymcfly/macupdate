package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var verb = regexp.MustCompile(`%[-+0-9.]*[a-z%]`)

// speakEnglish cambia el idioma durante una prueba.
func speakEnglish(t *testing.T) {
	inEnglish = true
	t.Cleanup(func() { inEnglish = false })
}

func TestTranslationsKeepVerbs(t *testing.T) {
	for es, en := range english {
		if a, b := verb.FindAllString(es, -1), verb.FindAllString(en, -1); strings.Join(a, " ") != strings.Join(b, " ") {
			t.Errorf("%q → %q: verbos distintos", es, en)
		}
	}
}

// Todo texto que se pasa a tr está en el diccionario, y ningún texto en español
// se queda sin pasar por él.
func TestEverythingIsTranslated(t *testing.T) {
	spanish := regexp.MustCompile(`[áéíóúñ¿¡«]|\b(de|la|los|las|que|para|sin|con|no se|una)\b`)
	// longDate tiene su propia versión inglesa, y «sesiones de» solo se busca en logs
	own := regexp.MustCompile(`^(Miércoles|Sábado|%s, %d de %s de %d · %s|,? sesiones de )$`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasPrefix(f, "lang") {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		done := map[ast.Node]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				name := ""
				switch f := n.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					name = f.Sel.Name
				}
				if name == "MustCompile" { // los patrones de los logs llevan los dos idiomas
					for _, a := range n.Args {
						done[a] = true
					}
				}
			case *ast.BasicLit:
				if n.Kind != token.STRING || done[n] {
					return true
				}
				s, _ := strconv.Unquote(n.Value)
				if _, ok := english[s]; !ok && spanish.MatchString(s) && !strings.HasPrefix(s, " macupdate demo") && !strings.HasPrefix(s, "╭─ Resumen") && !own.MatchString(s) {
					t.Errorf("%s: %q no está traducido", set.Position(n.Pos()), s)
				}
			}
			return true
		})
	}
}

func TestLanguageChoice(t *testing.T) {
	for _, c := range []struct {
		env, config string
		want        bool
	}{
		{"en", "UI_LANG=es", true}, {"es", "UI_LANG=en", false}, {"", "UI_LANG=es", false}, {"", `UI_LANG="en"`, true}, {"fr", "", true},
	} {
		t.Setenv("MACUPDATE_LANG", c.env)
		if got := wantsEnglish(c.config); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestConfigLists(t *testing.T) {
	src := "# GREEDY_CASKS=(no)\nGREEDY_CASKS=(uno  # el primero (sí)\n  \"dos\")\nPKG_APPS=(\n  # \"x:/y\" no\n  \"tres:/Applications/Tres App.app\"\n)  # fin\n"
	if got := strings.Join(caskList(src, "GREEDY_CASKS"), "|"); got != "uno|dos" {
		t.Error(got)
	}
	if got := caskList(src, "MANUAL_CASKS"); len(got) != 0 {
		t.Error(got)
	}
	if got := shellQuoted(src, "PKG_APPS"); len(got) != 1 || got[0] != "tres:/Applications/Tres App.app" {
		t.Error(got)
	}
	if s, err := readConfig(t.TempDir() + "/nada"); s != "" || err != nil {
		t.Error(s, err)
	}
	// El ejemplo que se publica no activa nada por sí solo
	data, err := os.ReadFile("config.example.zsh")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"GREEDY_CASKS", "MANUAL_CASKS"} {
		if got := caskList(string(data), l); len(got) != 0 {
			t.Errorf("%s: %v", l, got)
		}
	}
}

const englishLog = ` macupdate 2.0.0 — 2026-12-20 18:04
✔ Permissions   granted for the whole run
--- query: brew outdated --verbose --cask (code 1) ---
one (1.0) != 2.0
↻ Homebrew      2 pending
--- output of: brew upgrade --cask one (code 0) ---
ok
   ✔ one                    1.0 → 2.0                        8 s
--- output of: brew upgrade --cask two (code 1) ---
Error: Could not resolve host: example.invalid
   ✘ two                    could not be updated
   ⚠ three                  skipped: Three is open
⚠ Homebrew      1 of 3 updated
Homebrew — 21 s
✔ claude        2.1.0 · up to date                           3 s
✔ Cleanup       Homebrew clean                               3 s
╭─ Summary ─╮
│ Freed        Homebrew ≈1.2GB │
│ Duration     1m 2s │
╰─╯
✘ Finished with errors:
`

// Un log se entiende igual en cualquiera de los dos idiomas de la interfaz.
func TestEnglishLog(t *testing.T) {
	speakEnglish(t)
	r := parseRunLog(englishLog)
	f, w, _ := r.counts()
	if f != 1 || w != 1 || !r.finished || r.freed != "Homebrew ≈1.2GB" || r.dur != "1m 2s" {
		t.Errorf("%d %d %+v", f, w, r)
	}
	if e := r.entries[0]; e.comp != "Permisos" {
		t.Error(e.comp)
	}
	m := newModel(t.Context(), "", true)
	got := ansi.Strip(strings.Join(m.humanRun(r, 100), "\n"))
	for _, s := range []string{"Sunday, December 20, 2026", "Finished with 1 error and 1 warning", "took 1 min 2 s", "Needs your attention", "Close it and run macupdate again", "Updated (1)", "Already up to date"} {
		if !strings.Contains(got, s) {
			t.Errorf("falta %q en:\n%s", s, got)
		}
	}
}

// Ninguna pantalla enseña español cuando la interfaz está en inglés.
func TestEnglishScreens(t *testing.T) {
	speakEnglish(t)
	accents := regexp.MustCompile(`(?i)[áéíóúñ¿¡«]|\b(pulsa|marcar|limpiar|sin|con|para|ayuda|libres|hoy|ejemplo)\b`)
	for _, size := range [][2]int{{72, 20}, {100, 30}, {150, 42}} {
		m := newModel(t.Context(), "", true)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, c := range components {
			m.Update(resultMsg{m.gen, demoResult(c.id, 1)})
		}
		m.Update(inventoryMsg{m.gen, demoInventory()})
		m.Update(spaceMsg{m.gen, demoSpace()})
		for _, k := range []string{"1", "2", "3", "4", "5", "6", "?"} {
			m.key(k)
			m.enter = 1
			screen := ansi.Strip(m.render())
			for _, l := range strings.Split(screen, "\n") {
				if accents.MatchString(l) {
					t.Errorf("%v, pestaña %s: %q", size, k, l)
				}
				if w := ansi.StringWidth(l); l != "" && w != size[0] {
					t.Errorf("%v, pestaña %s: ancho %d en %q", size, k, w, l)
				}
			}
		}
	}
}
