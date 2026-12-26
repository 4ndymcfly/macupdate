package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const humanLog = ` macupdate 1.7.1 — 23/12/2026 11:15
✔ Permisos      autorizados para toda la ejecución
↻ Homebrew      3 pendientes
--- salida de: brew upgrade --formula author/tap/ttl (código 0) ---
==> Pouring ttl
   ✔ author/tap/ttl         0.27.2 → 0.28.0                    4 s
   ✔ antigravity-cli        1.6.1,5833254750781440 → 1.6.2,5702762789470208      8 s
   ✔ antigravity-cli        1.6.1,5833254750781440 → 1.6.2,5702762789470208      1 s
--- salida de: brew upgrade --cask foo (código 1) ---
Error: Could not resolve host: x
   ✘ foo                    no se pudo actualizar
⚠ Homebrew      2 de 3 actualizados
✔ App Store     al día       0 s
✔ Limpieza      Homebrew ≈1.4GB · npm verificada      2 s
╭─ Resumen ─╮
│ Reinicia     sesiones de claude sesiones de codex │
│ Liberado     Homebrew ≈1.4GB │
│ Disco libre  68,6G → 68,9G (+249M) │
│ Duración     1m 53s │
╰─╯
✘ Terminado con errores
`

func TestHumanRun(t *testing.T) {
	m := loaded(118, 34)
	for _, w := range []int{60, 114} {
		lines := m.humanRun(parseRunLog(humanLog), w)
		for _, l := range lines {
			if ansi.StringWidth(l) > w {
				t.Errorf("línea ancha: %q", ansi.Strip(l))
			}
		}
		s := ansi.Strip(strings.Join(lines, "\n"))
		flat := strings.Join(strings.Fields(s), " ")
		for _, want := range []string{"Miércoles, 23 de diciembre de 2026 · 11:15 con macupdate", "Terminó con 1 error · duró 1 min 53 s", "Se actualizó (2)",
			"ttl 0.27.2 → 0.28.0", "antigravity-cli 1.6.1 → 1.6.2", "«Could not resolve host: x»", "Qué hacer: No se pudo resolver", "Ya estaba al día App Store",
			"Homebrew ≈1.4GB", "npm verificada", "sesiones de claude, sesiones de codex", "Libre: 68,6G → 68,9G"} {
			if !strings.Contains(flat, want) {
				t.Errorf("falta %q en:\n%s", want, s)
			}
		}
		for _, bad := range []string{"---", "código", "brew upgrade", "583325", "==>", "2 de 3"} {
			if strings.Contains(s, bad) {
				t.Errorf("sobra %q en:\n%s", bad, s)
			}
		}
	}
	if s := ansi.Strip(strings.Join(m.humanRun(parseRunLog(" macupdate panel 0.5 — 23/12/2026 12:15\n↻ Limpieza      2 tareas\n"), 90), "\n")); !strings.Contains(s, "Se interrumpió") {
		t.Error(s)
	}
}

func TestSessionStory(t *testing.T) {
	m := loaded(118, 34)
	m.tab = tabLog
	m.stories = nil
	m.addLogs([]string{"$ brew info --json=v2 --cask x  (código 0)", `  "sha256": "abc"`})
	m.tellResult(result{comp: "brew", st: stPending, items: []item{{name: "a/b/deno", old: "1", new: "2"}}})
	m.tellResult(result{comp: "mas", st: stFail, text: "no se pudo consultar"})
	r := parseRunLog(humanLog)
	m.run = &r
	m.tellEnd(evDone{fails: 1, dur: 65 * time.Second, restart: []string{"Foo"}}, "Actualización")
	s := ansi.Strip(m.render())
	for _, want := range []string{"Homebrew: 1 novedad", "deno  1 → 2", "App Store: no se pudo consultar", "Por qué foo", "terminada en 1 min 5 s, con 1 error", "Conviene reiniciar: Foo", "versión técnica"} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q en:\n%s", want, s)
		}
	}
	if strings.Contains(s, "sha256") {
		t.Error("la versión legible enseña salida técnica")
	}
	m.key("t")
	if s = ansi.Strip(m.render()); !strings.Contains(s, "sha256") || !strings.Contains(s, "versión legible") {
		t.Errorf("t no enseña la técnica:\n%s", s)
	}
}

func TestHeaderPill(t *testing.T) {
	m := loaded(118, 40)
	m.demo = false
	if m.headH() != 3 {
		t.Fatal("esta prueba necesita la cabecera grande")
	}
	for _, l := range strings.Split(ansi.Strip(m.render()), "\n")[:3] {
		if strings.Contains(l, "LISTO") != strings.Contains(l, "a la vista    ") {
			t.Errorf("%q", l)
		}
		if strings.Contains(l, "LISTO") != strings.Contains(l, "libres") {
			t.Errorf("el disco no está en la línea del estado: %q", l)
		}
	}
}

func TestCopy(t *testing.T) {
	old := toClipboard
	defer func() { toClipboard = old }()
	got := ""
	toClipboard = func(s string) error { got = s; return nil }
	dir := t.TempDir()
	file := dir + "/macupdate-20261223-111538.log"
	os.WriteFile(file, []byte(humanLog), 0o644)
	m := loaded(118, 20)
	m.demo, m.logs, m.logIdx, m.tab = false, []string{file}, 1, tabLog
	m.showLog()
	m.render()
	press := func(cmd tea.Cmd) {
		t.Helper()
		got = ""
		if cmd == nil {
			t.Fatal("no copia")
		}
		m.Update(cmd())
	}
	press(m.key("y"))
	// Entero, aunque la ventana sea pequeña, y sin colores
	if !strings.Contains(got, "Se actualizó (2)") || !strings.Contains(got, "Libre: 68,6G") || !strings.Contains(got, file) || strings.Contains(got, "\x1b") {
		t.Errorf("%q", got)
	}
	if !strings.Contains(m.note, "líneas copiadas") {
		t.Error(m.note)
	}
	m.key("t")
	press(m.key("y"))
	if !strings.Contains(got, "salida de: brew upgrade --cask foo (código 1)") {
		t.Errorf("técnica: %q", got)
	}
	var cmd tea.Cmd
	m.render()
	for _, z := range m.zones {
		if z.idx == copyZone {
			line := ansi.Strip(strings.Split(m.render(), "\n")[z.y])
			if !strings.Contains(ansi.Cut(line, z.x0, z.x1), "copiar") {
				t.Errorf("la zona no cae sobre el botón: %q", ansi.Cut(line, z.x0, z.x1))
			}
			cmd = m.click(z.x0+2, z.y)
			break
		}
	}
	press(cmd)
	m.tab = tabPanel
	if m.key("y") != nil {
		t.Error("en Panel no hay nada que copiar")
	}
}

// Usa un portapapeles secundario: el del usuario no se toca.
func TestPbcopyAccents(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	const s = "Limpieza ✔ «añadió» 1 → 2"
	if err := pbcopy(s, "-pboard", "ruler"); err != nil {
		t.Skip(err)
	}
	c := exec.Command("/usr/bin/pbpaste", "-pboard", "ruler")
	c.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	if out, _ := c.Output(); string(out) != s {
		t.Errorf("%q", out)
	}
}
