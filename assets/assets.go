// Package assets holds the graphics, sounds, music and levels of the game.
//
// See README.md for the file formats.
package assets

import "embed"

// FS holds the images, objects, levels and screens.
//
//go:embed *.json *.png levels screens ui/*.png
var FS embed.FS

// Sounds is separate so that the server, which never uses it, does not contain it.
//
//go:embed sounds
var Sounds embed.FS
