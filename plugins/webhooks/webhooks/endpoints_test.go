package webhooks

import (
	"encoding/json"
	"errors"
	"regexp"
	"testing"
)

func TestCheckURL(t *testing.T) {
	cases := []struct {
		address string
		want    error
	}{
		{"https://example.com/hook", nil},
		{"https://8.8.8.8/hook", nil},
		{"https://[2606:4700:4700::1111]/hook", nil},
		{"  https://example.com/hook  ", nil},
		{"http://example.com/hook", errBadURL},
		{"ftp://example.com/hook", errBadURL},
		{"example.com/hook", errBadURL},
		{"", errBadURL},
		{"https:///hook", errBadURL},
		{"https://user:pw@example.com/hook", errBadURL},
		{"https://example.com/" + longPath(), errBadURL},
		{"https://localhost/hook", errPrivateURL},
		{"https://api.localhost/hook", errPrivateURL},
		{"https://127.0.0.1/hook", errPrivateURL},
		{"https://[::1]/hook", errPrivateURL},
		{"https://10.0.0.5/hook", errPrivateURL},
		{"https://192.168.1.10/hook", errPrivateURL},
		{"https://172.16.0.1/hook", errPrivateURL},
		{"https://169.254.169.254/latest", errPrivateURL},
		{"https://100.64.1.1/hook", errPrivateURL},
		{"https://0.0.0.0/hook", errPrivateURL},
		{"https://[fd00::1]/hook", errPrivateURL},
	}
	for _, c := range cases {
		got := checkURL(c.address)
		if !errors.Is(got, c.want) && !(got == nil && c.want == nil) {
			t.Errorf("checkURL(%q) = %v, want %v", c.address, got, c.want)
		}
	}
}

// longPath makes an address longer than the 500 bytes the form allows.
func longPath() string {
	b := make([]byte, 520)
	for i := range b {
		b[i] = 'a'
	}
	return string(b)
}

func TestParseEvents(t *testing.T) {
	got, err := parseEvents([]string{"stock.low", "bogus", "order.created", "stock.low"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "order.created" || got[1] != "stock.low" {
		t.Fatalf("parseEvents = %v, want known events in catalogue order", got)
	}
	if _, err := parseEvents([]string{"bogus"}); !errors.Is(err, errNoEvents) {
		t.Fatalf("no known event: err = %v, want errNoEvents", err)
	}
	if _, err := parseEvents(nil); !errors.Is(err, errNoEvents) {
		t.Fatalf("empty: err = %v, want errNoEvents", err)
	}
}

func TestNewSecretFormat(t *testing.T) {
	re := regexp.MustCompile(`^whsec_[0-9a-f]{64}$`)
	a, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newSecret()
	if !re.MatchString(a) || a == b {
		t.Fatalf("secrets %q and %q: want distinct whsec_ values", a, b)
	}
}

func TestEventKeys(t *testing.T) {
	if got := eventKey("order.created", json.RawMessage(`{"code":"A1","total":5}`)); got != "order:A1" {
		t.Fatalf("order key = %q", got)
	}
	if got := eventKey("payment.paid", json.RawMessage(`{"owner":"shop","ref":"A1","provider_ref":"cs_9"}`)); got != "paid:shop:A1:cs_9" {
		t.Fatalf("payment key = %q", got)
	}
	a := eventKey("stock.low", json.RawMessage(`{"product":"Mug","stock":1}`))
	b := eventKey("stock.low", json.RawMessage(`{"product":"Mug","stock":1}`))
	c := eventKey("stock.low", json.RawMessage(`{"product":"Mug","stock":2}`))
	if a != b || a == c {
		t.Fatalf("payload keys: same payload must match, different must not (%s %s %s)", a, b, c)
	}
}
