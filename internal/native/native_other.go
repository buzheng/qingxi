//go:build !darwin && !windows

package native

import "github.com/egoist/mygo"

func Install() func()                            { return func() {} }
func BeginPresentation()                         {}
func EndPresentation()                           {}
func PrepareRest(w *mygo.Window)                 { w.SetAlwaysOnTop(true) }
func PrepareAlert(w *mygo.Window) bool           { return true }
func ShapeAlert(w *mygo.Window)                  {}
func NonActivating(w *mygo.Window, passive bool) {}
func InitiallyLocked() bool                      { return false }
