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
		button.Background(t.Accent)
		ink = t.AccentText
	case button.Pressed():
		button.Background(t.SurfacePressed)
	case button.Hovered():
		button.Background(t.SurfaceHover)
	default:
		button.Background(t.Surface.Alpha(.45))
	}
	button.Children(func() { ui.Icon(c, icons[icon]).Size(18, 18).TextColor(ink) })
	return button
}
