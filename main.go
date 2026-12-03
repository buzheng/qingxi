package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/desktop"
	"qingxi-mygo/locales"
)

//go:embed resources/tray.png
var trayIcon []byte

//go:embed mygo.json
var projectConfig []byte

// configVersion reads the version from mygo.json; `go run` builds carry no
// package version, while `mygo build` injects one.
func configVersion(config []byte) string {
	var project struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(config, &project) != nil {
		return ""
	}
	return project.Version
}

func main() {
	cli := locales.In(locales.Catalog.Source())
	dataDir := flag.String("data-dir", "", cli.CliDataDirHelp())
	show := flag.Bool("show", false, cli.CliShowHelp())
	flag.Parse()
	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := dataLocation(config, *dataDir)
	dir, err = filepath.Abs(dir)
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.SetName(cli.AppName())
	if mygo.App.Version() == "" {
		mygo.App.SetVersion(configVersion(projectConfig))
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(func() {
		if err := desktop.Start(dir, trayIcon, *show); err != nil {
			log.Printf("startup: %v", err)
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
			window := mygo.NewWindow(mygo.WindowOptions{Title: locales.In(mygo.App.Locale()).StartupWindowTitle(), Width: 620, Height: 300, Content: ui.View(func(c *ui.Context) {
				m := locales.In(mygo.App.Locale())
				ui.Column(c).Fill().Padding(24).Gap(16).Children(func() {
					ui.Text(c, m.StartupTitle()).FontSize(22).Bold()
					ui.Text(c, locales.ErrorText(mygo.App.Locale(), err)).TextColor(c.Theme().Danger)
					ui.Text(c, m.StartupHelp())
					ui.Button(c, m.Quit()).OnClick(mygo.App.Quit)
				})
			})})
			mygo.App.OnLocaleChanged(func(language string) { window.SetTitle(locales.In(language).StartupWindowTitle()) })
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func dataLocation(config, requested string) string {
	if requested != "" {
		return requested
	}
	return filepath.Join(config, "app.qingxi")
}
