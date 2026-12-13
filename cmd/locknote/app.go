//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"context"
	"locknote/internal/apperror"
	"locknote/internal/core"
	"locknote/internal/version"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App 是桌面端应用壳，持有 core 并处理桌面专属逻辑（窗口事件等）
type App struct {
	diagnostics       diagnosticLog
	ctx               context.Context
	core              *core.Core
	coreReady         chan struct{}
	coreInitErr       error
	coreMu            sync.RWMutex
	dataDir           string
	startupTimer      *time.Timer
	offReady          func()
	shutdownOnce      sync.Once
	stopping          atomic.Bool
	background        sync.WaitGroup
	windowWatcherOnce sync.Once
	windowShowOnce    sync.Once
	watcherStop       chan struct{}
	lastMinimized     bool
	allowClose        atomic.Bool
	autoLockMu        sync.Mutex
	autoLockTimer     *time.Timer
	autoLockRequestID int
}

func NewApp() *App {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = "."
	}
	dataDir := filepath.Join(homeDir, ".locknote")
	legacyDir := filepath.Join(homeDir, ".notebase")
	if _, err := os.Stat(legacyDir); err == nil {
		if _, err := os.Stat(dataDir); os.IsNotExist(err) {
			if err := os.Rename(legacyDir, dataDir); err != nil {
				dataDir = legacyDir
			}
		}
	}
	return &App{
		dataDir:   dataDir,
		coreReady: make(chan struct{}),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.watcherStop = make(chan struct{})
	a.startCoreInitialization(ctx)

	a.offReady = runtime.EventsOn(a.ctx, "frontend:ready", func(optionalData ...interface{}) {
		// 前端首屏已经完成首次渲染，这时再显示窗口，用户看到的第一帧就是启动页。
		a.showWindowOnce()
		a.startWindowWatcherOnce()
	})

	// 兜底：前端脚本加载失败（或 WebView 极慢）时也要把窗口显示出来，
	// 不能让用户对着一个"没有窗口"的应用干等。
	// 此时 index.html 里的静态启动页已经能画出来了，不会是白屏。
	a.startupTimer = time.AfterFunc(3*time.Second, func() {
		a.showWindowOnce()
		a.startWindowWatcherOnce()
	})
}

func (a *App) showWindowOnce() {
	a.windowShowOnce.Do(func() {
		if a.ctx == nil || a.stopping.Load() {
			return
		}
		runtime.WindowShow(a.ctx)
	})
}

func (a *App) startCoreInitialization(ctx context.Context) {
	a.background.Add(1)
	go func() {
		c, err := core.New(a.dataDir)
		if err != nil {
			log.Printf("Failed to initialize core: %s", apperror.PublicMessage(err))
			a.coreMu.Lock()
			a.coreInitErr = err
			a.coreMu.Unlock()
			close(a.coreReady)
			a.background.Done()
			if ctx != nil && !a.stopping.Load() {
				runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
					Type:    runtime.ErrorDialog,
					Title:   "LockNote",
					Message: "Failed to initialize: " + apperror.PublicMessage(err),
				})
			}
			return
		}

		a.coreMu.Lock()
		a.core = c

		// 设置锁定回调，用于发送桌面端事件
		a.core.SetAutoLockRequest(a.requestAutoLock)
		a.coreMu.Unlock()
		close(a.coreReady)
		a.background.Done()
	}()
}

func (a *App) IsCoreReady() bool {
	if a.stopping.Load() {
		return false
	}
	select {
	case <-a.coreReady:
		a.coreMu.RLock()
		defer a.coreMu.RUnlock()
		return a.core != nil && a.coreInitErr == nil
	default:
		return false
	}
}

func (a *App) GetStartupError() string {
	select {
	case <-a.coreReady:
		a.coreMu.RLock()
		defer a.coreMu.RUnlock()
		if a.coreInitErr != nil {
			return apperror.PublicMessage(a.coreInitErr)
		}
		return ""
	default:
		return ""
	}
}

func (a *App) getCoreIfReady() *core.Core {
	if a.stopping.Load() {
		return nil
	}
	select {
	case <-a.coreReady:
		a.coreMu.RLock()
		defer a.coreMu.RUnlock()
		if a.coreInitErr != nil {
			return nil
		}
		return a.core
	default:
		return nil
	}
}

func (a *App) coreOrErr() (*core.Core, error) {
	c := a.getCoreIfReady()
	if c == nil {
		return nil, apperror.ErrAppNotReady
	}
	return c, nil
}

func (a *App) startWindowWatcherOnce() {
	a.windowWatcherOnce.Do(func() {
		if !a.stopping.Load() {
			a.startWindowWatcher()
		}
	})
}

func (a *App) shutdown(ctx context.Context) {
	a.shutdownOnce.Do(func() {
		a.stopping.Store(true)
		if a.startupTimer != nil {
			a.startupTimer.Stop()
		}
		if a.offReady != nil {
			a.offReady()
			a.offReady = nil
		}
		a.windowShowOnce.Do(func() {})
		a.windowWatcherOnce.Do(func() {})
		if a.watcherStop != nil {
			close(a.watcherStop)
		}
		a.autoLockMu.Lock()
		if a.autoLockTimer != nil {
			a.autoLockTimer.Stop()
			a.autoLockTimer = nil
		}
		a.autoLockMu.Unlock()
		a.background.Wait()
		a.coreMu.Lock()
		vault := a.core
		a.core = nil
		a.coreMu.Unlock()
		if vault != nil {
			vault.Lock()
			vault.Close()
		}
	})
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.allowClose.Load() {
		return false
	}
	runtime.EventsEmit(ctx, "app:before-close")
	return true
}

func (a *App) ConfirmClose() {
	a.allowClose.Store(true)
	runtime.Quit(a.ctx)
}

func (a *App) startWindowWatcher() {
	ticker := time.NewTicker(500 * time.Millisecond)
	stop := a.watcherStop
	var watcher sleepWatcher
	watcher.resumed(suspendedTime())
	a.background.Add(1)
	go func() {
		defer a.background.Done()
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if a.stopping.Load() {
					return
				}
				a.checkWindowState(watcher.resumed(suspendedTime()))
			}
		}
	}()
}

type sleepWatcher struct {
	previous    time.Duration
	initialized bool
}

func (watcher *sleepWatcher) resumed(total time.Duration, valid bool) bool {
	if !valid {
		return false
	}
	woke := watcher.initialized && total-watcher.previous > 100*time.Millisecond
	watcher.previous, watcher.initialized = total, true
	return woke
}

func shouldLockWindow(minimized, resumed, lockOnMinimize, lockOnSleep bool) bool {
	return minimized && lockOnMinimize || resumed && lockOnSleep
}

func (a *App) checkWindowState(resumed bool) {
	if a.ctx == nil {
		return
	}

	isMinimized := runtime.WindowIsMinimised(a.ctx)

	minimized := isMinimized && !a.lastMinimized
	if minimized || resumed {
		if c := a.getCoreIfReady(); c != nil && c.IsUnlocked() {
			settings, err := c.GetSettings()
			if err != nil || settings == nil || shouldLockWindow(minimized, resumed, settings.LockOnMinimize, settings.LockOnSleep) {
				a.requestAutoLock()
			}
		}
	}

	a.lastMinimized = isMinimized
}

// ============ 委托给 core 的安全相关方法 ============

func (a *App) IsFirstRun() (bool, error) {
	c, err := a.coreOrErr()
	if err != nil {
		return false, err
	}
	return c.IsFirstRun()
}

func (a *App) SetupPassword(password, hint, displayKey string) (*core.SetupResult, error) {
	c, err := a.coreOrErr()
	if err != nil {
		return nil, err
	}
	return c.SetupPassword(password, hint, displayKey)
}

func (a *App) VerifyDataKey(displayKey string) (bool, error) {
	c, err := a.coreOrErr()
	if err != nil {
		return false, err
	}
	return c.VerifyDataKey(displayKey)
}

func (a *App) Unlock(password string) (bool, error) {
	c, err := a.coreOrErr()
	if err != nil {
		return false, err
	}
	return c.Unlock(password)
}

func (a *App) Lock() {
	a.autoLockMu.Lock()
	defer a.autoLockMu.Unlock()
	a.lockNow()
}

func (a *App) lockNow() {
	if a.autoLockTimer != nil {
		a.autoLockTimer.Stop()
		a.autoLockTimer = nil
	}
	if c := a.getCoreIfReady(); c != nil {
		c.Lock()
	}
}

func (a *App) requestAutoLock() {
	a.autoLockMu.Lock()
	defer a.autoLockMu.Unlock()
	if a.ctx == nil || a.autoLockTimer != nil || !a.IsUnlocked() {
		return
	}
	a.autoLockRequestID++
	requestID := a.autoLockRequestID
	a.autoLockTimer = time.AfterFunc(5*time.Second, func() {
		a.ConfirmAutoLock(requestID)
	})
	runtime.EventsEmit(a.ctx, "app:before-lock", requestID)
}

func (a *App) ConfirmAutoLock(requestID int) {
	a.autoLockMu.Lock()
	defer a.autoLockMu.Unlock()
	if a.stopping.Load() || a.autoLockTimer == nil || requestID != a.autoLockRequestID {
		return
	}
	a.lockNow()
	runtime.EventsEmit(a.ctx, "app:locked")
}

func (a *App) IsUnlocked() bool {
	if c := a.getCoreIfReady(); c != nil {
		return c.IsUnlocked()
	}
	return false
}

func (a *App) GetPasswordHint() (string, error) {
	c, err := a.coreOrErr()
	if err != nil {
		return "", err
	}
	return c.GetPasswordHint()
}

func (a *App) ChangePassword(oldPassword, newPassword, newHint string) error {
	c, err := a.coreOrErr()
	if err != nil {
		return err
	}
	return c.ChangePassword(oldPassword, newPassword, newHint)
}

func (a *App) ResetPasswordWithDataKey(displayKey, newPassword, newHint string) error {
	c, err := a.coreOrErr()
	if err != nil {
		return err
	}
	return c.ResetPasswordWithDataKey(displayKey, newPassword, newHint)
}

func (a *App) UpdateActivity() {
	if c := a.getCoreIfReady(); c != nil {
		c.UpdateActivity()
	}
}

func (a *App) GenerateDataKey() (string, error) {
	c, err := a.coreOrErr()
	if err != nil {
		return "", err
	}
	return c.GenerateDataKey()
}

func (a *App) GetDataDir() string {
	if c := a.getCoreIfReady(); c != nil {
		return c.GetDataDir()
	}
	return ""
}

func (a *App) GetVersion() string {
	return version.Display()
}
