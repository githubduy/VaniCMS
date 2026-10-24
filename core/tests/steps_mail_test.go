package tests

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/cucumber/godog"

	"github.com/vanicms/vanicms/core/features/settings"
)

// fakeSMTP is a mail server for the tests. It accepts every message and keeps it.
type fakeSMTP struct {
	ln   net.Listener
	port int
	mu   sync.Mutex
	msgs []string
}

// startFakeSMTP listens on a free port of this machine.
func startFakeSMTP() (*fakeSMTP, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	f := &fakeSMTP{ln: ln, port: ln.Addr().(*net.TCPAddr).Port}
	go f.serve()
	return f, nil
}

// Close stops listening.
func (f *fakeSMTP) Close() { _ = f.ln.Close() }

func (f *fakeSMTP) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.session(conn)
	}
}

// session speaks the part of SMTP that a plain message needs: greeting, EHLO, MAIL, RCPT, DATA and QUIT.
func (f *fakeSMTP) session(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	reply := func(s string) { _, _ = fmt.Fprintf(conn, "%s\r\n", s) }
	reply("220 fake.local ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			reply("250 fake.local")
		case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"), strings.HasPrefix(cmd, "RSET"), strings.HasPrefix(cmd, "NOOP"):
			reply("250 OK")
		case strings.HasPrefix(cmd, "DATA"):
			reply("354 end with a line that holds one dot")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			f.mu.Lock()
			f.msgs = append(f.msgs, b.String())
			f.mu.Unlock()
			reply("250 queued")
		case strings.HasPrefix(cmd, "QUIT"):
			reply("221 bye")
			return
		default:
			reply("502 not implemented")
		}
	}
}

// findMail returns a message to the address that contains the text.
func (w *world) findMail(to, text string) (string, bool) {
	if w.mailbox == nil {
		return "", false
	}
	w.mailbox.mu.Lock()
	defer w.mailbox.mu.Unlock()
	for _, m := range w.mailbox.msgs {
		if strings.Contains(m, "To: "+to) && strings.Contains(m, text) {
			return m, true
		}
	}
	return "", false
}

// waitForMail waits for a message to the address that contains the text.
func (w *world) waitForMail(seconds int, to, text string) (string, error) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for {
		if m, ok := w.findMail(to, text); ok {
			return m, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("no message to %s containing %q within %d seconds", to, text, seconds)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

var tokenRe = regexp.MustCompile(`token=([A-Za-z0-9_-]+)`)

// resetTokenFor takes the token out of the reset link in the email to the address.
func (w *world) resetTokenFor(to string) (string, error) {
	m, err := w.waitForMail(10, to, "/password/reset?token=")
	if err != nil {
		return "", err
	}
	match := tokenRe.FindStringSubmatch(m)
	if match == nil {
		return "", fmt.Errorf("the email to %s has no reset link", to)
	}
	return match[1], nil
}

// mailServerRuns starts the fake mail server for the rest of the scenario.
func (w *world) mailServerRuns() error {
	f, err := startFakeSMTP()
	if err != nil {
		return err
	}
	w.mailbox = f
	return nil
}

// ownerSetsUpMail saves the mail settings: the fake server, the given security and password.
func (w *world) ownerSetsUpMail(security, password string) error {
	if w.mailbox == nil {
		return fmt.Errorf("no mail server is running")
	}
	form := url.Values{"host": {"127.0.0.1"}, "port": {fmt.Sprint(w.mailbox.port)}, "security": {security}, "user": {""},
		"password": {password}, "from_name": {"VaniCMS"}, "from_email": {"shop@example.com"}}
	if err := w.do(w.client, "POST", "/admin/mail", form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/mail?saved=1")
}

// ownerSendsTestMail queues a test message to the owner, who then waits for it in the outbox.
func (w *world) ownerSendsTestMail() error {
	if err := w.do(w.client, "POST", "/admin/mail/test", nil); err != nil {
		return err
	}
	return w.redirectedTo("/admin/mail?queued=1")
}

// ownerTriesTestMail sends the test request; the caller checks the answer.
func (w *world) ownerTriesTestMail() error {
	return w.do(w.client, "POST", "/admin/mail/test", nil)
}

// mailboxHasNo checks that no message reached the address, after giving the worker a second to send.
func (w *world) mailboxHasNo(to string) error {
	time.Sleep(time.Second)
	if _, ok := w.findMail(to, ""); ok {
		return fmt.Errorf("a message was sent to %s", to)
	}
	return nil
}

// mailPasswordIsEncrypted checks that the stored mail password is not the password itself.
func (w *world) mailPasswordIsEncrypted(plain string) error {
	stored := settings.Get(context.Background(), w.app.DB, "core", "smtp_password", "")
	if stored == "" || strings.Contains(stored, plain) {
		return fmt.Errorf("the stored mail password is %q", stored)
	}
	return nil
}

// visitorAsksReset sends the forgotten-password form from a browser that is not signed in.
func (w *world) visitorAsksReset(email string) error {
	return w.do(newClient(), "POST", "/password/forgot", url.Values{"email": {email}})
}

// resetFromEmail opens the link from the email, checks the page, and sets the new password.
func (w *world) resetFromEmail(to, password string) error {
	token, err := w.resetTokenFor(to)
	if err != nil {
		return err
	}
	c := newClient()
	if err := w.do(c, "GET", "/password/reset?token="+token, nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if err := w.do(c, "POST", "/password/reset", url.Values{"token": {token}, "password": {password}, "confirm": {password}}); err != nil {
		return err
	}
	return w.redirectedTo("/login?reset=1")
}

// resetRefused uses the link from the email again. A link that is used or expired must be refused.
func (w *world) resetRefused(to string) error {
	token, err := w.resetTokenFor(to)
	if err != nil {
		return err
	}
	const pw = "another pass 2027"
	if err := w.do(newClient(), "POST", "/password/reset", url.Values{"token": {token}, "password": {pw}, "confirm": {pw}}); err != nil {
		return err
	}
	return w.status(http.StatusBadRequest)
}

// resetLinkExpired moves the expiry of the user's links into the past.
func (w *world) resetLinkExpired(email string) error {
	_, err := w.app.DB.Exec(`UPDATE password_resets SET expires_at = '2000-01-01 00:00:00'
		WHERE user_id = (SELECT id FROM users WHERE email = ?)`, email)
	return err
}

func registerMail(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a mail server is running$`, w.mailServerRuns)
	sc.Step(`^the owner sets up the mail server with security "([^"]*)"$`, func(security string) error {
		return w.ownerSetsUpMail(security, "")
	})
	sc.Step(`^the owner sets up the mail server with security "([^"]*)" and password "([^"]*)"$`, w.ownerSetsUpMail)
	sc.Step(`^the owner sends a test email$`, w.ownerSendsTestMail)
	sc.Step(`^the owner tries to send a test email$`, w.ownerTriesTestMail)
	sc.Step(`^within (\d+) seconds the mail server has a message to "([^"]*)" containing "([^"]*)"$`, func(seconds int, to, text string) error {
		_, err := w.waitForMail(seconds, to, text)
		return err
	})
	sc.Step(`^the mail server has no message to "([^"]*)"$`, w.mailboxHasNo)
	sc.Step(`^the mail password is not stored in plain text "([^"]*)"$`, w.mailPasswordIsEncrypted)
	sc.Step(`^a visitor asks to reset the password of "([^"]*)"$`, w.visitorAsksReset)
	sc.Step(`^the reset link from the email to "([^"]*)" sets the password "([^"]*)"$`, w.resetFromEmail)
	sc.Step(`^the reset link from the email to "([^"]*)" is refused$`, w.resetRefused)
	sc.Step(`^the reset link of "([^"]*)" has expired$`, w.resetLinkExpired)
}
