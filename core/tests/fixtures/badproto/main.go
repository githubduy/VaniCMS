// Command badproto is a sample plugin that answers with a protocol version this core does not speak. The core must
// report it as failed, and the site must still start.
package main

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
)

func main() {
	sock := os.Getenv("VANI_SOCKET")
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		log.Fatal(err)
	}
	// The core holds our stdin; EOF means it stopped us.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}()
	log.Fatal(http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"protocol": 99, "id": "badproto", "version": "1.0.0", "name": "Bad protocol"})
	})))
}
