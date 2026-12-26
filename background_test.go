package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/creack/pty"
)

// Con PANEL_REAL=1, el propio ejecutable de las pruebas hace de panel.
func TestMain(m *testing.M) {
	if os.Getenv("PANEL_REAL") == "1" {
		pollEvery, quitWait, openWait, launchWait = 50*time.Millisecond, 2*time.Second, 2*time.Second, 200*time.Millisecond
		if err := runPanel(context.Background(), os.Getenv("HOME")+"/config.zsh", false); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func index(home string, age time.Duration) {
	os.WriteFile(home+"/config.zsh", []byte("GREEDY_CASKS=(nada)\nMANUAL_CASKS=(nada)\nPKG_APPS=()\nRELAUNCH_CASKS=()\n"), 0o644)
	f := home + "/Library/Caches/Homebrew/api/internal/packages.x.jws.json"
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, nil, 0o644)
	os.Chtimes(f, time.Now().Add(-age), time.Now().Add(-age))
}

func TestStaleIndex(t *testing.T) {
	for _, c := range []struct {
		scenario string
		age      time.Duration
		updated  bool
		st       status
		text     string
	}{
		{"fresca", time.Hour, false, stOK, "al día"},
		{"vieja", 5 * time.Hour, true, stOK, "al día"},
		{"noupdate", 72 * time.Hour, true, stWarn, "de hace 3 días"},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			s := newSandbox(t, c.scenario, "", false)
			index(s.home, c.age)
			m := newModel(context.Background(), s.home+"/config.zsh", false)
			m.Update(tea.WindowSizeMsg{Width: 118, Height: 34})
			m.start()
			if m.updating != c.updated {
				t.Fatalf("actualizando la lista: %v", m.updating)
			}
			if c.updated {
				m.bg.wg.Wait()
				calls, _ := os.ReadFile(s.home + "/calls")
				if !strings.Contains(string(calls), "brew update\n") {
					t.Fatalf("no actualiza la lista:\n%s", calls)
				}
				msg := indexMsg{auto: true}
				if c.scenario == "noupdate" {
					msg.code, msg.out = 1, "Error: Could not resolve host: x"
				}
				m.Update(m.handleInstall(msg)())
			} else {
				m.addResult(query(context.Background(), components[0], s.home+"/config.zsh"))
			}
			if r := m.res["brew"]; r.st != c.st || !strings.Contains(r.text, c.text) {
				t.Errorf("%+v", r)
			}
		})
	}
}

// Cerrar la ventana a mitad: acaba el paquete, reabre la app, no empieza otro.
func TestWindowClosed(t *testing.T) {
	for _, how := range []string{"ventana", "SIGTERM"} {
		t.Run(how, func(t *testing.T) {
			s := newSandbox(t, "slow", "Foreground", true)
			index(s.home, 0)
			c := exec.Command(os.Args[0])
			c.Env = append(os.Environ(), "PANEL_REAL=1", "TERM=xterm-256color")
			tty, err := pty.StartWithSize(c, &pty.Winsize{Rows: 34, Cols: 118})
			if err != nil {
				t.Fatal(err)
			}
			defer tty.Close()
			go func() {
				b := make([]byte, 65536)
				for {
					if _, err := tty.Read(b); err != nil {
						return
					}
				}
			}()
			calls := func() string { b, _ := os.ReadFile(s.home + "/calls"); return string(b) }
			until := func(what string, ok func() bool) {
				t.Helper()
				for end := time.Now().Add(6 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
					if time.Now().After(end) {
						c.Process.Kill()
						t.Fatalf("no llega: %s\n%s", what, calls())
					}
				}
			}
			until("las consultas", func() bool { return strings.Contains(calls(), "softwareupdate") })
			time.Sleep(time.Second)
			tty.Write([]byte("\r"))
			until("la confirmación", func() bool { return strings.Contains(calls(), "brew info --json=v2 --cask foo") })
			time.Sleep(500 * time.Millisecond)
			tty.Write([]byte(" "))
			time.Sleep(200 * time.Millisecond)
			tty.Write([]byte("\r"))
			until("la instalación", func() bool { return strings.Contains(calls(), "brew upgrade --cask foo") })
			// El propio brew falso busca la app con pgrep y anota ABIERTA si la ve:
			// mirar desde aquí a la vez confundiría ese pgrep con la app.
			time.Sleep(300 * time.Millisecond)
			if strings.Contains(calls(), "ABIERTA") || s.open() {
				t.Fatal("la app debía estar cerrada en este momento")
			}
			if how == "ventana" {
				tty.Close() // el sistema avisa al panel con SIGHUP
			} else {
				c.Process.Signal(syscall.SIGTERM)
			}
			time.Sleep(300 * time.Millisecond)
			if lk, err := lock(s.home); err == nil {
				lk.Close()
				t.Error("suelta el bloqueo con brew todavía en marcha")
			}
			done := make(chan error, 1)
			go func() { done <- c.Wait() }()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("sale con error: %v", err)
				}
			case <-time.After(15 * time.Second):
				c.Process.Kill()
				t.Fatal("no termina")
			}
			if !s.open() {
				t.Error("no reabre la app")
			}
			if strings.Contains(calls(), "zeta") && strings.Contains(calls(), "upgrade --cask zeta") {
				t.Error("empieza otro paquete con la ventana cerrada")
			}
			if !strings.Contains(calls(), "Actualización terminada · 1 actualizado · se paró antes de acabar") {
				t.Errorf("no avisa con la ventana cerrada:\n%s", calls())
			}
			fs := logFiles(s.home)
			if len(fs) != 1 {
				t.Fatal("registros:", fs)
			}
			b, _ := os.ReadFile(fs[0])
			r := parseRunLog(string(b))
			if !r.finished || !strings.Contains(r.stopped, "se cerró la ventana: 1 sin empezar") || find(r, "foo").icon != "✔" {
				t.Errorf("registro:\n%s", b)
			}
			hist, _ := os.ReadFile(s.home + "/Library/Logs/macupdate/history.tsv")
			if runs, _ := parseHistory(string(hist)); len(runs) != 1 || runs[0].updates != 1 {
				t.Errorf("historial: %q", hist)
			}
		})
	}
}
