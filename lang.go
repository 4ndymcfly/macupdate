package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Idioma. Los textos del código están en español y son la clave de su
// traducción (english, en lang_en.go), como en gettext. Lo que se compara o se
// guarda (el estado en history.tsv, por ejemplo) no se traduce.

var inEnglish bool

// tr traduce un texto. lang_test.go comprueba que no falte ninguno.
func tr(s string) string {
	if inEnglish {
		if t, ok := english[s]; ok {
			return t
		}
	}
	return s
}

var uiLang = regexp.MustCompile(`(?m)^UI_LANG=["']?([a-z]+)`)

// wantsEnglish decide el idioma: MACUPDATE_LANG, después UI_LANG del archivo de
// configuración y, si no, el del Mac. Español si es español; si no, inglés.
func wantsEnglish(config string) bool {
	lang := os.Getenv("MACUPDATE_LANG")
	if lang == "" {
		if m := uiLang.FindStringSubmatch(config); m != nil && m[1] != "auto" {
			lang = m[1]
		}
	}
	if lang == "" {
		out, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
		if m := regexp.MustCompile(`[a-z]{2}`).Find(out); m != nil {
			lang = string(m)
		} else {
			lang = os.Getenv("LANG")
		}
	}
	return !strings.HasPrefix(strings.ToLower(lang), "es")
}

// saysAny dice si un texto de un log contiene una frase, en español o en inglés:
// los logs guardados pueden estar en cualquiera de los dos idiomas.
func saysAny(s, phrase string) bool {
	return strings.Contains(s, phrase) || strings.Contains(s, english[phrase])
}

func cutAny(s, phrase string) (string, bool) {
	if v, ok := strings.CutPrefix(s, phrase); ok {
		return v, true
	}
	return strings.CutPrefix(s, english[phrase])
}

func startsAny(s, phrase string) bool { _, ok := cutAny(s, phrase); return ok }

// dec pone el separador decimal del idioma.
func dec(s string) string {
	if inEnglish {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

// textErr es un error fijo que se traduce al enseñarlo.
type textErr string

func (e textErr) Error() string { return tr(string(e)) }
