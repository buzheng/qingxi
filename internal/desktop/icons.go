package desktop

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Canonical Lucide geometry is shared by navigation, pickers and icon actions.
// License notices are retained beside the source and in packaged resources.
//
//go:embed icons/*.svg
var iconFiles embed.FS

var icons = func() map[string]*ui.SVG {
	names, err := fs.Glob(iconFiles, "icons/*.svg")
	if err != nil {
		panic(err)
	}
	result := make(map[string]*ui.SVG, len(names))
	for _, name := range names {
		data, err := iconFiles.ReadFile(name)
		if err != nil {
			panic(err)
		}
		key := strings.TrimSuffix(strings.TrimPrefix(name, "icons/"), ".svg")
		result[key] = ui.MustParseSVG(data)
	}
	return result
}()

func iconButton(c *ui.Context, key, icon, label string, accent bool) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c.Key(key)).Size(36, 36).Radius(t.Radius).Center().Label(label).Tooltip(label)
	ink := t.Text
	switch {
	case accent:
		button.Background(t.Accent).Border(1, t.Accent)
		ink = t.AccentText
	case button.Pressed():
		button.Background(t.SurfacePressed).Border(1, t.Border)
	case button.Hovered():
		button.Background(t.SurfaceHover).Border(1, t.Border)
	default:
		button.Background(cardSurface(t)).Border(1, t.Border.Alpha(.75))
	}
	button.Children(func() { ui.Icon(c, icons[icon]).Size(18, 18).TextColor(ink) })
	return button
}

func iconBadge(c *ui.Context, key string, size, iconSize float32, active bool) {
	t := c.Theme()
	icon := icons[key]
	if icon == nil {
		icon = icons["bell"]
	}
	bg := t.SurfaceHover
	ink := t.TextMuted
	border := t.Border.Alpha(.65)
	if active {
		if t.Dark {
			bg = t.Accent.Alpha(.16)
		} else {
			bg = t.Accent.Alpha(.11)
		}
		ink = t.Accent
		border = t.Accent.Alpha(.24)
	}
	ui.Box(c).Size(size, size).Radius(size/2).Background(bg).Border(1, border).Center().Shrink(0).Children(func() {
		ui.Icon(c, icon).Size(iconSize, iconSize).TextColor(ink)
	})
}
