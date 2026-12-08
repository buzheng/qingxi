package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

type restColorPreset struct {
	hex string
	key string
}

var restColorPresets = []restColorPreset{
	{hex: core.DefaultRestBackgroundColor, key: "black"},
	{hex: "#0f1a16", key: "forest"},
	{hex: "#111827", key: "midnight"},
	{hex: "#1c1917", key: "charcoal"},
	{hex: "#e7f0ec", key: "mist"},
	{hex: "#f6f3ec", key: "parchment"},
}

// appTheme derives QingXi's forest-green visual palette from the system theme
// while preserving system text scaling and high-contrast accessibility modes.
func appTheme(c *ui.Context) *ui.Theme {
	base := c.Theme()
	prefs := c.Preferences()
	if prefs.HighContrast {
		// Respect OS high-contrast palettes (Windows Contrast Themes & macOS Increase Contrast).
		t := *base
		t.Radius = 10
		return &t
	}
	t := *base
	t.Radius = 10
	if base.Dark {
		t.Background = ui.Hex("#141816")
		t.Surface = ui.Hex("#1c221f")
		t.SurfaceHover = ui.Hex("#252d29")
		t.SurfacePressed = ui.Hex("#2d3732")
		t.Border = ui.Hex("#2c3530")
		t.Text = ui.Hex("#ecf2ee")
		t.TextMuted = ui.Hex("#96a69d")
		t.Accent = ui.Hex("#3fb98c")
		t.AccentHover = ui.Hex("#4ec99c")
		t.AccentPressed = ui.Hex("#319f77")
		t.AccentText = ui.Hex("#0b1a14")
		t.InactiveAccent = ui.Hex("#356150")
		t.Focus = ui.Hex("#3fb98c").Alpha(.85)
		t.Selection = ui.Hex("#3fb98c").Alpha(.28)
		t.Success = ui.Hex("#3fb98c")
		t.Warning = ui.Hex("#e5a446")
		t.Danger = ui.Hex("#e5655f")
	} else {
		t.Background = ui.Hex("#fafbf9")
		t.Surface = ui.Hex("#f1f4f1")
		t.SurfaceHover = ui.Hex("#e7ece8")
		t.SurfacePressed = ui.Hex("#dce4de")
		t.Border = ui.Hex("#dce3dd")
		t.Text = ui.Hex("#18201c")
		t.TextMuted = ui.Hex("#58675f")
		t.Accent = ui.Hex("#268466")
		t.AccentHover = ui.Hex("#1f7358")
		t.AccentPressed = ui.Hex("#19614a")
		t.AccentText = ui.Hex("#ffffff")
		t.InactiveAccent = ui.Hex("#8ca89c")
		t.Focus = ui.Hex("#268466").Alpha(.75)
		t.Selection = ui.Hex("#268466").Alpha(.20)
		t.Success = ui.Hex("#268466")
		t.Warning = ui.Hex("#c97a1b")
		t.Danger = ui.Hex("#c9403a")
	}
	return &t
}

func cardSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Surface
	}
	return ui.Hex("#ffffff")
}

func cardBorder(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Border.Alpha(.9)
	}
	return t.Border
}

func statusColor(t *ui.Theme, status string) ui.Color {
	switch status {
	case "working":
		return t.Accent
	case "resting":
		if t.Dark {
			return ui.Hex("#52b8c7")
		}
		return ui.Hex("#257e8c")
	case "paused":
		return t.Warning
	default:
		return t.TextMuted
	}
}

func colorLuminance(color ui.Color) float64 {
	linear := func(value uint8) float64 {
		v := float64(value) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(color.R) + 0.7152*linear(color.G) + 0.0722*linear(color.B)
}

func restTheme(color ui.Color) *ui.Theme {
	luminance := colorLuminance(color)
	theme := ui.DarkTheme()
	theme.Radius = 10
	if luminance > 0.179 {
		theme = ui.LightTheme()
		theme.Radius = 10
		theme.Text = ui.Hex("#000000")
		theme.TextMuted = ui.Hex("#000000").Alpha(.62)
		theme.Accent = ui.Hex("#268466")
		theme.AccentText = ui.Hex("#ffffff")
		theme.Surface = ui.Hex("#000000").Alpha(.07)
		theme.SurfaceHover = ui.Hex("#000000").Alpha(.12)
		theme.SurfacePressed = ui.Hex("#000000").Alpha(.18)
		theme.Border = ui.Hex("#000000").Alpha(.14)
	} else {
		theme.Text = ui.Hex("#ffffff")
		theme.TextMuted = ui.Hex("#ffffff").Alpha(.68)
		theme.Accent = ui.Hex("#3fb98c")
		theme.AccentText = ui.Hex("#0b1a14")
		theme.Surface = ui.Hex("#ffffff").Alpha(.10)
		theme.SurfaceHover = ui.Hex("#ffffff").Alpha(.16)
		theme.SurfacePressed = ui.Hex("#ffffff").Alpha(.22)
		theme.Border = ui.Hex("#ffffff").Alpha(.18)
	}
	theme.Background = color
	return theme
}
