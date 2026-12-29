package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/acme/autocert"

	"github.com/szymor/triumph-online/internal/server"
)

// settings is everything that the owner of a server can choose.
type settings struct {
	server.Config
	addr      string
	domain    string
	certDir   string
	acme      string
	cert, key string
	version   bool
}

const help = `Triumph Online server.

Every setting can be given as a flag, as an environment variable such as
TRIUMPH_PER_ADDRESS, or as a line such as "per-address = 4" in a file that is
named with -config. Flags win over variables, and variables win over the file.

`

// read collects the settings from the flags, the environment and the file.
func read(args []string, env func(string) (string, bool), out io.Writer) (settings, error) {
	s := settings{Config: server.Defaults()}
	f := flag.NewFlagSet("triumph-server", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprint(out, help)
		f.PrintDefaults()
	}
	file := f.String("config", "", "`file` with settings")
	f.BoolVar(&s.version, "version", false, "print the version and stop")
	f.StringVar(&s.addr, "addr", "", "`address` to listen on (default \":443\" with encryption and \":2099\" without)")
	f.StringVar(&s.domain, "domain", "", "`name` of this server. It gets a certificate from Let's Encrypt for it, whose terms you accept with this.\nPort 443 has to be open")
	f.StringVar(&s.certDir, "cert-dir", "certificates", "`folder` that keeps the certificates from Let's Encrypt")
	f.StringVar(&s.acme, "acme", autocert.DefaultACMEDirectory, "`URL` of the service that gives the certificate, to test with another one than Let's Encrypt")
	f.StringVar(&s.cert, "cert", "", "`file` with a certificate of your own, instead of -domain")
	f.StringVar(&s.key, "key", "", "`file` with its private key")
	f.IntVar(&s.Clients, "players", s.Clients, "the most players at one time")
	f.IntVar(&s.PerAddress, "per-address", s.PerAddress, "the most players from one network address")
	f.IntVar(&s.Rooms, "rooms", s.Rooms, "the most rooms at one time")
	f.BoolVar(&s.TrustProxy, "behind-proxy", false, "take player addresses from the X-Forwarded-For header. Only for servers behind a proxy")
	if err := f.Parse(args); err != nil {
		return s, err
	}
	if f.NArg() > 0 {
		return s, fmt.Errorf("unknown argument %q", f.Arg(0))
	}

	given := map[string]bool{}
	f.Visit(func(v *flag.Flag) { given[v.Name] = true })
	var errs []error
	f.VisitAll(func(v *flag.Flag) {
		name := "TRIUMPH_" + strings.ToUpper(strings.ReplaceAll(v.Name, "-", "_"))
		if value, ok := env(name); ok && !given[v.Name] {
			given[v.Name] = true
			if err := f.Set(v.Name, value); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
			}
		}
	})
	if err := errors.Join(errs...); err != nil {
		return s, err
	}
	if *file != "" {
		text, err := os.ReadFile(*file)
		if err != nil {
			return s, err
		}
		for i, line := range strings.Split(string(text), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line[0] == '#' {
				continue
			}
			name, value, ok := strings.Cut(line, "=")
			name = strings.TrimSpace(name)
			if !ok || f.Lookup(name) == nil || name == "config" || name == "version" {
				return s, fmt.Errorf("%s, line %d: unknown setting %q", *file, i+1, line)
			}
			if given[name] {
				continue
			}
			if err := f.Set(name, strings.TrimSpace(value)); err != nil {
				return s, fmt.Errorf("%s, line %d: %w", *file, i+1, err)
			}
		}
	}
	return s, s.check()
}

func (s *settings) check() error {
	switch {
	case s.Clients < 1 || s.PerAddress < 1 || s.Rooms < 1:
		return errors.New("players, per-address and rooms have to be at least 1")
	case (s.cert == "") != (s.key == ""):
		return errors.New("cert and key belong together")
	case s.cert != "" && s.domain != "":
		return errors.New("choose either domain or cert")
	case strings.ContainsAny(s.domain, "/: "):
		return errors.New("domain is only a name, such as play.example.org")
	}
	if s.addr == "" {
		s.addr = ":2099"
		if s.encrypted() {
			s.addr = ":443"
		}
	}
	return nil
}

func (s *settings) encrypted() bool { return s.domain != "" || s.cert != "" }
