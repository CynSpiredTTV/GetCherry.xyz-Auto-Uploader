package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"slices"

	"cherry-app/internal/autostart"
	"cherry-app/internal/config"
	"cherry-app/internal/core"
	"cherry-app/internal/logx"
	"cherry-app/internal/secret"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// version must stay a var: the release build sets it with -ldflags "-X main.version=0.1.0".
var version = "0.1.0"

func main() {
	flag := func(name string) bool {
		return slices.Contains(os.Args[1:], "--"+name) || slices.Contains(os.Args[1:], "-"+name)
	}

	dataDir, err := config.Dir()
	if err != nil {
		log.Fatal(err)
	}
	logger, err := logx.Open(dataDir)
	if err != nil {
		log.Print("no log file: ", err)
		logger = nil
	}

	// A test copy (CHERRY_DATA_DIR) has its own credentials and may run beside the real app.
	suffix := ""
	if os.Getenv("CHERRY_DATA_DIR") != "" {
		suffix = " [test]"
	}

	app := &App{log: logger, dataDir: dataDir, minimized: flag("minimized")}
	app.core = core.New(core.Options{
		DataDir: dataDir,
		Version: version,
		Dev:     flag("dev"),
		Log:     logger,
		OnUI:    app.emit,
		Secret: func(server string) secret.Store {
			target := "Cherry/app-key"
			if server != config.DefaultServer {
				target += " (" + server + ")"
			}
			return secret.New(target + suffix)
		},
		Autostart: func(on bool) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			return autostart.Set(on, exe)
		},
	})

	width, height := 440, 680
	if w := app.core.Window(); w != nil && w.W >= 380 && w.H >= 520 {
		width, height = w.W, w.H
	}
	state := options.Normal
	if app.minimized {
		state = options.Minimised
	}

	err = wails.Run(&options.App{
		Title:            "Cherry",
		Width:            width,
		Height:           height,
		MinWidth:         380,
		MinHeight:        520,
		WindowStartState: state,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 0x15, G: 0x11, B: 0x15, A: 255},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "xyz.getcherry.app" + suffix,
			OnSecondInstanceLaunch: app.secondInstance,
		},
		Windows: &windows.Options{
			Theme:               windows.Dark,
			WebviewUserDataPath: filepath.Join(dataDir, "webview"),
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		logger.Error("window: %v", err)
		log.Fatal(err)
	}
}
