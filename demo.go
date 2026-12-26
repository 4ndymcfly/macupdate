package main

import (
	"fmt"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Todo lo de este archivo son datos inventados para --demo.

const demoStep = 80 * time.Millisecond

var demoMB = []float64{113, 747, 8, 234, 89, 160, 324, 95}

func demoResult(id string, d time.Duration) result {
	r := result{comp: id, dur: d, logs: []string{tr("[simulado] consulta de ") + id}}
	add := func(kind, name, old, new string) {
		r.items = append(r.items, item{comp: id, kind: kind, name: name, old: old, new: new})
	}
	switch id {
	case "brew":
		add("cask", tr("app-ejemplo-uno"), "1.0.0", "1.1.0")
		add("cask", tr("app-ejemplo-dos"), "26.1", "26.2")
		add("formula", tr("herramienta-tres"), "0.9.8", "0.9.9")
		add("cask", tr("editor-cuatro"), "3.4", "3.5")
	case "mas":
		add("mas", tr("App de la Store"), "5.0", "5.1")
	case "claude", "codex":
		add("", id, "1.0.0", "1.0.1")
	}
	return pendingOr(r, tr("al día"))
}

func demoInventory() inventory {
	var inv inventory
	for i := range 40 {
		kind := []string{"cask", "formula", "mas"}[i*3/40]
		inv.pkgs = append(inv.pkgs, pkg{kind, fmt.Sprintf(tr("%s-ejemplo-%02d"), kind, i+1), fmt.Sprintf("%d.%d", i%7+1, i%10), ""})
	}
	return inv
}

func demoSpace() space {
	const g = 1 << 30
	return space{total: 228 * g, free: 69 * g, entries: []spaceEntry{
		{tr("Fórmulas de Homebrew"), tr("programas instalados"), 4 * g, false},
		{tr("Descargas de Homebrew"), tr("la tecla c las limpia"), g * 7 / 5, false},
		{tr("Claude, versión en uso"), tr("se conserva"), g / 3, false},
		{tr("Claude, otras versiones"), tr("la tecla c borra las que sobran"), g * 2 / 3, false},
		{tr("Caché de npm"), tr("macupdate solo la verifica"), g / 6, false},
	}}
}

func demoHistory() (runs []runRec) {
	now := time.Now()
	for i, n := range []int{4, 0, 7, 12, 3, 9, 1, 15, 6, 2, 11, 5} {
		st := "ok"
		if i%5 == 3 {
			st = "avisos"
		}
		runs = append(runs, runRec{now.AddDate(0, 0, i-12), "demo", time.Duration(15+n*7) * time.Second, n, int64(n) << 27, st})
	}
	return
}

func (m *model) tick() tea.Cmd {
	gen := m.gen
	return tea.Tick(demoStep, func(time.Time) tea.Msg { return demoTick{gen} })
}

// advance mueve un elemento de cada componente a la vez: componentes en
// paralelo y, dentro de cada uno, en orden (brew no admite dos instalaciones).
// Hasta el 80 % es descarga; el resto, instalación.
func (m *model) advance() tea.Cmd {
	busy := map[string]bool{}
	m.elapsed += demoStep
	// Velocidad con altibajos, para que la curva tenga vida
	x := m.elapsed.Seconds()
	step := 18 * (0.75 + 0.2*math.Sin(x*1.7) + 0.12*math.Sin(x*5.3))
	var got float64
	for i := range m.rows {
		r := &m.rows[i]
		if !r.on || r.done >= 1 || busy[r.comp] {
			continue
		}
		busy[r.comp] = true
		if r.done < 0.8 {
			r.done = min(0.8, r.done+0.8*step/max(r.mb, 1))
			got += step
		} else {
			r.done = min(1, r.done+0.02)
		}
		if r.done >= 1 {
			m.addLogs([]string{fmt.Sprintf(tr("[simulado] ✔ %s %s → %s"), r.name, r.old, r.new)})
		}
	}
	m.speed = append(m.speed, got/demoStep.Seconds())
	if len(busy) == 0 {
		m.running, m.summary, m.enter = false, true, 0
		return nil
	}
	return m.tick()
}

const demoLog = ` macupdate demo — ejecución inventada
✔ Permisos      autorizados para toda la ejecución
--- consulta: brew outdated --verbose --cask (código 0) ---
app-ejemplo-uno (1.0.0) != 1.1.0
app-ejemplo-dos (26.1) != 26.2
↻ Homebrew      3 pendientes
--- salida de: brew upgrade --cask app-ejemplo-uno (código 0) ---
==> Upgrading app-ejemplo-uno
🍺  app-ejemplo-uno was successfully upgraded.
   ✔ app-ejemplo-uno        1.0.0 → 1.1.0                    8 s
--- salida de: brew upgrade --cask app-ejemplo-dos (código 1) ---
==> Fetching downloads for: app-ejemplo-dos
Error: Download failed on Cask 'app-ejemplo-dos' with message: Could not resolve host: ejemplo.invalid
   ✘ app-ejemplo-dos        no se pudo actualizar
   ⚠ editor-cuatro          omitida: Editor Cuatro está abierta
⚠ Homebrew      1 de 3 actualizados
Homebrew — 21 s
--- consulta: mas outdated (código 0) ---
1  App de la Store  (5.0 -> 5.1)
↻ App Store     1 pendiente
--- salida de: mas_upgrade 1 (código 0) ---
==> Updated App de la Store (5.1) in /Applications/App de la Store.app
--- consulta: mas list (código 0) ---
2  Otra App  (1.0)
   ⚠ App de la Store        versión sin confirmar
⚠ App Store     0 de 1 actualizadas
--- salida de: codex update (código 1) ---
Error: CLI update succeeded, but the background server update failed.
Caused by:
    0: error sending request
    1: No route to host (os error 65)
--- salida de: retry_codex_daemon (código 0) ---
{"status":"updated"}
✔ codex         1.0.0 → 1.0.1                               20 s
╭─ Resumen ─╮
│ Reinicia     sesiones de codex │
│ Duración     1m 02s │
╰─╯
✘ Terminado con errores:
`

// La misma ejecución, en inglés.
const demoLogEN = ` macupdate demo — made-up run
✔ Permissions   granted for the whole run
--- query: brew outdated --verbose --cask (code 0) ---
example-app-one (1.0.0) != 1.1.0
example-app-two (26.1) != 26.2
↻ Homebrew      3 pending
--- output of: brew upgrade --cask example-app-one (code 0) ---
==> Upgrading example-app-one
🍺  example-app-one was successfully upgraded.
   ✔ example-app-one        1.0.0 → 1.1.0                    8 s
--- output of: brew upgrade --cask example-app-two (code 1) ---
==> Fetching downloads for: example-app-two
Error: Download failed on Cask 'example-app-two' with message: Could not resolve host: example.invalid
   ✘ example-app-two        could not be updated
   ⚠ editor-four            skipped: Editor Four is open
⚠ Homebrew      1 of 3 updated
Homebrew — 21 s
--- query: mas outdated (code 0) ---
1  Store App  (5.0 -> 5.1)
↻ App Store     1 pending
--- output of: mas_upgrade 1 (code 0) ---
==> Updated Store App (5.1) in /Applications/Store App.app
--- query: mas list (code 0) ---
2  Other App  (1.0)
   ⚠ Store App              version not confirmed
⚠ App Store     0 of 1 updated
--- output of: codex update (code 1) ---
Error: CLI update succeeded, but the background server update failed.
Caused by:
    0: error sending request
    1: No route to host (os error 65)
--- output of: retry_codex_daemon (code 0) ---
{"status":"updated"}
✔ codex         1.0.0 → 1.0.1                               20 s
╭─ Summary ─╮
│ Restart      codex sessions │
│ Duration     1m 02s │
╰─╯
✘ Finished with errors:
`
