package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// configPath es el archivo que comparten el panel y macupdate.sh. Es opcional.
func configPath(home string) string {
	if p := os.Getenv("MACUPDATE_CONFIG"); p != "" {
		return p
	}
	return filepath.Join(home, ".config/macupdate/config.zsh")
}

// readConfig devuelve el texto de la configuración, o nada si no existe.
func readConfig(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

// Líneas de comentario enteras y comentarios al final de una línea.
var comment = regexp.MustCompile(`(?m)^[ \t]*#.*$|[ \t]+#[^"\n]*$`)

func uncomment(s string) string { return comment.ReplaceAllString(s, "") }

// caskList lee una lista de nombres, con o sin comillas. Si falta, está vacía.
func caskList(config, name string) []string {
	re := regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(name) + `=\((.*?)\)`)
	m := re.FindStringSubmatch(uncomment(config))
	if m == nil {
		return nil
	}
	return strings.Fields(strings.NewReplacer(`"`, "", `'`, "").Replace(m[1]))
}

var biometricPAM = regexp.MustCompile(`(?m)^\s*auth\s+\S+\s+\S*pam_(tid|watchid)\.so`)

// biometricSudo dice si sudo puede autorizarse con Touch ID o el Apple Watch. El
// panel lo necesita: no tiene dónde escribir una contraseña.
var biometricSudo = func() bool {
	for _, f := range []string{"/etc/pam.d/sudo_local", "/etc/pam.d/sudo"} {
		if data, err := os.ReadFile(f); err == nil && biometricPAM.Match(data) {
			return true
		}
	}
	return false
}
