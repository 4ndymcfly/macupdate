package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// TestShots escribe las pantallas del README tal como las dibuja el panel, con los
// datos inventados de --demo. Solo se ejecuta con SHOTS=carpeta (tools/shots.py).
func TestShots(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		t.Skip("sin SHOTS")
	}
	speakEnglish(t)
	const w, h = 124, 36
	load := func(dark bool) *model {
		m := newModel(t.Context(), "", true)
		m.nerd = false
		m.t = newTheme(dark, false)
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		for i, c := range components {
			m.Update(resultMsg{m.gen, demoResult(c.id, time.Duration(i+4)*170*time.Millisecond)})
		}
		m.Update(inventoryMsg{m.gen, demoInventory()})
		m.Update(spaceMsg{m.gen, demoSpace()})
		m.enter = 1
		return m
	}
	save := func(name string, m *model) {
		if err := os.WriteFile(filepath.Join(dir, name+".ans"), []byte(m.render()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, theme := range []string{"dark", "light"} {
		m := load(theme == "dark")
		save("dashboard-"+theme, m)
		for i, name := range map[int]string{tabRun: "last-run", tabHistory: "history", tabSpace: "storage"} {
			m.goTab(i)
			m.enter = 1
			save(name+"-"+theme, m)
		}
		m.goTab(tabPanel)
		m.enter = 1
		m.clean = shotTasks()
		m.cleanCur = 5
		save("cleanup-"+theme, m)
	}

	// Una simulación completa, fotograma a fotograma, para la animación
	m := load(true)
	n := 0
	frame := func() { save(fmt.Sprintf("frame-%03d", n), m); n++ }
	for range 8 {
		m.frame += 2
		frame()
	}
	m.launch()
	for i := 0; m.running; i++ {
		m.advance()
		m.frame += 2
		if i%3 == 0 {
			frame()
		}
	}
	for range 14 {
		m.frame += 2
		m.enter = 1
		frame()
	}
}

func shotTasks() []cleanTask {
	task := func(id, label, what, size string, on bool, items ...string) cleanTask {
		return cleanTask{id: id, label: tr(label), what: tr(what), size: size, ready: on, on: on, items: items}
	}
	const only = "Borra solo la caché. No toca historial, sesiones, contraseñas ni formularios."
	return []cleanTask{
		task("brew", "Descargas de Homebrew", "", "≈1.4GB", true),
		task("claude", "Versiones de Claude", "", "682.4M", true),
		task("npm", "Caché de npm", "", tr("verificar"), true),
		task("tm", "Time Machine", "", "3 snapshots"+tr(" · pide permiso"), true),
		task("safari", "Caché de Safari", only, tr("limpio"), false),
		task("chrome", "Caché de Chrome", only, "914.0M", true, "Default/Cache", "Default/Code Cache"),
		task("podcasts", "Episodios de Podcasts", "", "2.1G", true),
		task("dev", "Cachés de desarrollo", "", "1.8G", true),
		task("logs", "Logs antiguos", "", "2 logs", true),
	}
}
