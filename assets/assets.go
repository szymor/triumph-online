// Package assets holds the graphics, sounds, music and levels of the game.
//
// See README.md for the file formats.
package assets

import "embed"

//go:embed *.json *.png levels screens sounds music
var FS embed.FS
