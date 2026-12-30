//go:build windows

package main

import (
	"errors"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

// copyText puts the prepared AI summary on the Windows clipboard. The WebView2
// bridge calls it from the WebView event thread, so it uses the thread-agnostic
// OpenClipboard(0) form instead of walk.Clipboard() (whose message-only window
// belongs to the main UI thread). The summary text is never logged.
func (g *gui) copyText(text string) error {
	if err := clipboardSetText(text); err != nil {
		return errors.New(applang.T("Не удалось скопировать текст в буфер обмена: ", "Could not copy the text to the clipboard: ") + err.Error())
	}
	return nil
}

const clipboardOpenAttempts = 10

// clipboardSetText copies UTF-16 text with the standard Win32 clipboard API.
// Another program may hold the clipboard open for a few milliseconds, so the
// open is retried briefly; the memory is freed only if ownership was not
// transferred to Windows.
func clipboardSetText(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New(applang.T("пустой текст", "empty text"))
	}
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	opened := false
	for i := 0; i < clipboardOpenAttempts; i++ {
		if win.OpenClipboard(0) {
			opened = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !opened {
		return errors.New(applang.T("буфер обмена занят другой программой", "the clipboard is busy in another program"))
	}
	defer win.CloseClipboard()
	if !win.EmptyClipboard() {
		return errors.New(applang.T("не удалось очистить буфер обмена", "could not clear the clipboard"))
	}
	size := len(utf16) * 2
	hMem := win.GlobalAlloc(win.GMEM_MOVEABLE, uintptr(size))
	if hMem == 0 {
		return errors.New(applang.T("не удалось выделить память для буфера обмена", "could not allocate clipboard memory"))
	}
	p := win.GlobalLock(hMem)
	if p == nil {
		win.GlobalFree(hMem)
		return errors.New(applang.T("не удалось получить доступ к буферу обмена", "could not access the clipboard memory"))
	}
	copy(unsafe.Slice((*byte)(p), size), unsafe.Slice((*byte)(unsafe.Pointer(&utf16[0])), size))
	win.GlobalUnlock(hMem)
	if win.SetClipboardData(win.CF_UNICODETEXT, win.HANDLE(hMem)) == 0 {
		// Windows did not take ownership; release our global memory.
		win.GlobalFree(hMem)
		return errors.New(applang.T("Windows не приняла данные в буфер обмена", "Windows did not accept the clipboard data"))
	}
	return nil
}
