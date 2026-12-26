package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	leftover = vscodeExts + "/.2e64b895-023a-4c9c-b4b6-723d24198b18/bin/x"
	inUse    = vscodeExts + "/.3e64b895-023a-4c9c-b4b6-723d24198b18/bin/x"
	recent   = vscodeExts + "/.4e64b895-023a-4c9c-b4b6-723d24198b18/bin/x"
)

var devFiles = []string{goCache + "/00/a", vsixCache + "/pub.ext-1.0", leftover, moleCache + "/a.cache", moleCache + "/sub/b.cache"}
var devKeep = []string{inUse, recent, vsixCache + "/pub.nueva-2.0", vscodeExts + "/pub.ext-1.0/package.json", vscodeExts + "/.obsolete",
	".cache/mole/installed_apps_cache", "go/pkg/mod/m", ".cache/codex-runtimes/c", "Library/Application Support/Code/User/settings.json"}

func devBox(t *testing.T) *sandbox {
	s, _, _ := cleanBox(t, "ok")
	ago := time.Now().Add(-2 * devAge)
	for _, f := range slices.Concat(devFiles, devKeep) {
		p := filepath.Join(s.home, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, make([]byte, 2<<20), 0o644)
		if !strings.Contains(f, "nueva") {
			os.Chtimes(p, ago, ago)
		}
	}
	for _, f := range []string{leftover, inUse} {
		os.Chtimes(filepath.Join(s.home, filepath.Dir(filepath.Dir(f))), ago, ago)
	}
	os.WriteFile(filepath.Join(s.home, vscodeExts, "extensions.json"),
		[]byte(`[{"relativeLocation":".3e64b895-023a-4c9c-b4b6-723d24198b18"}]`), 0o644)
	return s
}

func devTask(t *testing.T, s *sandbox) []cleanTask {
	t.Helper()
	tasks := s.in.inspectClean(s.home)
	for i := range tasks {
		tasks[i].on = tasks[i].id == "dev" && tasks[i].ready
	}
	if tasks[7].id != "dev" {
		t.Fatalf("%+v", tasks[7])
	}
	return tasks
}

func TestDevCache(t *testing.T) {
	s := devBox(t)
	os.WriteFile(s.home+"/fuera", []byte("x"), 0o644)
	os.Symlink(s.home+"/fuera", filepath.Join(s.home, moleCache, "enlace"))
	tasks := devTask(t, s)
	if !tasks[7].on || len(tasks[7].items) != 3 || s.left(devFiles) != len(devFiles) {
		t.Fatalf("vista previa: %+v", tasks[7])
	}
	d, calls, _ := s.clean(t, tasks)
	if d.ok != 1 || d.warns+d.fails != 0 || s.left(devFiles) != 0 || s.left(devKeep) != len(devKeep) || !strings.Contains(calls, "go clean -cache\n") {
		t.Errorf("%+v borrables=%d conservados=%d\n%s", d, s.left(devFiles), s.left(devKeep), calls)
	}
	if s.left([]string{"fuera", moleCache}) != 2 {
		t.Error("ha seguido un enlace o borrado la carpeta de Mole")
	}
	if devTask(t, s)[7].ready {
		t.Error("debe quedar limpio")
	}
}

// Solo se borra lo que se enseñó, aunque después haya aparecido más.
func TestDevCacheOnlyShown(t *testing.T) {
	s := devBox(t)
	tasks := devTask(t, s)
	tasks[7].items = tasks[7].items[2:] // solo Mole
	if d, calls, _ := s.clean(t, tasks); d.ok != 1 || s.left(devFiles) != 3 || strings.Contains(calls, "go clean") {
		t.Errorf("%+v quedan %d", d, s.left(devFiles))
	}
}

func TestDevCacheDoubts(t *testing.T) {
	// La caché de Go está en otro sitio, y no hay lista de extensiones
	s := devBox(t)
	t.Setenv("CASE", "gootra")
	os.Remove(filepath.Join(s.home, vscodeExts, "extensions.json"))
	if d, _, _ := s.clean(t, devTask(t, s)); d.ok != 1 || s.left([]string{goCache + "/00/a", leftover}) != 2 {
		t.Errorf("%+v", d)
	}
	// «go clean» falla
	s = devBox(t)
	t.Setenv("CASE", "gofail")
	if d, _, _ := s.clean(t, devTask(t, s)); d.fails != 1 {
		t.Errorf("%+v", d)
	}
	// Un enlace en la ruta
	s = devBox(t)
	mole := filepath.Join(s.home, moleCache)
	os.Rename(mole, s.home+"/otra")
	os.Symlink(s.home+"/otra", mole)
	if task := devTask(t, s)[7]; task.ready || !strings.Contains(task.warn, "no está donde") {
		t.Errorf("%+v", task)
	}
	for _, bad := range []string{"go clean -modcache", "go clean", "go env -w GOCACHE=x", "go run x"} {
		if mutating(strings.Fields(bad)) || readOnly(strings.Fields(bad)) {
			t.Errorf("permite %q", bad)
		}
	}
}
