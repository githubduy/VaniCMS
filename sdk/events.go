package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

// Emit sends an event to the core, where the handlers registered for its name run. The core answers as soon as it
// has accepted the event, not when the handlers have finished. An error means the event was not delivered; the plugin
// decides whether that matters.
func Emit(name string, data map[string]any) error {
	sock, token := os.Getenv(EnvCallback), os.Getenv(EnvToken)
	if sock == "" {
		return errors.New("no event channel: " + EnvCallback + " is not set")
	}
	body, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodPost, "http://core/_vani/event", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderToken, token)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("core answered %d", res.StatusCode)
	}
	return nil
}
