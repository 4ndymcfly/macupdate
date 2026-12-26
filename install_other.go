package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var retryWait = 10 * time.Second // antes de reintentar el servidor de Codex

// logName es el nombre de cada componente en los logs de macupdate.
func logName(comp string) string {
	return map[string]string{"brew": "Homebrew", "mas": "App Store"}[comp] + map[string]string{"claude": "claude", "codex": "codex"}[comp]
}

// version consulta una versión y la deja en el log.
func (in *installer) version(bin string) string {
	out, code, _ := in.r.run(bin, "--version")
	in.record(out, code, bin, "--version")
	return verRe.FindString(out)
}

// upgradeMas actualiza una app de la App Store. mas necesita ser administrador:
// el Apple Watch lo autoriza en cada app.
func (in *installer) upgradeMas(ctx context.Context, i int, j *job) level {
	set := func(p phase, text string) { in.emit(evPhase{i, p, text}) }
	set(phInstall, tr("esperando tu autorización"))
	stage := 0
	out, code := in.act(ctx, func(s *screen) {
		text := s.text()
		switch {
		case stage < 3 && (strings.Contains(text, "==> Downloaded") || strings.Contains(text, "==> Updating")):
			stage = 3
			set(phInstall, tr("instalando"))
		case stage < 2 && s.percent() > 0:
			stage = 2
			set(phDownload, "")
		case stage < 1 && strings.Contains(text, "==> Downloading"):
			stage = 1
			set(phInstall, tr("descargando"))
		}
		if stage == 2 {
			in.emit(evFrac{i, s.percent() / 100})
		}
	}, "sudo", "mas", "upgrade", j.id)
	if code != 0 {
		in.sub("✘", j.name, tr("no se pudo actualizar"))
		set(phFailed, tr("no se pudo actualizar"))
		return lvFail
	}
	list, lcode, _ := in.r.run("mas", "list")
	in.record(list, lcode, "mas", "list")
	ok := regexp.MustCompile(`(?m)^\s*` + j.id + `\s.*\(` + regexp.QuoteMeta(j.new) + `\)\s*$`).MatchString(list)
	if m := masPath.FindStringSubmatch(out); !ok && m != nil { // mas list depende de Spotlight y puede ir con retraso
		q := []string{"plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", m[1] + "/Contents/Info.plist"}
		have, qcode, _ := in.r.run(q...)
		in.record(have, qcode, q...)
		ok = strings.TrimSpace(have) == j.new
	}
	if !ok {
		in.sub("⚠", j.name, tr("versión sin confirmar"))
		set(phFailed, tr("versión sin confirmar"))
		return lvWarn
	}
	in.done(i, j, j.new)
	return lvOK
}

var masPath = regexp.MustCompile(`==> Updated .* in (/.*\.app)`)

// done anota un paquete actualizado y la versión que ha quedado.
func (in *installer) done(i int, j *job, version string) {
	j.ok, j.new = true, version
	in.sub("✔", j.name, j.old+" → "+j.new)
	in.emit(evPhase{i, phDone, version})
}

// upgradeCLI actualiza claude o codex con su propio actualizador.
func (in *installer) upgradeCLI(ctx context.Context, i int, j *job) (lv level, restart string) {
	set := func(p phase, text string) { in.emit(evPhase{i, p, text}) }
	server := filepath.Join(in.r.home, ".codex/packages/app-server-daemon/current/bin/codex")
	set(phInstall, tr("actualizando"))
	if j.name == tr("codex (servidor)") {
		msg := in.codexServer(ctx, server, in.version("codex"))
		if msg != "" {
			in.sub("⚠", j.name, msg)
			set(phFailed, msg)
			return lvWarn, ""
		}
		in.done(i, j, in.version(server))
		return
	}
	// --bare: sin hooks, que al actualizar dispararían avisos de fin de sesión
	args := []string{"claude", "--bare", "update"}
	if j.comp == "codex" {
		args = []string{"codex", "update"}
	}
	out, code := in.act(ctx, nil, args...)
	// codex actualiza el CLI y luego su servidor: puede fallar solo lo segundo
	serverFailed := j.comp == "codex" && strings.Contains(out, "CLI update succeeded, but the background server update failed")
	if code != 0 && !serverFailed {
		in.sub("✘", j.name, tr("no se pudo actualizar"))
		set(phFailed, tr("no se pudo actualizar"))
		return lvFail, ""
	}
	after := in.version(j.comp)
	if after == "" || after == j.old {
		msg := tr("versión sin confirmar")
		if after != "" {
			msg = tr("sigue en ") + after + tr(": su actualizador aún no ofrece la ") + j.new
		}
		in.sub("⚠", j.name, msg)
		set(phFailed, msg)
		return lvWarn, ""
	}
	in.done(i, j, after)
	restart = fmt.Sprintf(tr("sesiones de %s"), j.comp)
	if _, err := os.Stat(server); j.comp != "codex" || (err != nil && !serverFailed) {
		return
	}
	set(phInstall, tr("comprobando su servidor"))
	if serverFailed {
		time.Sleep(retryWait)
	}
	if msg := in.codexServer(ctx, server, after); msg != "" {
		in.sub("⚠", tr("codex (servidor)"), msg)
		set(phSkipped, tr("actualizado, pero falta su servidor"))
		return lvWarn, restart
	}
	in.emit(evPhase{i, phDone, after})
	return
}

// codexServer deja el servidor en segundo plano en la versión del CLI. Devuelve
// el problema, o nada si coincide.
func (in *installer) codexServer(ctx context.Context, bin, want string) string {
	installed := func() string {
		if _, err := os.Stat(bin); err != nil {
			return ""
		}
		return in.version(bin)
	}
	if want != "" && installed() == want {
		return ""
	}
	if _, code := in.act(ctx, nil, "codex", "app-server", "daemon", "update"); code != 0 {
		return tr("servidor sin actualizar; reinténtalo con: codex app-server daemon update")
	}
	if have := installed(); have == "" || have != want {
		return tr("servidor sin confirmar (instalado: ") + have + ", CLI: " + want + ")"
	}
	return ""
}
