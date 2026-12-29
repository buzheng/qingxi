package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

// appTheme derives QingXi's forest-green visual palette from the system theme
// while preserving system text scaling and high-contrast accessibility modes.
func appTheme(c *ui.Context) *ui.Theme {
	t := *c.Theme()
	t.Radius = 10
	if c.Preferences().HighContrast {
		return &t
	}
	color := func(light, dark string) ui.Color {
		if t.Dark {
			return ui.Hex(dark)
		}
		return ui.Hex(light)
	}
	t.Background = color("#fafbf9", "#141816")
	t.Surface = color("#f1f4f1", "#1c221f")
	t.SurfaceHover = color("#e7ece8", "#252d29")
	t.SurfacePressed = color("#dce4de", "#2d3732")
	t.Border = color("#dce3dd", "#2c3530")
	t.Text = color("#18201c", "#ecf2ee")
	t.TextMuted = color("#58675f", "#96a69d")
	t.Accent = color("#268466", "#3fb98c")
	t.AccentHover = color("#1f7358", "#4ec99c")
	t.AccentPressed = color("#19614a", "#319f77")
	t.AccentText = color("#ffffff", "#0b1a14")
	t.InactiveAccent = color("#8ca89c", "#356150")
	t.Warning = color("#c97a1b", "#e5a446")
	t.Danger = color("#c9403a", "#e5655f")
	t.Focus, t.Selection = t.Accent.Alpha(.75), t.Accent.Alpha(.20)
	if t.Dark {
		t.Focus, t.Selection = t.Accent.Alpha(.85), t.Accent.Alpha(.28)
	}
	t.Success = t.Accent
	return &t
}

func cardSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Surface
	}
	return ui.Hex("#ffffff")
}

func (a *App) panelSurface(c *ui.Context) ui.Color {
	t := c.Theme()
	if !a.useVibrancy(c) {
		return cardSurface(t)
	}
	if t.Dark {
		return ui.RGBA(255, 255, 255, .055)
	}
	return ui.RGBA(255, 255, 255, .48)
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
	case "paused", core.StatusIdle:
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
	var theme *ui.Theme
	if colorLuminance(color) > 0.179 {
		theme = ui.LightTheme()
		theme.Text = ui.Hex("#000000")
		theme.TextMuted = theme.Text.Alpha(.62)
		theme.Accent = ui.Hex("#268466")
		theme.AccentText = ui.Hex("#ffffff")
		theme.Surface = theme.Text.Alpha(.07)
		theme.SurfaceHover = theme.Text.Alpha(.12)
		theme.SurfacePressed = theme.Text.Alpha(.18)
		theme.Border = theme.Text.Alpha(.14)
	} else {
		theme = ui.DarkTheme()
		theme.Text = ui.Hex("#ffffff")
		theme.TextMuted = theme.Text.Alpha(.68)
		theme.Accent = ui.Hex("#3fb98c")
		theme.AccentText = ui.Hex("#0b1a14")
		theme.Surface = theme.Text.Alpha(.10)
		theme.SurfaceHover = theme.Text.Alpha(.16)
		theme.SurfacePressed = theme.Text.Alpha(.22)
		theme.Border = theme.Text.Alpha(.18)
	}
	theme.Radius = 10
	theme.Background = color
	return theme
}
