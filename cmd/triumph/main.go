// Command triumph is the game client.
package main

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/client"
)

func main() {
	game, err := client.New()
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowTitle("Triumph Online")
	ebiten.SetWindowSize(client.ScreenWidth, client.ScreenHeight)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
