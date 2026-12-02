//go:build darwin

package native

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"log"
	"strings"
)

var restActive bool
var previousPresentation uint

func msg(id objc.ID, name string, args ...any) objc.ID {
	return objc.Send[objc.ID](id, objc.RegisterName(name), args...)
}
func cls(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// Install runs after AppKit is initialized. A local monitor protects only
// this app's Cmd+Q, matching the original app's application-level guard.
func Install() func() {
	restoreFont, err := installStatusDigitFont(nil)
	if err != nil {
		log.Printf("QingXi menu-bar digit font: %v", err)
	}
	block := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		flags := objc.Send[uint](event, objc.RegisterName("modifierFlags"))
		if restActive && flags&(1<<20) != 0 {
			key := msg(event, "charactersIgnoringModifiers")
			if strings.EqualFold(objc.Send[string](key, objc.RegisterName("UTF8String")), "q") {
				return 0
			}
		}
		return event
	})
	token := msg(cls("NSEvent"), "addLocalMonitorForEventsMatchingMask:handler:", uint64(1<<10), block)
	return func() {
		if restoreFont != nil {
			restoreFont()
		}
		if token != 0 {
			msg(cls("NSEvent"), "removeMonitor:", token)
		}
		block.Release()
	}
}
func BeginPresentation() {
	if restActive {
		return
	}
	app := msg(cls("NSApplication"), "sharedApplication")
	previousPresentation = objc.Send[uint](app, objc.RegisterName("presentationOptions"))
	restActive = true
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
	msg(app, "activateIgnoringOtherApps:", true)
	msg(app, "setPresentationOptions:", uint((1<<1)|(1<<3)))
}
func EndPresentation() {
	if !restActive {
		return
	}
	restActive = false
	app := msg(cls("NSApplication"), "sharedApplication")
	msg(app, "setPresentationOptions:", previousPresentation)
}
func PrepareRest(w *mygo.Window) {
	id := objc.ID(w.NativeHandle())
	// MyGo's Frameless hides the title bar but retains NSWindowStyleMaskTitled,
	// whose system-rounded corners leave the desktop visible on external screens.
	bounds := w.Bounds()
	msg(id, "setStyleMask:", uint(0)) // NSWindowStyleMaskBorderless
	msg(id, "setOpaque:", true)
	msg(id, "setHasShadow:", false)
	w.SetBounds(bounds)
	msg(id, "setCollectionBehavior:", uint((1<<0)|(1<<8)|(1<<6)))
	msg(id, "setLevel:", int64(25))
	msg(id, "setHidesOnDeactivate:", false)
}
func PrepareAlert(w *mygo.Window) bool { return true }
func ShapeAlert(w *mygo.Window)        {}
func NonActivating(w *mygo.Window, passive bool) {
	id := objc.ID(w.NativeHandle())
	msg(id, "setBecomesKeyOnlyIfNeeded:", passive)
}
func InitiallyLocked() bool { return false }
