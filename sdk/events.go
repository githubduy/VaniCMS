package sdk

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

// emitTries is how many times Emit tries to reach the core.
const emitTries = 3

// emitWait is the wait before the second try; the wait before each later try grows by the same amount.
var emitWait = 200 * time.Millisecond

// Emit sends an event to the core, where the handlers registered for its name run. The core answers as soon as it
// has accepted the event, not when the handlers have finished. When the core cannot be reached, or answers with a
// server error, Emit tries again after a short wait, up to emitTries times. A refused event (the token is wrong, or
// the event is malformed) is not sent again. Each call of Emit has its own key, and the retries reuse it, so a retry
// does not run the handlers twice.
func Emit(name string, data map[string]any) error {
	return emit(newEventKey(), name, data)
}

// EmitOnce is Emit with a key the plugin chooses, such as the id of an order. The core handles an event whose key it
// has seen in the last ten minutes only once, so calling EmitOnce again with the same key, for example after the
// plugin restarts, is safe. A key may be at most 200 bytes.
func EmitOnce(key, name string, data map[string]any) error {
	return emit(key, name, data)
}

// newEventKey makes a random key for an event that has none of its own.
func newEventKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// emit sends the event under its key, trying again when the core is not reached.
func emit(key, name string, data map[string]any) error {
	body, err := json.Marshal(map[string]any{"id": key, "name": name, "data": data})
	if err != nil {
		return err
	}
	for try := 1; ; try++ {
		retry, err := emitOnce(body)
		if err == nil || !retry || try >= emitTries {
			return err
		}
		time.Sleep(time.Duration(try) * emitWait)
	}
}

// emitOnce sends the event body once. It reports whether a later try may succeed.
func emitOnce(body []byte) (bool, error) {
	sock, token := os.Getenv(EnvCallback), os.Getenv(EnvToken)
	if sock == "" {
		return false, errors.New("no event channel: " + EnvCallback + " is not set")
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodPost, "http://core/_vani/event", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderToken, token)
	res, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode == http.StatusNoContent {
		return false, nil
	}
	return res.StatusCode >= http.StatusInternalServerError, fmt.Errorf("core answered %d", res.StatusCode)
}
