// macupdate-tui: panel de macupdate. Consulta y actualiza Homebrew, App Store, Claude y Codex, y limpia.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
)

func main() {
	home, _ := os.UserHomeDir()
	path := configPath(home)
	src, _ := readConfig(path)
	inEnglish = wantsEnglish(src)

	demo := flag.Bool("demo", false, tr("simulación con datos inventados: enseña las barras de progreso"))
	plain := flag.Bool("plain", false, tr("texto sencillo, sin panel"))
	version := flag.Bool("version", false, tr("muestra la versión"))
	config := flag.String("config", path, tr("archivo de configuración"))
	flag.Parse()
	if *version {
		fmt.Println("macupdate-tui", strings.TrimPrefix(tuiVersion, "panel "))
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if *plain {
		os.Exit(printPlain(ctx, *config))
	}
	if err := runPanel(ctx, *config, *demo); err != nil {
		fmt.Fprintln(os.Stderr, "macupdate-tui:", err)
		os.Exit(1)
	}
}

func printPlain(ctx context.Context, config string) int {
	out := make([]result, len(components))
	var wg sync.WaitGroup
	for i, c := range components {
		wg.Go(func() { out[i] = query(ctx, c, config) })
	}
	wg.Wait()
	code := 0
	for i, r := range out {
		fmt.Printf("%s %-13s %s  (%.1f s)\n", icons[r.st], components[i].label, r.text, r.dur.Seconds())
		for _, it := range r.items {
			fmt.Printf("    %s  %s → %s\n", it.name, it.old, it.new)
		}
		if r.st == stFail {
			code = 1
		}
	}
	return code
}
