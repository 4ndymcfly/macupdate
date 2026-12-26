package main

import "testing"

func TestNotice(t *testing.T) {
	for _, c := range []struct {
		d     evDone
		clean bool
		want  string
	}{
		{evDone{ok: 3}, false, "✔ Actualización terminada · 3 actualizados"},
		{evDone{ok: 1, warns: 1, restart: []string{"Foo"}}, false, "⚠ Actualización con 1 aviso · 1 actualizado · reinicia Foo"},
		{evDone{fails: 2, warns: 1, stopped: true}, false, "✘ Actualización con 2 errores · 0 actualizados · se paró antes de acabar"},
		{evDone{ok: 2, freed: 68 << 20}, true, "✔ Limpieza terminada · 68,0M liberados"},
		{evDone{ok: 2}, true, "✔ Limpieza terminada · 2 tareas hechas"},
	} {
		if got := notice(c.d, c.clean); got != c.want {
			t.Errorf("%q, esperaba %q", got, c.want)
		}
	}
}
