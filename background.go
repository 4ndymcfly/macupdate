package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

// background es el trabajo que cambia algo. No puede morir con la ventana:
// dejaría una app cerrada, el registro a medias y brew sin nadie que lo vigile.
type background struct {
	wg     sync.WaitGroup
	closed atomic.Bool
	gone   chan struct{} // cerrado cuando ya no hay pantalla que lea los eventos
}

func newBackground() *background { return &background{gone: make(chan struct{})} }

// events devuelve un canal y cómo escribir en él sin bloquearse si no hay pantalla.
func (b *background) events() (chan any, func(any)) {
	ch := make(chan any, 256)
	return ch, func(e any) {
		select {
		case ch <- e:
		case <-b.gone:
		}
	}
}

// finish espera a que termine el paquete en curso; no se empieza ninguno más.
func (b *background) finish() {
	b.closed.Store(true)
	close(b.gone)
	done := make(chan struct{})
	go func() { b.wg.Wait(); close(done) }()
	select {
	case <-done:
		return
	case <-time.After(200 * time.Millisecond):
	}
	fmt.Fprintln(os.Stderr, tr("Terminando lo que está en marcha…"))
	<-done
}

// runPanel abre el panel. Si se cierra la ventana o se pide terminar, el trabajo
// en marcha acaba bien antes de salir.
func runPanel(ctx context.Context, config string, demo bool) error {
	m := newModel(ctx, config, demo)
	p := tea.NewProgram(m)
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		for range sig {
			p.Kill()
		}
	}()
	_, err := p.Run()
	m.bg.finish()
	if errors.Is(err, tea.ErrProgramKilled) {
		return nil
	}
	return err
}

// --- Antigüedad de la lista de Homebrew -------------------------------------

const indexMaxAge = 4 * time.Hour

// indexTime dice cuándo se comprobó por última vez la lista de versiones: brew
// update marca este archivo aunque no haya nada nuevo.
func indexTime(home string) (last time.Time) {
	files, _ := filepath.Glob(filepath.Join(home, "Library/Caches/Homebrew/api/internal/packages.*.jws.json"))
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && fi.ModTime().After(last) {
			last = fi.ModTime()
		}
	}
	return
}

func stale(t time.Time) bool { return time.Since(t) > indexMaxAge }

// ago dice una antigüedad como la diría una persona.
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < 2*time.Minute:
		return tr("de ahora mismo")
	case d < time.Hour:
		return fmt.Sprintf(tr("de hace %d min"), int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf(tr("de hace %s"), plural(int(d.Hours()), tr("hora"), tr("horas")))
	}
	return fmt.Sprintf(tr("de hace %s"), plural(int(d.Hours()/24), tr("día"), tr("días")))
}
