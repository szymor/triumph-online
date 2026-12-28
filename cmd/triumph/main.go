// Command triumph is the game client.
package main

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/client"
)

func main() {
	ebiten.SetWindowTitle("Triumph Online")
	ebiten.SetWindowSize(client.ScreenWidth, client.ScreenHeight)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(client.New()); err != nil {
		log.Fatal(err)
	}
}
