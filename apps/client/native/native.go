// Package noctuaNative declares the portable boundary to the optional MyGo modules.
package noctuaNative

import (
	"context"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/native"
)

//mygo:native
type AppleSwiftUIHost interface {
	native.View
	SetTitle(title string)
}

//mygo:native
type NativeOCR interface {
	Recognize(ctx context.Context, image []byte) (string, error)
}

//mygo:native
//mygo:mainthread
type NativeAudioPlayer interface {
	Speak(text string, rate float64, done func(success bool)) error
	Stop()
}

//mygo:native
//mygo:mainthread
type NativeShare interface {
	Share(win *mygo.Window, text string) error
}

//mygo:native
//mygo:mainthread
type EInkDisplay interface {
	LowRefresh() bool
}
