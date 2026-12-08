package desktop

import (
	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

func (a *App) applyAppChrome(c *ui.Context) *ui.Theme {
	t := appTheme(c)
	c.SetTheme(t)
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(t.Background)
	}
	return t
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	col := ui.Column(c).Width(192).Shrink(0).FillHeight().BorderWidth(0, 1, 0, 0).BorderColor(t.Border.Alpha(.75))
	if !c.Vibrancy() {
		col.Background(t.Surface)
	}
	col.Children(func() {
		if bar.Left > 0 {
			ui.Box(c).FillWidth().Height(max(bar.Bottom+14, 46)).Shrink(0).DragWindow()
		} else if bar.Height > 0 {
			ui.Box(c).FillWidth().Height(max(bar.Height-10, 14)).Shrink(0).DragWindow()
		}
		topPad := float32(18)
		if bar.Left > 0 || bar.Height > 0 {
			topPad = 6
		}
		ui.Row(c).FillWidth().Padding(topPad, 14, 16, 14).Gap(9).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Box(c).Size(28, 28).Radius(8).LinearGradient(ui.LinearGradient{
				From:  t.Accent,
				To:    t.AccentHover,
				Angle: 145,
				Oklab: true,
			}).Center().Shrink(0).Children(func() {
				ui.Icon(c, icons["brandLeaf"]).Size(16, 16).TextColor(t.AccentText)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.messages().AppName()).FontSize(15).FontWeight(700).MaxLines(1)
				ui.Text(c, a.messages().AppTagline()).FontSize(10).MaxLines(1).TextColor(t.TextMuted)
			})
		})

		selected := a.page
		if selected == "editor" {
			selected = "reminders"
		} else if selected == "updates" {
			selected = "settings"
		}

		selectedBg := t.SurfacePressed
		sidebarTheme := *t
		if c.Vibrancy() {
			sidebarTheme.Background = ui.Transparent
			if t.Dark {
				selectedBg = t.Text.Alpha(.13)
				sidebarTheme.SurfaceHover = t.Text.Alpha(.07)
			} else {
				selectedBg = t.Text.Alpha(.08)
				sidebarTheme.SurfaceHover = t.Text.Alpha(.05)
			}
		}

		ui.Themed(c, &sidebarTheme).FillWidth().Grow(1).Background(ui.Transparent).Children(func() {
			ui.Sidebar(c.Key("navigation"), &selected, func() {
				for _, tab := range []struct{ id, label, icon string }{
					{"home", a.messages().Home(), "navHome"},
					{"activity", a.messages().Statistics(), "navActivity"},
					{"reminders", a.messages().Reminders(), "bell"},
					{"settings", a.messages().Settings(), "navSettings"},
				} {
					v := tab
					if v.id == selected {
						selectionTheme := sidebarTheme
						selectionTheme.AccentText = t.Accent
						selectionTheme.InactiveAccent = t.Accent
						selectionTheme.Background = ui.Transparent
						ui.Themed(c, &selectionTheme).FillWidth().Background(ui.Transparent).Children(func() {
							ui.SidebarItem(c, v.id, icons[v.icon], v.label).
								Radius(8).
								Background(selectedBg).
								TextColor(t.Text).
								OnClick(func() { a.page = v.id })
						})
					} else {
						ui.SidebarItem(c, v.id, icons[v.icon], v.label).
							Radius(8).
							OnClick(func() { a.page = v.id })
					}
				}
			}).FillWidth().Grow(1).Padding(2, 12, 8, 12).Background(ui.Transparent).Label(a.messages().NavigationPrimary()).OnChange(func() { a.page = selected })
		})

		a.sidebarStatusCard(c)
	})
}

func (a *App) sidebarStatusCard(c *ui.Context) {
	t := c.Theme()
	e := a.Engine
	onHome := a.page == "" || a.page == "home"
	hasUpdate := a.updates.phase == updateAvailable || a.updates.phase == updateReady
	if onHome && !hasUpdate {
		return
	}
	waiting := e.State.Status == core.StatusOutsideSchedule
	dotColor := statusColor(t, e.State.Status)

	ui.Column(c).FillWidth().Padding(8, 12, 14, 12).Gap(8).Shrink(0).Children(func() {
		if hasUpdate {
			badge := ui.ButtonBase(c.Key("sidebar-update-pill")).FillWidth().Padding(7, 10).Radius(8).
				Background(t.Accent.Alpha(.14)).Border(1, t.Accent.Alpha(.35)).
				Label(a.messages().SoftwareUpdate()).
				OnClick(func() { a.page = "updates" })
			badge.Children(func() {
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0)
					ui.Text(c, a.messages().SoftwareUpdate()).FontSize(11.5).FontWeight(600).TextColor(t.Accent).MaxLines(1).Grow(1).MinWidth(0)
				})
			})
		}
		if onHome {
			return
		}
		cardBg := t.Background.Alpha(.48)
		if !c.Vibrancy() {
			cardBg = t.SurfaceHover.Alpha(.72)
		}
		card := ui.ButtonBase(c.Key("sidebar-status")).FillWidth().Padding(9, 11).Radius(10).
			Background(cardBg).Border(1, t.Border.Alpha(.65)).
			Label(a.status()).
			OnClick(func() { a.page = "home" })
		if card.Hovered() {
			card.Background(t.SurfaceHover)
		}
		card.Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(4).Background(dotColor).Shrink(0)
					ui.Text(c, a.status()).FontSize(11).TextColor(t.TextMuted).MaxLines(1).Grow(1).MinWidth(0)
				})
				if !waiting {
					ui.Text(c, core.FormatCountdown(e.State.RemainingSeconds)).
						FontSize(16).FontWeight(600).FontFeatures("tnum").MaxLines(1)
				}
			})
		})
	})
}

func (a *App) contentTopBar(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Height <= 0 || bar.Right <= 0 {
		// On macOS, traffic lights sit above the sidebar (bar.Right == 0).
		// Letting the scroll view run flush to the top edge prevents scrolled
		// headings from clipping mid-window while keeping the top band draggable.
		return
	}
	// On Windows/Linux with right-aligned window controls, reserve a dedicated
	// top caption band so caption buttons never overlap scrolled content.
	t := c.Theme()
	ui.Row(c).FillWidth().Height(max(bar.Height, 36)).Padding(0, bar.Right, 0, 0).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(.45)).Shrink(0).DragWindow()
}

func pageContainer(c *ui.Context, fn func()) {
	bar := c.TitleBar()
	topPad := float32(22)
	if bar.Height > 0 && bar.Right > 0 {
		topPad = 14
	} else if bar.Height > 0 {
		topPad = max(bar.Bottom+6, 36)
	}
	ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(topPad, 24, 28, 24).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(640).Gap(18).Children(fn)
	})
}
