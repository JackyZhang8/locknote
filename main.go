// https://github.com/JackyZhang8/locknote
// 一个简单、可靠、离线优先的桌面加密笔记软件。
// A simple, reliable, offline-first encrypted note-taking desktop app.
package main

import (
	"context"
	"embed"
	"locknote/internal/apperror"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func formatAppError(err error) any {
	return apperror.PublicMessage(err)
}

func main() {
	app := NewApp()
	started := make(chan struct{})

	err := wails.Run(&options.App{
		Title:          "LockNote.app",
		ErrorFormatter: formatAppError,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "8f0226c6-6044-4fa3-9864-02df37423549",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				select {
				case <-started:
					runtime.WindowUnminimise(app.ctx)
					runtime.WindowShow(app.ctx)
				default:
				}
			},
		},
		Width:  1200,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 244, G: 251, B: 246, A: 1},
		// 启动时先隐藏窗口，等前端把首屏（启动进度页）绘制完成后再显示，
		// 避免 WebView 尚未渲染时先露出一块白屏。
		StartHidden: true,
		OnStartup: func(ctx context.Context) {
			app.startup(ctx)
			close(started)
		},
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.beforeClose,
		Bind: []interface{}{
			app,
		},
		Mac: &mac.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
		Linux: &linux.Options{
			WindowIsTranslucent: false,
		},
		EnableDefaultContextMenu: false,
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
