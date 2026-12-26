package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// browser es un navegador (o Podcasts) y los sitios donde guarda solo caché. El
// historial, las cookies, las contraseñas y la biblioteca están en otras carpetas.
type browser struct {
	id, name    string
	label, what string
	proc        string // final de la ruta de su ejecutable
	places      []place
}

type place struct {
	base string   // carpeta, desde la de usuario
	pats []string // lo que se borra dentro de base; admite *
}

const onlyCache = "Borra solo la caché. No toca historial, sesiones, contraseñas ni formularios."

var browsers = []browser{
	// Safari se ejecuta desde /System/Cryptexes, no desde /Applications. La barra
	// inicial evita confundirlo con «AdGuard for Safari.app».
	{"safari", "Safari", "Caché de Safari", onlyCache, "/Safari.app/Contents/MacOS/Safari",
		[]place{{"Library/Containers/com.apple.Safari/Data/Library/Caches/com.apple.Safari", []string{"WebKitCache"}}}},
	{"chrome", "Chrome", "Caché de Chrome", onlyCache, "/Google Chrome.app/Contents/MacOS/Google Chrome",
		[]place{{"Library/Caches/Google/Chrome", []string{"*/Cache", "*/Code Cache"}}}},
	// Podcasts guarda entero cada episodio que se reproduce (StreamedMedia), aunque
	// las descargas estén desactivadas. La segunda carpeta es la de otras versiones.
	{"podcasts", "Podcasts", "Episodios de Podcasts",
		"Borra los episodios guardados en este Mac. No toca tu biblioteca ni por dónde vas.",
		"/Podcasts.app/Contents/MacOS/Podcasts",
		[]place{{"Library/Group Containers/243LU875E5.groups.com.apple.podcasts/Library/Cache",
			[]string{"Assets/StreamedMedia", "*.mp3", "*.m4a", "*.aac", "*.wav", "*.mp4", "*.m4v", "*.mov"}},
			{"Library/Containers/com.apple.podcasts/Data/tmp", []string{"StreamedMedia"}}}},
}

func browserByID(id string) (browser, bool) {
	for _, b := range browsers {
		if b.id == id {
			return b, true
		}
	}
	return browser{}, false
}

// browserOpen dice si está abierto. Si no se puede saber, devuelve un error.
func (in *installer) browserOpen(b browser) (bool, error) {
	_, code, err := in.r.run("pgrep", "-f", regexp.QuoteMeta(b.proc)+"( |$)")
	switch {
	case err == nil && code == 0:
		return true, nil
	case code == 1: // pgrep no ha encontrado ninguno
		return false, nil
	}
	return false, errors.New(tr("no se pudo saber si ") + b.name + tr(" está abierto"))
}

// openBrowsers son los navegadores marcados que hay que cerrar antes de limpiar.
func (in *installer) openBrowsers(tasks []cleanTask) (open []string, err error) {
	for _, t := range tasks {
		if b, ok := browserByID(t.id); ok && t.on {
			up, err := in.browserOpen(b)
			if err != nil {
				return nil, err
			}
			if up {
				open = append(open, b.name)
			}
		}
	}
	return open, nil
}

// caches devuelve las carpetas y archivos de caché que tienen algo y lo que ocupan. No sigue
// enlaces: si la ruta no es la de siempre, da un error y no se borra nada.
func (b browser) caches(home string) (dirs []string, total int64, err error) {
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return nil, 0, err
	}
	for _, pl := range b.places {
		base := filepath.Join(home, pl.base)
		if _, err := os.ReadDir(base); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, 0, err
		}
		for _, pat := range pl.pats {
			found, _ := filepath.Glob(filepath.Join(base, pat))
			for _, d := range found {
				if real, err := filepath.EvalSymlinks(d); err != nil || real != d {
					return nil, 0, errors.New(tr("la caché no está donde se esperaba"))
				}
				n, files, err := cacheUsage(d)
				if err != nil {
					return nil, 0, err
				}
				if files > 0 {
					dirs, total = append(dirs, d), total+n
				}
			}
		}
	}
	return dirs, total, nil
}

// cacheUsage cuenta una sola vez los archivos con varios nombres (enlaces duros).
func cacheUsage(dir string) (total int64, files int, err error) {
	seen := map[uint64]bool{}
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil // el navegador puede borrar mientras se mira
		}
		if err != nil || d.IsDir() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		files++
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && !seen[st.Ino] {
			seen[st.Ino] = true
			total += st.Blocks * 512
		}
		return nil
	})
	return
}

func cacheErr(err error) string {
	if errors.Is(err, os.ErrPermission) {
		return tr("macOS no da permiso para ver esta caché")
	}
	return err.Error()
}

func seeBrowser(b browser, home string) cleanTask {
	t := cleanTask{id: b.id, label: tr(b.label), size: tr("limpio"), what: tr(b.what)}
	dirs, n, err := b.caches(home)
	if err != nil {
		t.size, t.warn = "?", cacheErr(err)
	} else if len(dirs) > 0 {
		t.ready, t.items, t.size = true, dirs, size(n)
	}
	return t
}

func (in *installer) cleanBrowser(b browser, home string, shown []string) (string, level) {
	up, err := in.browserOpen(b)
	if err != nil {
		return tr("omitido: ") + err.Error(), lvWarn
	}
	if up {
		return tr("omitido: ") + b.name + tr(" está abierto"), lvWarn
	}
	now, _, err := b.caches(home)
	if err != nil {
		return tr("omitido: ") + cacheErr(err), lvWarn
	}
	dirs := both(shown, now)
	if len(dirs) == 0 {
		return tr("ya no quedaba nada"), lvOK
	}
	var n int64
	var errs []error
	for _, d := range dirs {
		was, _, _ := cacheUsage(d)
		if fi, err := os.Lstat(d); err == nil && !fi.IsDir() { // un episodio suelto
			errs = append(errs, os.Remove(d))
		} else {
			entries, err := os.ReadDir(d)
			errs = append(errs, err)
			for _, e := range entries { // RemoveAll no sigue enlaces
				errs = append(errs, os.RemoveAll(filepath.Join(d, e.Name())))
			}
		}
		left, _, _ := cacheUsage(d)
		n += max(0, was-left)
	}
	err, code := errors.Join(errs...), 0
	msg := strings.Join(dirs, "\n")
	if err != nil {
		code, msg = 1, "Error: "+err.Error()
	}
	in.logf(tr("--- salida de: vaciar la caché de %s (código %d) ---\n%s"), b.name, code, msg)
	if err != nil {
		return tr("no se pudo borrar toda"), lvFail
	}
	return size(n) + tr(" borrados"), lvOK
}
