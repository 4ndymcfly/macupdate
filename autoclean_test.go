package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// updated deja el panel justo después de una actualización que ha acabado con d.
func updated(t *testing.T, w, h int, d evDone) *model {
	t.Helper()
	s, _, _ := cleanBox(t, "ok")
	index(s.home, 0)
	m := loaded(w, h)
	m.demo, m.home, m.config = false, s.home, s.home+"/config.zsh"
	m.jobRow, m.running, m.events = []int{0}, true, make(chan any)
	close(m.events)
	m.rows[0].phase = phDone
	if d.fails > 0 {
		m.rows[0].phase, m.rows[0].text = phFailed, "no se pudo actualizar"
	}
	return m
}

func pour(m *model, d evDone) {
	if cmd := m.handleInstall(eventMsg{d}); cmd != nil && m.planning {
		m.handleInstall(m.inspectNow())
	}
}

// inspectNow hace en el acto lo que openClean pide en segundo plano.
func (m *model) inspectNow() cleanMsg {
	return cleanMsg{m.gen, m.newInstaller(func(any) {}).inspectClean(m.home)}
}

// Al acabar de actualizar se abre sola la vista previa de limpieza, sin borrar nada.
func TestCleanAfterUpdate(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {118, 34}} {
		check := func(m *model, want ...string) {
			t.Helper()
			s := ansi.Strip(m.render())
			if n := len(strings.Split(s, "\n")); n != m.h {
				t.Errorf("%v: %d líneas\n%s", size, n, s)
			}
			for _, w := range want {
				if !strings.Contains(s, w) {
					t.Errorf("%v: falta %q\n%s", size, w, s)
				}
			}
		}
		m := updated(t, size[0], size[1], evDone{})
		if m.handleInstall(eventMsg{evDone{ok: 1, dur: 75 * time.Second}}); !m.planning {
			t.Fatal("no mira qué limpiar al acabar")
		}
		check(m, "Todo actualizado", "Mirando qué se puede limpiar")
		if m.key("enter"); !m.planning || !m.summary {
			t.Error("una tecla mientras mira no debe perder la limpieza")
		}
		m.handleInstall(m.inspectNow())
		if m.clean == nil || m.running || !m.clean[0].on {
			t.Fatalf("no se abre la vista previa: %+v", m.clean)
		}
		check(m, "nada se borra hasta que confirmes", "Actualización: 1 de 1", "intro limpiar", "Logs antiguos")
		gen := m.gen
		if cmd := m.key("esc"); cmd == nil || m.clean != nil || m.gen == gen || m.summary || !strings.Contains(m.note, "no se ha borrado nada") {
			t.Errorf("cancelar debe volver a consultar: %q", m.note)
		}

		// Sin nada marcado también se vuelve a consultar
		m = updated(t, size[0], size[1], evDone{})
		pour(m, evDone{ok: 1})
		for i := range m.clean {
			m.clean[i].on = false
		}
		gen = m.gen
		if m.key("enter"); m.gen == gen || !strings.Contains(m.note, "nada marcado") {
			t.Errorf("sin marcar nada: %q", m.note)
		}

		// Con fallos se abre igual, con ese componente sin marcar y el fallo a la vista
		m = updated(t, size[0], size[1], evDone{fails: 1})
		pour(m, evDone{fails: 1, restart: []string{"Kitty"}})
		if m.clean == nil || m.clean[0].on {
			t.Fatalf("tras un fallo: %+v", m.clean)
		}
		check(m, "Actualización: 0 de 1", "Última (2)", "Reinicia: Kitty")

		// El resultado de actualizar sigue a la vista al acabar de limpiar
		m.running = true
		m.event(evDone{ok: 1})
		check(m, "Limpieza terminada", "Actualización: 0 de 1")

		// Si la paraste tú, no se abre; c sí
		m = updated(t, size[0], size[1], evDone{})
		m.handleInstall(eventMsg{evDone{ok: 1, stopped: true}})
		if m.planning || !m.summary {
			t.Error("tras pararla no debe abrirse sola")
		}
		if m.key("c"); !m.planning {
			t.Error("c debe abrir la limpieza desde el resultado")
		}

		// Si no llegó a empezar, tampoco
		m = updated(t, size[0], size[1], evDone{})
		if m.handleInstall(eventMsg{evDone{err: "ocupado"}}); m.planning || m.note != "ocupado" {
			t.Error("sin actualización no hay limpieza")
		}
	}
}
