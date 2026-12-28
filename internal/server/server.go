// Package server hosts online games.
package server

import (
	"encoding/json"
	"net/http"

	"github.com/szymor/triumph-online/internal/protocol"
)

// Status is what a server reports about itself.
type Status struct {
	Protocol int `json:"protocol"`
}

// Handler serves every HTTP endpoint of the game server.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// An error here means the client has gone away.
		_ = json.NewEncoder(w).Encode(Status{Protocol: protocol.Version})
	})
	return mux
}
