package main

import "github.com/martiyanov/diagnorium-go/internal/applang"

// mainWindowTitle is the one title for the main Diagnorium window: the
// WebView2 window, the native fallback and Watch's "Open Diagnorium" lookup
// (win.FindWindow matches the exact title) all use it so RU/EN stay in sync.
func mainWindowTitle() string {
	return applang.T("Diagnorium — проверка компьютера", "Diagnorium — PC check")
}
