//go:build windows

package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/martiyanov/diagnorium-go/internal/watch"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed logo-48.png
var watchIconFS embed.FS

var watchIconPNG, _ = watchIconFS.ReadFile("logo-48.png")

var (
	watchInstanceMu windows.Handle
	watchMu         sync.Mutex
)

var errWatchAlreadyRunning = errors.New("Наблюдение уже запущено")

// watchController owns the hidden Walk window, the tray icon and the monitor.
// It uses the same production handlers for menu actions and for the smoke test.
type watchController struct {
	mw   *walk.MainWindow
	ni   *walk.NotifyIcon
	icon *walk.Icon
	m    *watch.Monitor

	ctx    context.Context
	cancel context.CancelFunc

	dir        string
	logPath    string
	smoke      bool
	markWG     sync.WaitGroup
	runDone    chan struct{}
	mu         sync.Mutex
	marking    bool
	lastReport string
	lastError  string
	pre        time.Duration
	post       time.Duration
	markStart  time.Time

	statusAct    *walk.Action
	markAct      *walk.Action
	openAct      *walk.Action
	pauseAct     *walk.Action
	autostartAct *walk.Action
}

func watchSmokeLogPath() string {
	if p := os.Getenv("DIAGNORIUM_WATCH_LOG"); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(watch.DefaultDir()), "watch-smoke.log")
}

func appendWatchLog(path, format string, args ...any) {
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
}

func (c *watchController) logf(format string, args ...any) {
	appendWatchLog(c.logPath, format, args...)
}

func newWatchIcon() (*walk.Icon, error) {
	im, err := png.Decode(bytes.NewReader(watchIconPNG))
	if err != nil {
		return nil, err
	}
	return walk.NewIconFromImage(im)
}

func acquireWatchInstance() error {
	watchMu.Lock()
	defer watchMu.Unlock()
	if watchInstanceMu != 0 {
		return errWatchAlreadyRunning
	}
	name, err := windows.UTF16PtrFromString(`Local\DiagnoriumWatchMvp`)
	if err != nil {
		return err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return errWatchAlreadyRunning
		}
		return err
	}
	watchInstanceMu = h
	return nil
}

func releaseWatchInstance() {
	watchMu.Lock()
	defer watchMu.Unlock()
	if watchInstanceMu != 0 {
		_ = windows.CloseHandle(watchInstanceMu)
		watchInstanceMu = 0
	}
}

const (
	watchRunKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	watchRunValue = "DiagnoriumWatch"
)

func watchAutostartCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`"%s" --watch`, exe), nil
}

func isWatchAutostartEnabled() bool {
	want, err := watchAutostartCommand()
	if err != nil {
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, watchRunKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	got, _, err := k.GetStringValue(watchRunValue)
	if err != nil {
		return false
	}
	return strings.TrimSpace(got) == want
}

func setWatchAutostart(enabled bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, watchRunKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		if err := k.DeleteValue(watchRunValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	cmd, err := watchAutostartCommand()
	if err != nil {
		return err
	}
	return k.SetStringValue(watchRunValue, cmd)
}

func newWatchController(smoke bool) (*watchController, error) {
	if err := acquireWatchInstance(); err != nil {
		return nil, err
	}
	c := &watchController{smoke: smoke, dir: watch.DefaultDir()}
	if smoke {
		c.logPath = watchSmokeLogPath()
	}
	ok := false
	defer func() {
		if !ok {
			releaseWatchInstance()
		}
	}()

	mw, err := walk.NewMainWindow()
	if err != nil {
		return nil, fmt.Errorf("окно: %w", err)
	}
	c.mw = mw
	// A NotifyIcon needs a Form for its hidden message window. mw is never shown.
	ni, err := walk.NewNotifyIcon(mw)
	if err != nil {
		mw.Dispose()
		return nil, fmt.Errorf("иконка трея: %w", err)
	}
	c.ni = ni
	ic, err := newWatchIcon()
	if err != nil {
		_ = ni.Dispose()
		mw.Dispose()
		return nil, fmt.Errorf("иконка: %w", err)
	}
	c.icon = ic
	if err := ni.SetIcon(ic); err != nil {
		c.disposeWindow()
		return nil, fmt.Errorf("SetIcon: %w", err)
	}
	_ = ni.SetToolTip("Diagnorium Наблюдение — наблюдение. Правый клик: меню")

	cfg := watch.Config{Interval: 5 * time.Second, Pre: 60 * time.Second, Post: 60 * time.Second}
	if smoke && os.Getenv("DIAGNORIUM_WATCH_FULL_SMOKE") != "1" {
		cfg = watch.Config{Interval: time.Second, Pre: 3 * time.Second, Post: 3 * time.Second}
	}
	c.m = watch.NewMonitor(watch.NewCollector(), cfg)
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.pre = cfg.Pre
	c.post = cfg.Post

	if c.statusAct, err = addWatchAction(ni, "Наблюдение: накапливаю данные…", nil, true); err != nil {
		c.disposeWindow()
		return nil, err
	}
	if c.markAct, err = addWatchAction(ni, "Сейчас тормозит — записать эпизод", func() { c.mark() }, false); err != nil {
		c.disposeWindow()
		return nil, err
	}
	if c.openAct, err = addWatchAction(ni, "Открыть Diagnorium", func() { openMainWindow() }, false); err != nil {
		c.disposeWindow()
		return nil, err
	}
	if c.pauseAct, err = addWatchAction(ni, "Приостановить наблюдение", func() { c.togglePause() }, false); err != nil {
		c.disposeWindow()
		return nil, err
	}
	settingsMenu, err := walk.NewMenu()
	if err != nil {
		c.disposeWindow()
		return nil, err
	}
	if c.autostartAct, err = addWatchActionTo(settingsMenu, "Запускать с Windows", func() { c.toggleAutostart() }, false); err != nil {
		c.disposeWindow()
		return nil, err
	}
	_ = c.autostartAct.SetCheckable(true)
	_ = c.autostartAct.SetChecked(isWatchAutostartEnabled())
	if _, err = addWatchActionTo(settingsMenu, "Удалить историю наблюдения…", func() { c.deleteHistory() }, false); err != nil {
		c.disposeWindow()
		return nil, err
	}
	settingsAct := walk.NewMenuAction(settingsMenu)
	_ = settingsAct.SetText("Настройки")
	if err := ni.ContextMenu().Actions().Add(settingsAct); err != nil {
		c.disposeWindow()
		return nil, err
	}
	if _, err = addWatchAction(ni, "Выход", func() { c.exit() }, false); err != nil {
		c.disposeWindow()
		return nil, err
	}
	if err := ni.SetVisible(true); err != nil {
		c.disposeWindow()
		return nil, fmt.Errorf("показать иконку: %w", err)
	}
	// Left click on the tray icon opens (or activates) the main window; the
	// context menu stays available on right click. The main window shows the
	// live Watch status, progress and latest metrics.
	ni.MouseUp().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			openMainWindow()
		}
	})
	go c.statusLoop()
	ok = true
	c.logf("TRAY_READY")
	return c, nil
}

func addWatchAction(ni *walk.NotifyIcon, text string, fn func(), disabled bool) (*walk.Action, error) {
	return addWatchActionTo(ni.ContextMenu(), text, fn, disabled)
}

func addWatchActionTo(menu *walk.Menu, text string, fn func(), disabled bool) (*walk.Action, error) {
	a := walk.NewAction()
	if err := a.SetText(text); err != nil {
		return nil, err
	}
	if disabled {
		_ = a.SetEnabled(false)
	}
	if fn != nil {
		a.Triggered().Attach(fn)
	}
	if err := menu.Actions().Add(a); err != nil {
		return nil, err
	}
	return a, nil
}

func (c *watchController) start() {
	c.runDone = make(chan struct{})
	go func() {
		c.m.Run(c.ctx)
		close(c.runDone)
	}()
	c.logf("COLLECTOR_READY")
	c.armReadiness()
}

func (c *watchController) setStatus(text string) {
	if c.statusAct != nil {
		_ = c.statusAct.SetText(text)
	}
	if c.ni != nil {
		_ = c.ni.SetToolTip("Diagnorium Наблюдение — " + text)
	}
}

// armReadiness updates the disabled header once the in-memory buffer covers
// the requested pre-window. It is called on start and after resume.
func (c *watchController) armReadiness() {
	delay := c.pre
	if delay <= 0 {
		delay = 60 * time.Second
	}
	go func() {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-c.ctx.Done():
			return
		case <-t.C:
		}
		if c.ctx.Err() != nil {
			return
		}
		c.mw.Synchronize(func() {
			if c.m.Paused() || c.m.Capturing() {
				return
			}
			c.setStatus("Наблюдение: готово к записи")
		})
	}()
}

func (c *watchController) refreshStatus() {
	if c.m.Paused() {
		c.setStatus("Наблюдение: пауза")
		return
	}
	if c.m.Capturing() {
		c.setStatus("Наблюдение: идёт запись эпизода…")
		return
	}
	if c.m.Status().Ready {
		c.setStatus("Наблюдение: готово к записи")
	} else {
		c.setStatus("Наблюдение: накапливаю данные…")
	}
}

func (c *watchController) mark() {
	c.mu.Lock()
	if c.marking {
		c.mu.Unlock()
		return
	}
	if c.m.Paused() {
		c.mu.Unlock()
		if !c.smoke {
			c.info("Наблюдение на паузе", "Нажмите «Продолжить наблюдение», затем повторите отметку.")
		}
		return
	}
	c.marking = true
	c.markStart = time.Now()
	c.mu.Unlock()
	_ = c.markAct.SetEnabled(false)
	c.setStatus("Наблюдение: идёт запись эпизода…")
	if !c.smoke {
		c.info("Diagnorium Наблюдение", "Записываю эпизод: ещё ~60 с. Дождитесь отчёта — он откроется в браузере.")
	}
	c.markWG.Add(1)
	c.logf("MARK_ACCEPTED")
	go func() {
		defer c.markWG.Done()
		ep, err := c.m.Capture(c.ctx)
		if err != nil {
			c.finishMark(err, "", "", false)
			return
		}
		jsonPath, htmlPath, err := watch.SaveEpisode(c.dir, ep)
		if err != nil {
			c.finishMark(err, "", "", false)
			return
		}
		c.finishMark(nil, jsonPath, htmlPath, ep.Complete)
		if !c.smoke {
			_ = openPath(htmlPath)
		}
	}()
}

func (c *watchController) finishMark(err error, jsonPath, htmlPath string, complete bool) {
	c.mu.Lock()
	c.marking = false
	c.markStart = time.Time{}
	c.lastError = ""
	if err != nil {
		c.lastError = err.Error()
	} else {
		c.lastReport = htmlPath
	}
	c.mu.Unlock()
	if err != nil {
		c.logf("SMOKE_ERROR %v", err)
		if c.ctx.Err() == nil {
			c.mw.Synchronize(func() {
				_ = c.markAct.SetEnabled(true)
				c.refreshStatus()
				_ = c.ni.ShowError("Diagnorium Наблюдение", "Не удалось сохранить эпизод: "+err.Error())
			})
		}
		return
	}
	c.logf("EPISODE_SAVED json=%s html=%s", jsonPath, htmlPath)
	if c.ctx.Err() != nil || c.smoke {
		return
	}
	c.mw.Synchronize(func() {
		_ = c.markAct.SetEnabled(true)
		_ = c.openAct.SetEnabled(true)
		if complete {
			c.setStatus("Наблюдение: готово к записи")
		} else {
			c.setStatus("Наблюдение: эпизод неполный — буфер не покрыл окно")
		}
		_ = c.ni.ShowInfo("Diagnorium Наблюдение", "Эпизод сохранён. Открываю отчёт в браузере.")
	})
}

func (c *watchController) info(title, text string) {
	if c.smoke {
		c.logf("INFO %s: %s", title, text)
		return
	}
	c.mw.Synchronize(func() { _ = c.ni.ShowInfo(title, text) })
}

func (c *watchController) openLast() {
	p := watch.LatestReport(c.dir)
	if p == "" {
		c.info("Diagnorium Наблюдение", "Отчётов пока нет. Нажмите «Сейчас тормозит» во время замедления.")
		return
	}
	if err := openPath(p); err != nil {
		c.info("Diagnorium Наблюдение", "Не удалось открыть отчёт: "+err.Error())
	}
	c.logf("REPORT_OPENED %s", p)
}

func (c *watchController) togglePause() {
	if c.m.Capturing() {
		c.info("Diagnorium Наблюдение", "Идёт запись эпизода — дождитесь окончания.")
		return
	}
	p := !c.m.Paused()
	if err := c.m.SetPaused(p); err != nil {
		c.info("Diagnorium Наблюдение", err.Error())
		return
	}
	if p {
		_ = c.pauseAct.SetText("Продолжить наблюдение")
		c.setStatus("Наблюдение: пауза")
		c.logf("PAUSED")
		c.info("Diagnorium Наблюдение", "Наблюдение приостановлено. Нажмите «Продолжить наблюдение» в меню.")
	} else {
		_ = c.pauseAct.SetText("Приостановить наблюдение")
		c.setStatus("Наблюдение: накапливаю данные…")
		c.logf("RESUMED")
		c.armReadiness()
	}
}

func (c *watchController) toggleAutostart() {
	want := !isWatchAutostartEnabled()
	if err := setWatchAutostart(want); err != nil {
		c.logf("AUTOSTART_ERROR %v", err)
		_ = c.autostartAct.SetChecked(!want)
		c.info("Diagnorium Наблюдение", "Не удалось изменить автозапуск: "+err.Error())
		return
	}
	_ = c.autostartAct.SetChecked(want)
	c.logf("AUTOSTART enabled=%v", want)
	if want {
		c.info("Diagnorium Наблюдение", "Наблюдение будет запускаться при входе в Windows. Если перенесёте EXE, автозапуск сломается — включите его заново в меню.")
	} else {
		c.info("Diagnorium Наблюдение", "Автозапуск наблюдения выключен. Сейчас наблюдение не запустится само при следующем входе в Windows.")
	}
}

func (c *watchController) deleteHistory() {
	c.mu.Lock()
	busy := c.marking || c.m.Capturing()
	c.mu.Unlock()
	if busy {
		c.info("Diagnorium Наблюдение", "Идёт запись эпизода — дождитесь окончания.")
		return
	}
	if !c.smoke {
		if walk.MsgBox(c.mw, "Diagnorium Наблюдение",
			"Удалить все локальные эпизоды наблюдения? История и HTML-отчёты будут удалены с этого компьютера. Настройки и данные Diagnorium это не затронет.",
			walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
	}
	n, err := watch.DeleteEpisodes(c.dir)
	if err != nil {
		c.logf("DELETE_ERROR %v", err)
		c.info("Diagnorium Наблюдение", "Не удалось удалить историю: "+err.Error())
		return
	}
	_ = c.openAct.SetEnabled(false)
	c.logf("HISTORY_DELETED files=%d", n)
	if !c.smoke {
		c.info("Diagnorium Наблюдение", fmt.Sprintf("Удалено файлов: %d.", n))
	}
}

// exit cancels collection and closes the hidden window. It is safe to call
// from a menu handler; it never calls os.Exit. finishMark's goroutine does not
// touch the UI when ctx is cancelled, so waiting here cannot deadlock.
func (c *watchController) exit() {
	c.cancel()
	c.markWG.Wait()
	_ = c.ni.SetVisible(false)
	c.mw.Close()
}

func (c *watchController) shutdown() {
	c.cancel()
	c.markWG.Wait()
	if c.runDone != nil {
		select {
		case <-c.runDone:
			_ = c.m.Close()
		case <-time.After(2 * time.Second):
			c.logf("SHUTDOWN_TIMEOUT collector still running")
		}
	}
	c.disposeWindow()
	releaseWatchInstance()
}

func (c *watchController) disposeWindow() {
	if c.ni != nil {
		_ = c.ni.Dispose()
		c.ni = nil
	}
	if c.icon != nil {
		c.icon.Dispose()
		c.icon = nil
	}
	if c.mw != nil {
		c.mw.Dispose()
		c.mw = nil
	}
}

// runWatchTray starts the production Watch mode: hidden window, tray icon and
// the 5-second collector. The UI is only the tray menu; no WebView2 is loaded.
func runWatchTray() int {
	runtime.LockOSThread()
	c, err := newWatchController(false)
	if err != nil {
		if errors.Is(err, errWatchAlreadyRunning) {
			return 0
		}
		messageBox("Не удалось запустить Diagnorium Наблюдение: "+err.Error(), "Diagnorium Наблюдение")
		return 1
	}
	c.start()
	c.mw.Run()
	c.shutdown()
	return 0
}

// launchWatchProcess starts a separate --watch instance of this same EXE.
// The Watch mutex prevents duplicates; it does not touch the normal scan.
func launchWatchProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--watch")
	return cmd.Start()
}

func startWatchFromGUI() error {
	return launchWatchProcess()
}

// runWatchSmoke exercises the production controller, tray and episode saving
// via the same handlers used by the menu. It is an internal acceptance gate,
// not shown in the UI; logs go to %LOCALAPPDATA%\Diagnorium\Watch\watch-smoke.log
// (or DIAGNORIUM_WATCH_LOG).
func runWatchSmoke() int {
	runtime.LockOSThread()
	logPath := watchSmokeLogPath()
	c, err := newWatchController(true)
	if err != nil {
		appendWatchLog(logPath, "SMOKE_FAIL init: %v", err)
		fmt.Fprintln(os.Stderr, "watch-smoke init:", err)
		return 1
	}
	c.logPath = logPath
	if err := acquireWatchInstance(); errors.Is(err, errWatchAlreadyRunning) {
		c.logf("SINGLE_INSTANCE_OK")
	} else {
		if err == nil {
			releaseWatchInstance()
		}
		c.logf("SINGLE_INSTANCE_FAIL %v", err)
	}
	c.start()
	ok := make(chan bool, 1)
	go func() {
		preWait := 4200 * time.Millisecond
		postDeadline := 15 * time.Second
		if os.Getenv("DIAGNORIUM_WATCH_FULL_SMOKE") == "1" {
			preWait = 65 * time.Second
			postDeadline = 80 * time.Second
			c.logf("FULL_SMOKE preWait=%s postDeadline=%s", preWait, postDeadline)
		}
		time.Sleep(preWait)
		c.mw.Synchronize(func() { c.mark() })
		deadline := time.Now().Add(postDeadline)
		saved := false
		for time.Now().Before(deadline) {
			c.mu.Lock()
			p := c.lastReport
			e := c.lastError
			c.mu.Unlock()
			if p != "" {
				saved = true
				break
			}
			if e != "" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		c.mu.Lock()
		p := c.lastReport
		e := c.lastError
		c.mu.Unlock()
		if !saved || p == "" {
			c.logf("SMOKE_FAIL no report: %s", e)
			ok <- false
		} else {
			c.logf("SMOKE_OK report=%s", p)
			ok <- true
		}
		c.mw.Synchronize(func() { c.exit() })
	}()
	c.mw.Run()
	c.shutdown()
	passed := false
	select {
	case passed = <-ok:
	default:
	}
	c.logf("EXIT_COMPLETE passed=%v", passed)
	// c.exit()/shutdown clear the channel consumer path; the smoke result was
	// logged before exit. Return success if the episode file exists.
	if passed {
		return 0
	}
	c.mu.Lock()
	p := c.lastReport
	c.mu.Unlock()
	if p != "" {
		if _, err := os.Stat(p); err == nil {
			return 0
		}
	}
	return 1
}

// keep unused reference to errors package when building variants where
// acquireWatchInstance's error is only wrapped.
var _ = errors.Is

// openMainWindow activates an existing main Diagnorium window; if none is
// running it starts a fresh GUI instance. This is intentionally the same
// binary (without --watch), so the main window can show live Watch status.
func openMainWindow() {
	title, err := windows.UTF16PtrFromString("Diagnorium — проверка компьютера")
	if err == nil {
		if hwnd := win.FindWindow(nil, title); hwnd != 0 {
			if win.IsIconic(hwnd) {
				win.ShowWindow(hwnd, win.SW_RESTORE)
			} else {
				win.ShowWindow(hwnd, win.SW_SHOW)
			}
			win.SetForegroundWindow(hwnd)
			return
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = exec.Command(exe).Start()
}
