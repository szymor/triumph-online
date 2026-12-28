//go:build !js

package assets

import "embed"

// Music is empty in the browser, to keep the download small.
//
//go:embed music/*.ogg
var Music embed.FS
