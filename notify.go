package main

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// notice resume en una línea cómo ha acabado, para el aviso de macOS.
func notice(d evDone, clean bool) string {
	what, did := tr("Actualización"), plural(d.ok, tr("actualizado"), tr("actualizados"))
	if clean {
		what, did = tr("Limpieza"), plural(d.ok, tr("tarea hecha"), tr("tareas hechas"))
		if d.freed >= 1<<20 {
			did = size(d.freed) + tr(" liberados")
		}
	}
	icon, end := "✔", tr(" terminada")
	switch {
	case d.fails > 0:
		icon, end = "✘", tr(" con ")+plural(d.fails, tr("error"), tr("errores"))
	case d.warns > 0:
		icon, end = "⚠", tr(" con ")+plural(d.warns, tr("aviso"), tr("avisos"))
	}
	parts := []string{icon + " " + what + end, did}
	if d.stopped {
		parts = append(parts, tr("se paró antes de acabar"))
	}
	if len(d.restart) > 0 {
		parts = append(parts, tr("reinicia ")+strings.Join(d.restart, ", "))
	}
	return strings.Join(parts, " · ")
}

// notify enseña un aviso de macOS. El texto va como argumento, nunca dentro del
// guion; si no se puede mostrar, no pasa nada.
func notify(text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exec.CommandContext(ctx, "osascript", "-e", "on run argv",
		"-e", "display notification (item 1 of argv) with title \"macupdate\"", "-e", "end run", text).Run()
}
