package main

import (
	"context"
	"os"
	"os/exec"

	"cherry-app/internal/config"
	"cherry-app/internal/core"
	"cherry-app/internal/logx"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is bound to the frontend: a thin layer over internal/core. Methods return an error sentence for the
// window to show, or "".
type App struct {
	ctx       context.Context
	core      *core.Core
	log       *logx.Logger
	dataDir   string
	minimized bool
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if w := a.core.Window(); w != nil && !a.minimized {
		a.place(*w)
	}
	a.core.Start()
}

// place puts the window where it was, kept on screen in case the monitors changed.
func (a *App) place(w config.Window) {
	screens, err := runtime.ScreenGetAll(a.ctx)
	if err != nil {
		return
	}
	for _, s := range screens {
		if s.IsCurrent {
			clamp := func(v, high int) int { return max(0, min(v, high)) }
			runtime.WindowSetPosition(a.ctx, clamp(w.X, s.Size.Width-w.W), clamp(w.Y, s.Size.Height-w.H))
			return
		}
	}
}

func (a *App) beforeClose(ctx context.Context) bool {
	if !runtime.WindowIsMinimised(ctx) && !runtime.WindowIsMaximised(ctx) {
		x, y := runtime.WindowGetPosition(ctx)
		w, h := runtime.WindowGetSize(ctx)
		a.core.SaveWindow(config.Window{X: x, Y: y, W: w, H: h})
	}
	warning := a.core.CloseWarning()
	if warning == "" {
		return false
	}
	runtime.WindowUnminimise(ctx)
	answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "Cherry", Message: warning, DefaultButton: "No",
	})
	return err == nil && answer != "Yes" // true keeps the app open
}

func (a *App) shutdown(context.Context) {
	a.core.Stop()
	a.log.Close()
}

func (a *App) secondInstance(options.SecondInstanceData) {
	if a.ctx != nil {
		runtime.WindowUnminimise(a.ctx)
		runtime.WindowShow(a.ctx)
	}
}

func (a *App) emit(ui core.UI) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "ui", ui)
	}
}

// GetUI returns the current snapshot.
func (a *App) GetUI() core.UI { return a.core.Snapshot() }

// SaveKey checks and stores a pasted app key.
func (a *App) SaveKey(key string) string { return a.core.SaveKey(key) }

// RemoveKey disconnects the app.
func (a *App) RemoveKey() string { return a.core.RemoveKey() }

// FinishSetup accepts the stats folder on first run.
func (a *App) FinishSetup() string { return a.core.FinishSetup() }

// BrowseFolder asks for the stats folder.
func (a *App) BrowseFolder() string {
	o := runtime.OpenDialogOptions{Title: "Choose KovaaK's stats folder"}
	if st, err := os.Stat(a.core.Snapshot().Folder.Path); err == nil && st.IsDir() {
		o.DefaultDirectory = a.core.Snapshot().Folder.Path
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, o)
	if err != nil {
		a.log.Error("folder dialog: %v", err)
		return "The folder picker didn't open."
	}
	if dir == "" {
		return ""
	}
	return a.core.ChooseFolder(dir)
}

// FindFolder goes back to automatic detection.
func (a *App) FindFolder() string { return a.core.FindFolder() }

// SetMode picks "auto" or "hotkey".
func (a *App) SetMode(mode string) string { return a.core.SetMode(mode) }

// SetHotkey records a new shortcut.
func (a *App) SetHotkey(combo string) string { return a.core.SetHotkey(combo) }

// SetSound turns sounds on or off.
func (a *App) SetSound(on bool) string { return a.core.SetSound(on) }

// SetToasts turns notifications on or off.
func (a *App) SetToasts(on bool) string { return a.core.SetToasts(on) }

// SetAutostart turns "Start with Windows" on or off.
func (a *App) SetAutostart(on bool) string { return a.core.SetAutostart(on) }

// SetServer changes the server address.
func (a *App) SetServer(url string) string { return a.core.SetServer(url) }

// SetDay picks "auto", "today" or "yesterday".
func (a *App) SetDay(choice string) string { return a.core.SetDay(choice) }

// ArmTask sends the next run of a task's scenario to it.
func (a *App) ArmTask(key string) string { return a.core.ArmTask(key) }

// DisarmTask clears that.
func (a *App) DisarmTask() string { return a.core.DisarmTask() }

// Pause stops watching.
func (a *App) Pause() string { return a.core.Pause() }

// Resume starts watching again.
func (a *App) Resume() string { return a.core.Resume() }

// SendNow sends a waiting run.
func (a *App) SendNow(id string) string { return a.core.SendNow(id) }

// SendAll sends every held run.
func (a *App) SendAll() string { return a.core.SendAll() }

// Retry reads, resends or sends again.
func (a *App) Retry(id string) string { return a.core.Retry(id) }

// Dismiss removes a line, or discards a held run.
func (a *App) Dismiss(id string) string { return a.core.Dismiss(id) }

// Undo takes a sent run back.
func (a *App) Undo(id string) string { return a.core.Undo(id) }

// StartNewDay moves Auto on to today.
func (a *App) StartNewDay() string { return a.core.StartNewDay() }

// Focused is called when the window comes to the front.
func (a *App) Focused() { a.core.Focused() }

// OpenSite opens a page of the configured server in the user's browser, and nowhere else.
func (a *App) OpenSite(path string) string {
	if path != "/settings" && path != "/tracker" {
		return "That page can't be opened."
	}
	runtime.BrowserOpenURL(a.ctx, a.core.Server()+path)
	return ""
}

// Download opens the page with the newer version.
func (a *App) Download() string { return a.OpenSite("/settings") }

// OpenLogFolder shows the folder with cherry.log.
func (a *App) OpenLogFolder() string {
	// explorer exits with status 1 even when it works, so only the start is checked
	if err := exec.Command("explorer.exe", a.dataDir).Start(); err != nil {
		a.log.Error("open log folder: %v", err)
		return "The folder didn't open."
	}
	return ""
}
