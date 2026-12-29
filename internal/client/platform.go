//go:build !js

package client

import (
	"github.com/szymor/triumph-online/internal/release"
	"github.com/szymor/triumph-online/internal/session"
)

const inBrowser = false

// homeServer is the one that the game uses until the player chooses another.
func homeServer() string { return session.DefaultServer }

func howToUpdate(version string) string {
	return "Get version " + version + " at " + release.Page + "."
}

func pageHidden() bool { return false }

func warnBeforeLeaving(bool) {}

func tellStarted() {}

func unpackSounds() {
	for _, name := range soundNames() {
		effect(name)
	}
}
