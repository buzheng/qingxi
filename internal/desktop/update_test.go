package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"qingxi-mygo/internal/core"
)

func updateTestApp(t *testing.T) (*App, *time.Time, chan func()) {
	t.Helper()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	engine, err := core.Open(t.TempDir(), func() time.Time { return now }, "en")
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan func(), 4)
	app := &App{Engine: engine, settingsDraft: engine.Settings}
	app.updates = updateState{
		enabled: true, nextCheck: now.Add(10 * time.Second),
		dispatch: func(fn func()) { events <- fn },
	}
	return app, &now, events
}

func receiveUpdateEvent[T any](t *testing.T, events <-chan T) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for update worker")
		var zero T
		return zero
	}
}

func TestWindowsUpdatesRequireThePackagedExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "QingXi.exe")
	if hasWindowsUpdateFiles(exe) {
		t.Fatal("enabled directory updates for a standalone executable")
	}
	list := filepath.Join(dir, ".mygo-files")
	if err := os.WriteFile(list, []byte("Other.exe\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if hasWindowsUpdateFiles(exe) {
		t.Fatal("accepted another app's installed file list")
	}
	if err := os.WriteFile(list, []byte("LICENSE\r\nQingXi.exe\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !hasWindowsUpdateFiles(exe) || hasWindowsUpdateFiles(filepath.Join(dir, "QingXi-v0.1.1-windows-x64.exe")) {
		t.Fatal("expected only the packaged executable to support in-place updates")
	}
}

func TestAutomaticUpdateCheckScheduleAndOptOut(t *testing.T) {
	a, now, events := updateTestApp(t)
	a.updates.check = func(context.Context) (*updateOffer, error) { return nil, nil }
	*now = now.Add(9 * time.Second)
	a.tickUpdate(*now)
	if a.updates.phase != updateIdle {
		t.Fatal("checked before startup delay")
	}
	*now = now.Add(time.Second)
	a.settingsDraft.AutoCheckUpdates = false
	a.tickUpdate(*now)
	if a.updates.phase != updateIdle {
		t.Fatal("checked with automatic updates disabled")
	}
	a.settingsDraft.AutoCheckUpdates = true
	a.tickUpdate(*now)
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateCurrent || a.page == "updates" {
		t.Fatal("background check should finish quietly when up to date")
	}
	*now = now.Add(24*time.Hour - time.Second)
	a.tickUpdate(*now)
	if a.updates.phase != updateCurrent {
		t.Fatal("checked again before 24 hours")
	}
	*now = now.Add(time.Second)
	a.tickUpdate(*now)
	if a.updates.phase != updateChecking {
		t.Fatal("did not check after 24 hours")
	}
	receiveUpdateEvent(t, events)()
}

func TestUpdateCheckErrorsAndRepeatedRequests(t *testing.T) {
	a, _, events := updateTestApp(t)
	networkError := errors.New("network unavailable")
	a.updates.check = func(context.Context) (*updateOffer, error) { return nil, networkError }
	a.checkForUpdates(false)
	receiveUpdateEvent(t, events)()
	if a.updates.err != nil || a.page == "updates" {
		t.Fatal("background check exposed a network error")
	}
	a.checkForUpdates(false)
	a.checkForUpdates(true)
	a.checkForUpdates(true)
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateCheckFailed || !errors.Is(a.updates.err, networkError) || a.page != "updates" {
		t.Fatal("manual request did not attach to the check in progress")
	}
	select {
	case <-events:
		t.Fatal("started a second check while a check was running")
	default:
	}
	a.updates.check = func(context.Context) (*updateOffer, error) {
		return &updateOffer{version: "0.1.2", notes: "Changes"}, nil
	}
	a.checkForUpdates(true)
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateAvailable || a.updates.offer.notes != "Changes" {
		t.Fatal("manual retry did not show the version")
	}
	a.postponeUpdate()
	if a.updates.phase != updateIdle || a.page != "settings" {
		t.Fatal("later did not dismiss the offer")
	}
}

func TestUpdateInstallationAndRestartRespectBreaks(t *testing.T) {
	a, _, events := updateTestApp(t)
	started := make(chan struct{}, 1)
	a.updates.offer = &updateOffer{version: "0.1.2", install: func(ctx context.Context) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}}
	a.updates.phase = updateAvailable
	a.updates.relaunch = func() { t.Error("unexpected restart") }
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	a.installUpdate()
	if a.updates.phase != updateAvailable {
		t.Fatal("accepted install during a break")
	}
	if err := a.Engine.EndRest(false); err != nil {
		t.Fatal(err)
	}
	a.installUpdate()
	receiveUpdateEvent(t, started)
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	a.syncUpdate()
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateAvailable || a.updates.err != nil {
		t.Fatal("cancelled install did not return to the offer")
	}
	if err := a.Engine.EndRest(false); err != nil {
		t.Fatal(err)
	}

	signatureError := errors.New("invalid update signature")
	a.updates.offer.install = func(context.Context) error { return signatureError }
	a.installUpdate()
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateInstallFailed || !errors.Is(a.updates.err, signatureError) {
		t.Fatal("signature error did not leave a retryable state")
	}
	a.updates.offer.install = func(context.Context) error { return nil }
	a.installUpdate()
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateReady {
		t.Fatal("installed update should wait for user restart")
	}

	restarted := false
	a.updates.relaunch = func() { restarted = true }
	a.show("settings")
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	a.restartUpdate()
	if restarted || a.updates.phase != updateReady {
		t.Fatal("break discarded or restarted the pending update")
	}
	if err := a.Engine.EndRest(false); err != nil {
		t.Fatal(err)
	}
	a.restartUpdate()
	if !restarted {
		t.Fatal("restart did not resume after break")
	}
}

func TestUpdateOfferWaitsUntilBreakEnds(t *testing.T) {
	a, _, events := updateTestApp(t)
	a.updates.check = func(context.Context) (*updateOffer, error) {
		return &updateOffer{version: "0.1.2"}, nil
	}
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	a.checkForUpdates(false)
	receiveUpdateEvent(t, events)()
	if a.updates.phase != updateAvailable || a.page == "updates" {
		t.Fatal("update should be available without interrupting the break")
	}
	if err := a.Engine.EndRest(false); err != nil {
		t.Fatal(err)
	}
	a.syncUpdate()
	if a.page != "updates" || a.updates.showWhenSafe {
		t.Fatal("did not show the deferred update after the break")
	}
}
