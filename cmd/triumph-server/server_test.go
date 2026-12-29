package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/server"
)

func TestSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "server.conf")
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{"TRIUMPH_CONFIG": file, "TRIUMPH_ROOMS": "20", "TRIUMPH_PLAYERS": "30"}
	get := func(args ...string) (settings, error) {
		return read(args, func(k string) (string, bool) { v, ok := env[k]; return v, ok }, io.Discard)
	}
	write("# limits\n\nplayers = 1\nrooms=2\r\n per-address = 3 \nbehind-proxy = true\n")
	s, err := get("-players", "40")
	if err != nil || s.Clients != 40 || s.Rooms != 20 || s.PerAddress != 3 || !s.TrustProxy || s.addr != ":2099" {
		t.Errorf("got %+v, %v", s, err)
	}
	if s, err := get("-domain", "play.example.org"); err != nil || s.addr != ":443" {
		t.Errorf("got %+v, %v", s, err)
	}
	for _, bad := range []string{"rom = 2", "per-address = many", "per-address = 0", "players", "config = x", "cert = a",
		"domain = https://example.org", "cert = a\nkey = b\ndomain = example.org"} {
		if write(bad); bad != "" {
			if _, err := get(); err == nil {
				t.Errorf("accepted %q", bad)
			}
		}
	}
	env["TRIUMPH_ROOMS"] = "x"
	if _, err := get("-config", ""); err == nil {
		t.Error("accepted a wrong variable")
	}
}

// TestEncrypted plays the first messages over TLS, with a certificate that is made here.
func TestEncrypted(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := settings{Config: server.Defaults(), addr: "127.0.0.1:0", cert: filepath.Join(dir, "c.pem"), key: filepath.Join(dir, "k.pem")}
	for name, b := range map[string]*pem.Block{s.cert: {Type: "CERTIFICATE", Bytes: der}, s.key: {Type: "PRIVATE KEY", Bytes: secret}} {
		if err := os.WriteFile(name, pem.EncodeToMemory(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	started, ended := make(chan net.Addr, 1), make(chan error, 1)
	go func() { ended <- run(ctx, s, started) }()
	var address net.Addr
	select {
	case address = <-started:
	case err := <-ended:
		t.Fatal(err)
	}
	known := x509.NewCertPool()
	known.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: known}, ForceAttemptHTTP2: true}}
	ws, _, err := websocket.Dial(ctx, "wss://"+address.String()+protocol.Path, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	hello, _ := json.Marshal(protocol.Request{Type: protocol.Hello, Version: protocol.Version, Name: "Ann"})
	if err := ws.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatal(err)
	}
	_, data, err := ws.Read(ctx)
	var r protocol.Reply
	if err != nil || json.Unmarshal(data, &r) != nil || r.Type != protocol.Welcome {
		t.Errorf("got %s, %v", data, err)
	}
	stop()
	if err := <-ended; err != nil {
		t.Errorf("ended with %v", err)
	}
}
