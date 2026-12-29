package client

import (
	"log"
	"syscall/js"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/session"
)

const inBrowser = true

var (
	document = js.Global().Get("document")
	page     = js.Global().Get("triumph") // from internal/web/page/start.js
	warned   bool
)

// homeServer is the one that the page comes from, because the two always fit together.
func homeServer() string {
	where := js.Global().Get("location")
	if !where.Truthy() {
		return session.DefaultServer
	}
	return session.OfPage(where.Get("href").String())
}

func howToUpdate(version string) string {
	return "Version " + version + " is out. Reload this page to get it."
}

func pageHidden() bool { return document.Truthy() && document.Get("hidden").Bool() }

// warnBeforeLeaving makes the browser ask before it closes or reloads the page. The game also gets the keys then that are
// shortcuts of the browser otherwise.
func warnBeforeLeaving(busy bool) {
	if busy != warned && page.Truthy() {
		page.Set("busy", busy)
		warned = busy
	}
}

// tellStarted makes the page show the game instead of the loading screen.
func tellStarted() {
	if page.Truthy() {
		page.Call("started")
	}
}

// unpackSounds lets the browser do it, which is many times faster and does not hold up the game. What a browser cannot
// read is unpacked by the game when it is needed.
func unpackSounds() {
	if !page.Truthy() {
		return
	}
	for _, name := range soundNames() {
		data, err := assets.Sounds.ReadFile("sounds/" + name + ".ogg")
		if err != nil {
			continue
		}
		packed := js.Global().Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(packed, data)
		var done, failed js.Func
		release := func() { done.Release(); failed.Release() }
		done = js.FuncOf(func(_ js.Value, args []js.Value) any {
			pcm := make([]byte, args[0].Length())
			js.CopyBytesToGo(pcm, args[0])
			keepEffect(name, pcm)
			release()
			return nil
		})
		failed = js.FuncOf(func(_ js.Value, args []js.Value) any {
			log.Printf("the browser cannot read the sound %s: %s", name, args[0].Call("toString").String())
			release()
			return nil
		})
		page.Call("unpack", packed, sampleRate).Call("then", done, failed)
	}
}
