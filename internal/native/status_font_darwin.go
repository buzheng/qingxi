//go:build darwin

package native

import (
	"fmt"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// MyGo v0.6.4 does not expose its status item's button or font. Install a
// process-local NSStatusBarButton override, never modifying the inherited
// NSButton implementation. All calls and cleanup run on the AppKit thread.
// No Go internals, dependency patches, or system preferences are changed.
func installStatusDigitFont(styled func(objc.ID)) (func(), error) {
	buttonClass := objc.GetClass("NSStatusBarButton")
	if buttonClass == 0 {
		return nil, fmt.Errorf("NSStatusBarButton is unavailable")
	}
	selector := objc.RegisterName("setTitle:")
	original := objc.Send[objc.IMP](objc.ID(buttonClass), objc.RegisterName("instanceMethodForSelector:"), selector)
	if original == 0 {
		return nil, fmt.Errorf("NSStatusBarButton setTitle: is unavailable")
	}
	address, err := purego.Dlsym(purego.RTLD_DEFAULT, "class_replaceMethod")
	if err != nil {
		return nil, err
	}
	var replace func(objc.Class, objc.SEL, objc.IMP, string) objc.IMP
	purego.RegisterFunc(&replace, address)
	var setTitle func(objc.ID, objc.SEL, objc.ID)
	purego.RegisterFunc(&setTitle, uintptr(original))
	applying := false
	implementation := objc.NewIMP(func(button objc.ID, command objc.SEL, title objc.ID) {
		setTitle(button, command, title)
		if applying {
			return
		}
		applying = true
		defer func() { applying = false }()
		font := msg(button, "font")
		size := objc.Send[float64](font, objc.RegisterName("pointSize"))
		if size <= 0 {
			size = 13
		}
		mono := objc.Send[objc.ID](cls("NSFont"), objc.RegisterName("monospacedDigitSystemFontOfSize:weight:"), size, float64(0))
		if mono != 0 {
			msg(button, "setFont:", mono)
			if styled != nil {
				styled(button)
			}
		}
	})
	if !buttonClass.AddMethod(selector, implementation, "v@:@") {
		replace(buttonClass, selector, implementation, "v@:@")
	}
	return func() { replace(buttonClass, selector, original, "v@:@") }, nil
}
