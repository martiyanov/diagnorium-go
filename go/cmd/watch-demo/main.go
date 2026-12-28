// Command watch-demo generates the deterministic, clearly fictional Watch
// example report used by the site (/watch/example/ and /en/watch/example/)
// and linked from the app as "Пример отчёта". It does not touch the real
// episode history: the demo is rendered from watch.DemoEpisode and saved as
// standalone HTML with an explicit DEMO banner.
//
// Run from the go/ directory:
//
//	go run ./cmd/watch-demo
//	go run ./cmd/watch-demo -root ../landing/diagnorium
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/martiyanov/diagnorium-go/internal/watch"
)

func main() {
	root := flag.String("root", filepath.Join("..", "landing", "diagnorium"), "path to landing/diagnorium")
	flag.Parse()

	ep := watch.DemoEpisode()
	outputs := []struct {
		lang string
		rel  string
	}{
		{"ru", filepath.Join("watch", "example", "index.html")},
		{"en", filepath.Join("en", "watch", "example", "index.html")},
	}
	for _, out := range outputs {
		if err := os.Setenv("DIAGNORIUM_LANG", out.lang); err != nil {
			fmt.Fprintln(os.Stderr, "watch-demo:", err)
			os.Exit(1)
		}
		html, err := watch.RenderDemoHTML(ep)
		if err != nil {
			fmt.Fprintln(os.Stderr, "watch-demo: render:", err)
			os.Exit(1)
		}
		path := filepath.Join(*root, out.rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "watch-demo:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(path, html, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "watch-demo:", err)
			os.Exit(1)
		}
		fmt.Println("wrote", path)
	}
	cssPath := filepath.Join(*root, "assets", "watch-demo.css")
	if err := os.WriteFile(cssPath, []byte(watch.DemoReportCSS()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "watch-demo:", err)
		os.Exit(1)
	}
	fmt.Println("wrote", cssPath)
}
