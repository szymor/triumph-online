// Command triumph-server hosts online games.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/szymor/triumph-online/internal/server"
)

func main() {
	cfg := server.Defaults()
	addr := flag.String("addr", ":2099", "address to listen on")
	flag.IntVar(&cfg.Clients, "players", cfg.Clients, "the most players at one time")
	flag.IntVar(&cfg.PerAddress, "per-address", cfg.PerAddress, "the most players from one network address")
	flag.IntVar(&cfg.Rooms, "rooms", cfg.Rooms, "the most rooms at one time")
	flag.BoolVar(&cfg.TrustProxy, "behind-proxy", false, "take player addresses from the X-Forwarded-For header")
	flag.Parse()
	if err := run(*addr, cfg); err != nil {
		log.Fatal(err)
	}
}

func run(addr string, cfg server.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	games, err := server.New(cfg)
	if err != nil {
		return err
	}
	defer games.Close()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("listening on %s", ln.Addr())

	srv := &http.Server{Handler: games, ReadHeaderTimeout: 5 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	log.Print("shutting down")
	games.Close()
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(timeout); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
