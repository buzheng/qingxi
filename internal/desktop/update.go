package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type updatePhase int

const (
	updateIdle updatePhase = iota
	updateChecking
	updateCurrent
	updateAvailable
	updateInstalling
	updateReady
	updateCheckFailed
	updateInstallFailed
)

type updateOffer struct {
	version, notes string
	install        func(context.Context) error
}

// Update state is owned by the main thread. Workers return results through dispatch.
type updateState struct {
	phase        updatePhase
	offer        *updateOffer
	err          error
	nextCheck    time.Time
	cancel       context.CancelFunc
	manual       bool
	showWhenSafe bool

	enabled  bool
	check    func(context.Context) (*updateOffer, error)
	dispatch func(func())
	relaunch func()
}

func newUpdateState(now time.Time) updateState {
	enabled := true
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		enabled = err == nil && hasWindowsUpdateFiles(exe)
	}
	return updateState{
		enabled: enabled && mygo.Updater.Enabled(), nextCheck: now.Add(10 * time.Second),
		dispatch: mygo.RunOnMain, relaunch: func() { mygo.App.Relaunch() },
		check: func(ctx context.Context) (*updateOffer, error) {
			update, err := mygo.Updater.Check(ctx)
			if err != nil || update == nil {
				return nil, err
			}
			return &updateOffer{
				version: update.Version, notes: update.Notes,
				install: func(ctx context.Context) error { return update.Install(ctx, nil) },
			}, nil
		},
	}
}

// MyGo applies updates to the executable's whole directory on Windows.
func hasWindowsUpdateFiles(exe string) bool {
	if !strings.EqualFold(filepath.Base(exe), "QingXi.exe") {
		return false
	}
	list, err := os.ReadFile(filepath.Join(filepath.Dir(exe), ".mygo-files"))
	if err != nil {
		return false
	}
	for _, name := range strings.Split(string(list), "\n") {
		if strings.EqualFold(strings.TrimSpace(name), "QingXi.exe") {
			return true
		}
	}
	return false
}

func (a *App) tickUpdate(now time.Time) {
	u := &a.updates
	if u.enabled && a.settingsDraft.AutoCheckUpdates && !now.Before(u.nextCheck) {
		a.checkForUpdates(false)
	}
}

func (a *App) checkForUpdates(manual bool) {
	u := &a.updates
	if manual {
		u.showWhenSafe = true
		a.syncUpdate()
	}
	if !u.enabled || u.phase == updateInstalling || u.phase == updateReady {
		return
	}
	if u.phase == updateChecking {
		u.manual = u.manual || manual
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	u.phase, u.err, u.manual, u.cancel = updateChecking, nil, manual, cancel
	u.nextCheck = a.Engine.Now().Add(24 * time.Hour)
	a.requestSync()
	go func() {
		defer cancel()
		offer, err := u.check(ctx)
		u.dispatch(func() {
			if a.quitting {
				return
			}
			u.cancel = nil
			switch {
			case err != nil && u.manual:
				u.phase, u.err = updateCheckFailed, err
			case err != nil:
				if u.offer != nil {
					u.phase = updateAvailable
				} else {
					u.phase = updateIdle
				}
			case offer == nil:
				u.phase, u.offer = updateCurrent, nil
			default:
				u.phase, u.offer = updateAvailable, offer
				u.showWhenSafe = true
			}
			a.syncUpdate()
			a.requestSync()
		})
	}()
}

func (a *App) syncUpdate() {
	u := &a.updates
	if a.Engine.HasRest() {
		if u.phase == updateInstalling && u.cancel != nil {
			u.cancel()
			u.cancel = nil
		}
		return
	}
	if u.showWhenSafe {
		u.showWhenSafe = false
		a.show("updates")
	}
}

func (a *App) installUpdate() {
	u := &a.updates
	if (u.phase != updateAvailable && u.phase != updateInstallFailed) || a.Engine.HasRest() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	offer := u.offer
	u.phase, u.err, u.cancel = updateInstalling, nil, cancel
	a.requestSync()
	go func() {
		defer cancel()
		err := offer.install(ctx)
		u.dispatch(func() {
			if a.quitting {
				return
			}
			u.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				u.phase = updateAvailable
			case err != nil:
				u.phase, u.err = updateInstallFailed, err
			default:
				u.phase = updateReady
			}
			a.requestSync()
		})
	}()
}

func (a *App) postponeUpdate() {
	u := &a.updates
	if u.phase == updateAvailable || u.phase == updateInstallFailed {
		u.phase, u.offer, u.err = updateIdle, nil, nil
	}
	a.show("settings")
}

func (a *App) restartUpdate() {
	if a.updates.phase == updateReady && !a.Engine.HasRest() {
		a.updates.relaunch()
	}
}

func (a *App) updatesView(c *ui.Context) {
	m, u, t := a.messages(), &a.updates, c.Theme()
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		iconButton(c, "back-settings", "back", m.Settings(), false).Size(32, 32).OnClick(func() { a.page = "settings" })
		a.heading(c, m.SoftwareUpdate())
	})
	a.surfaceCard(c, "update-card", func() {
		ui.Form(c, func() {
			a.field(c, m.CurrentVersion(), func() {
				ui.Text(c, mygo.App.Version()).FontFeatures("tnum").FontWeight(500)
			})
		}).FillWidth()
		ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(.65))
		if !u.enabled {
			ui.Text(c, m.UpdatesUnavailable()).TextColor(t.TextMuted).LineHeight(1.4)
			ui.Row(c).Children(func() {
				ui.Button(c, m.OpenReleases()).Radius(999).OnClick(func() { c.OpenURL("https://github.com/buzheng/qingxi/releases") })
			})
			return
		}
		switch u.phase {
		case updateChecking:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, m.CheckingForUpdates()).TextColor(t.TextMuted)
			})
		case updateCurrent:
			ui.Text(c, m.NoUpdateAvailable()).TextColor(t.Accent).FontWeight(500)
		case updateInstallFailed, updateAvailable:
			a.subheading(c, m.UpdateAvailable(u.offer.version))
			if notes := strings.TrimSpace(u.offer.notes); notes != "" {
				ui.Column(c).FillWidth().Padding(12).Radius(8).Background(t.Surface).Border(1, t.Border.Alpha(.7)).Children(func() {
					markdown.View(c.Key("release-notes"), notes, nil).FillWidth()
				})
			}
			if u.err != nil {
				ui.Text(c, m.UpdateInstallFailed(u.err.Error())).TextColor(t.Danger)
			}
			resting := a.Engine.HasRest()
			if resting {
				ui.Text(c, m.UpdateAfterRest()).TextColor(t.TextMuted)
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				ui.PrimaryButton(c, m.InstallUpdate()).Radius(999).Disabled(resting).OnClick(a.installUpdate)
				ui.Button(c, m.UpdateLater()).Radius(999).OnClick(a.postponeUpdate)
			})
			return
		case updateInstalling:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, m.InstallingUpdate()).TextColor(t.TextMuted)
			})
			return
		case updateReady:
			ui.Text(c, m.UpdateReady(u.offer.version)).FontWeight(500)
			resting := a.Engine.HasRest()
			if resting {
				ui.Text(c, m.UpdateAfterRest()).TextColor(t.TextMuted)
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				ui.PrimaryButton(c, m.RestartQingXi()).Radius(999).Disabled(resting).OnClick(a.restartUpdate)
				ui.Button(c, m.UpdateOnNextLaunch()).Radius(999).OnClick(func() { a.show("settings") })
			})
			return
		case updateCheckFailed:
			ui.Text(c, m.UpdateCheckFailed(u.err.Error())).TextColor(t.Danger)
		}
		ui.Row(c).Children(func() {
			ui.Button(c, m.CheckForUpdates()).Radius(999).Disabled(u.phase == updateChecking).OnClick(func() { a.checkForUpdates(true) })
		})
	})
}
