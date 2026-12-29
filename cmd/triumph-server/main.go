// Command triumph-server hosts online games.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"github.com/szymor/triumph-online/internal/release"
	"github.com/szymor/triumph-online/internal/server"
)

func main() {
	s, err := read(os.Args[1:], os.LookupEnv, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return
	case err != nil:
		log.Fatal(err)
	case s.version:
		fmt.Println("Triumph Online server,", release.Name())
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, s, nil); err != nil {
		log.Fatal(err)
	}
}

// run serves until the context ends. It tells its address to started, if there is one.
func run(ctx context.Context, s settings, started chan<- net.Addr) error {
	secure, err := s.tls()
	if err != nil {
		return err
	}
	games, err := server.New(s.Config)
	if err != nil {
		return err
	}
	defer games.Close()
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	how := "without encryption"
	if secure != nil {
		how = "with encryption"
	}
	log.Printf("%s, listening on %s %s", release.Name(), ln.Addr(), how)
	if started != nil {
		started <- ln.Addr()
	}

	srv := &http.Server{Handler: games, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute, TLSConfig: secure}
	failed := make(chan error, 1)
	go func() {
		if secure != nil {
			failed <- srv.ServeTLS(ln, "", "")
		} else {
			failed <- srv.Serve(ln)
		}
	}()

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

// tls returns how to encrypt, or nil.
func (s *settings) tls() (*tls.Config, error) {
	switch {
	case s.domain != "":
		// Let's Encrypt checks the name over port 443 itself, so port 80 is not needed.
		m := autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(s.domain),
			Cache: autocert.DirCache(s.certDir), Client: &acme.Client{DirectoryURL: s.acme}}
		return m.TLSConfig(), nil
	case s.cert != "":
		if _, err := tls.LoadX509KeyPair(s.cert, s.key); err != nil {
			return nil, err
		}
		// The files are read for every connection, so that a renewed certificate works at once.
		return &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			c, err := tls.LoadX509KeyPair(s.cert, s.key)
			return &c, err
		}}, nil
	}
	return nil, nil
}
