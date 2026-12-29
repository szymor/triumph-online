// Command triumph is the game client.
package main

import (
	"flag"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/client"
	"github.com/szymor/triumph-online/internal/storage"
)

func main() {
	mission := flag.Int("mission", 0, "start at this mission without saving anything, for testing")
	silent := flag.Bool("no-sound", false, "play without sound and music")
	flag.Parse()
	files, err := storage.Open()
	if *mission != 0 {
		files, err = storage.Memory{}, nil
	}
	if err != nil {
		log.Printf("progress will not be saved: %v", err)
		files = storage.Memory{}
	}
	game, err := client.New(files, *mission, *silent)
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowTitle("Triumph Online")
	ebiten.SetWindowSize(client.ScreenWidth, client.ScreenHeight)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(game); err != nil {
		log.Print(err)
		// Ebitengine ends the game when there is no sound device, and cannot begin again in the same process.
		if *silent || !strings.HasPrefix(err.Error(), "audio: ") || again("-no-sound") != nil {
			os.Exit(1)
		}
	}
}

// again starts the program anew with one more flag.
func again(more string) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(path, append([]string{more}, os.Args[1:]...)...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Start()
}
