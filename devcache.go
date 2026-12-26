package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	goCache     = "Library/Caches/go-build"
	vsixCache   = "Library/Application Support/Code/CachedExtensionVSIXs"
	vscodeExts  = ".vscode/extensions"
	moleCache   = ".cache/mole/analyzer"
	devMinBytes = 1 << 20 // con menos no merece la pena: Go deja siempre unos KB
)

// devAge: lo más reciente puede ser de una instalación en marcha y no se toca.
const devAge = time.Hour

// VS Code instala en una carpeta con este nombre y luego la renombra; si se
// interrumpe, se queda ahí para siempre.
var tempExt = regexp.MustCompile(`^\.[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// devPart es una de las cachés de desarrollo, con lo que se borraría de ella.
type devPart struct {
	name  string
	paths []string
	size  int64
}

func (p devPart) text() string { return p.name + " · " + size(p.size) }

// realDir devuelve la carpeta, o "" si no existe. Si la ruta pasa por un enlace,
// da un error: no se borra nada fuera de su sitio.
func realDir(home, rel string) (string, error) {
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", err
	}
	d := filepath.Join(home, rel)
	real, err := filepath.EvalSymlinks(d)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err == nil && real != d {
		err = errors.New(tr("una caché no está donde se esperaba"))
	}
	return d, err
}

// devParts mira qué sobra, sin tocar nada.
func (in *installer) devParts(home string) (parts []devPart, err error) {
	for _, see := range []func(string) (devPart, error){in.seeGo, seeVSCode, seeMole} {
		p, err := see(home)
		if err != nil {
			return nil, err
		}
		for _, f := range p.paths {
			n, _, err := cacheUsage(f)
			if err != nil {
				return nil, err
			}
			p.size += n
		}
		if p.size >= devMinBytes {
			parts = append(parts, p)
		}
	}
	return parts, nil
}

func (in *installer) seeGo(home string) (p devPart, err error) {
	p.name = tr("Go: compilaciones")
	d, err := realDir(home, goCache)
	if d == "" || err != nil {
		return p, err
	}
	// Sin Go instalado, o con la caché en otro sitio, no se toca
	if out, code, err := in.r.run("go", "env", "GOCACHE"); err == nil && code == 0 && filepath.Clean(strings.TrimSpace(out)) == filepath.Join(home, goCache) {
		p.paths = []string{d}
	}
	return p, nil
}

func seeVSCode(home string) (p devPart, err error) {
	p.name = tr("VS Code: instaladores y restos de extensiones")
	old := func(e fs.DirEntry) bool {
		fi, err := e.Info()
		return err == nil && time.Since(fi.ModTime()) > devAge
	}
	d, err := realDir(home, vsixCache)
	if err != nil {
		return p, err
	}
	if d != "" {
		es, err := os.ReadDir(d)
		if err != nil {
			return p, err
		}
		for _, e := range es {
			if e.Type().IsRegular() && old(e) {
				p.paths = append(p.paths, filepath.Join(d, e.Name()))
			}
		}
	}
	if d, err = realDir(home, vscodeExts); d == "" || err != nil {
		return p, err
	}
	es, err := os.ReadDir(d)
	if err != nil {
		return p, err
	}
	// Sin la lista de instaladas no se sabe qué carpetas sobran
	used, err := os.ReadFile(filepath.Join(d, "extensions.json"))
	if err != nil {
		return p, nil
	}
	for _, e := range es {
		if e.IsDir() && tempExt.MatchString(e.Name()) && old(e) && !strings.Contains(string(used), e.Name()) {
			p.paths = append(p.paths, filepath.Join(d, e.Name()))
		}
	}
	return p, nil
}

func seeMole(home string) (p devPart, err error) {
	p.name = tr("Mole: análisis guardados")
	d, err := realDir(home, moleCache)
	if d != "" && err == nil {
		p.paths = []string{d}
	}
	return p, err
}

func (in *installer) seeDev(home string) cleanTask {
	t := cleanTask{id: "dev", label: tr("Cachés de desarrollo"), size: tr("limpio"),
		what: tr("Go, VS Code y Mole. Se vuelven a crear solas; no toca código, extensiones ni ajustes.")}
	parts, err := in.devParts(home)
	if err != nil {
		t.size, t.warn = "?", cacheErr(err)
		return t
	}
	var n int64
	for _, p := range parts {
		n += p.size
		t.items = append(t.items, p.text())
	}
	if len(parts) > 0 {
		t.ready, t.size = true, size(n)
	}
	return t
}

// cleanDev vuelve a mirar y borra solo las cachés que se enseñaron.
func (in *installer) cleanDev(ctx context.Context, home string, shown []string) (string, level) {
	parts, err := in.devParts(home)
	if err != nil {
		return tr("omitido: ") + cacheErr(err), lvWarn
	}
	var freed int64
	var bad []string
	did := false
	for _, p := range parts {
		seen := false
		for _, s := range shown {
			seen = seen || strings.HasPrefix(s, p.name+" · ")
		}
		if !seen {
			continue
		}
		did = true
		if strings.HasPrefix(p.name, "Go") {
			if _, code := in.act(ctx, nil, "go", "clean", "-cache"); code != 0 {
				bad = append(bad, "Go")
			}
		} else if in.empty(p) != nil {
			bad = append(bad, strings.SplitN(p.name, ":", 2)[0])
		}
		left := int64(0)
		for _, f := range p.paths {
			n, _, _ := cacheUsage(f)
			left += n
		}
		freed += max(0, p.size-left)
	}
	switch {
	case len(bad) > 0:
		return tr("no se pudo borrar todo: ") + listed(bad), lvFail
	case !did:
		return tr("ya no quedaba nada"), lvOK
	}
	return size(freed) + tr(" borrados"), lvOK
}

// empty borra lo de VS Code entero y vacía la carpeta de Mole. No sigue enlaces.
func (in *installer) empty(p devPart) error {
	var errs []error
	for _, f := range p.paths {
		if !strings.HasSuffix(f, moleCache) {
			errs = append(errs, os.RemoveAll(f))
			continue
		}
		es, err := os.ReadDir(f)
		errs = append(errs, err)
		for _, e := range es {
			errs = append(errs, os.RemoveAll(filepath.Join(f, e.Name())))
		}
	}
	err, code := errors.Join(errs...), 0
	msg := strings.Join(p.paths, "\n")
	if err != nil {
		code, msg = 1, "Error: "+err.Error()
	}
	in.logf(tr("--- salida de: borrar %s (código %d) ---\n%s"), p.name, code, msg)
	return err
}
