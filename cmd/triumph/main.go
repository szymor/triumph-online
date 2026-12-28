// Command triumph is the game client.
package main

import (
	"flag"
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/client"
	"github.com/szymor/triumph-online/internal/storage"
)

func main() {
	mission := flag.Int("mission", 0, "start at this mission without saving anything, for testing")
	flag.Parse()
	files, err := storage.Open()
	if *mission != 0 {
		files, err = storage.Memory{}, nil
	}
	if err != nil {
		log.Printf("progress will not be saved: %v", err)
		files = storage.Memory{}
	}
	game, err := client.New(files, *mission)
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
