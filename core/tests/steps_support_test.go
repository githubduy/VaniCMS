package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/vanicms/vanicms/core/i18n"
)

// Steps for customer care (features/support.feature): the contact form, the web chat, the policy pages and the chat
// widget. The Customer care plugin runs as its own process, so these go through the same HTTP paths a browser uses.

// visitorSends posts the contact form as a visitor's browser does.
func (w *world) visitorSends(name, email, phone, body string) error {
	form := url.Values{"name": {name}, "email": {email}, "phone": {phone}, "body": {body}}
	return w.do(w.visitorClient(), "POST", "/ho-tro/lien-he", form)
}

// visitorSpams posts the contact form with the hidden field a robot fills in.
func (w *world) visitorSpams() error {
	form := url.Values{"name": {"Bot"}, "email": {"bot@example.com"}, "body": {"Buy now"}, "website": {"http://spam.example"}}
	return w.do(w.visitorClient(), "POST", "/ho-tro/lien-he", form)
}

func (w *world) contactRefused(text string) error {
	if err := w.status(http.StatusUnprocessableEntity); err != nil {
		return err
	}
	if !strings.Contains(w.body, text) {
		return fmt.Errorf("form does not explain %q", text)
	}
	return nil
}

// ownerSavesPolicy saves a policy page's text as the owner does in the admin.
func (w *world) ownerSavesPolicy(slug, title, body string) error {
	form := url.Values{"title": {title}, "body": {body}}
	if err := w.do(w.client, "POST", "/admin/support/policies/"+slug, form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/support/policies/" + slug + "?saved=1")
}

// visitorSaysInChat sends one line to the chat box.
func (w *world) visitorSaysInChat(text string) error {
	if err := w.do(w.visitorClient(), "POST", "/ho-tro/chat/send", url.Values{"message": {text}}); err != nil {
		return err
	}
	return w.status(http.StatusNoContent)
}

// ownerRepliesInChat answers chat 1, the first chat of an empty site.
func (w *world) ownerRepliesInChat(text string) error {
	if err := w.do(w.client, "POST", "/admin/support/chats/1/reply", url.Values{"body": {text}}); err != nil {
		return err
	}
	return w.redirectedTo("/admin/support/chats/1")
}

// visitorSeesInChat polls the chat the way the chat page does and checks the text arrived.
func (w *world) visitorSeesInChat(text string) error {
	return w.getWith(w.visitorClient(), "/ho-tro/chat/messages?after=0", http.StatusOK, text)
}

// visitorPageLoadsWidget checks that a public page asks for the chat widget script.
func (w *world) visitorPageLoadsWidget(path string) error {
	return w.getWith(w.visitorClient(), path, http.StatusOK, "/ho-tro/widget.js")
}

// widgetServed checks that the widget script is served as JavaScript and is the chat widget.
func (w *world) widgetServed() error {
	if err := w.do(w.visitorClient(), "GET", "/ho-tro/widget.js", nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if ct := w.last.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		return fmt.Errorf("content type %q, want JavaScript", ct)
	}
	if !strings.Contains(w.body, "attachShadow") {
		return fmt.Errorf("the script is not the chat widget")
	}
	return nil
}

// ownerGetsSupportMails counts the support emails in the outbox to the owner. The core handles the owner's notice
// after the visitor's request has returned, so the check waits until the emails it expects are there, then a second
// to let any extra one arrive before it counts exactly.
func (w *world) ownerGetsSupportMails(n int, to string) error {
	prefix := strings.SplitN(i18n.T(i18n.Default, "support.notify.subject"), "%s", 2)[0]
	count := func() (int, error) {
		var c int
		err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM mail_outbox WHERE to_addr = ? AND subject LIKE ? || '%'`, to, prefix).Scan(&c)
		return c, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for n > 0 {
		c, err := count()
		if err != nil {
			return err
		}
		if c >= n || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(time.Second)
	c, err := count()
	if err != nil {
		return err
	}
	if c != n {
		return fmt.Errorf("the outbox has %d support emails to %s, want %d", c, to, n)
	}
	return nil
}

func registerSupport(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a visitor sends the contact form with name "([^"]*)" email "([^"]*)" phone "([^"]*)" and the message "([^"]*)"$`, w.visitorSends)
	sc.Step(`^a robot fills in the hidden field of the contact form$`, w.visitorSpams)
	sc.Step(`^the contact form is refused with "([^"]*)"$`, w.contactRefused)
	sc.Step(`^the owner's inbox shows "([^"]*)"$`, func(text string) error {
		return w.getWith(w.client, "/admin/support", http.StatusOK, text)
	})
	sc.Step(`^the owner saves the policy page "([^"]*)" with the text "([^"]*)"$`, func(slug, body string) error {
		return w.ownerSavesPolicy(slug, "", body)
	})
	sc.Step(`^the visitor reads the policy page "([^"]*)" and sees "([^"]*)"$`, func(slug, text string) error {
		return w.getWith(w.visitorClient(), "/ho-tro/chinh-sach/"+slug, http.StatusOK, text)
	})
	sc.Step(`^the visitor writes "([^"]*)" in the chat$`, w.visitorSaysInChat)
	sc.Step(`^the owner answers "([^"]*)" in the chat$`, w.ownerRepliesInChat)
	sc.Step(`^the visitor sees "([^"]*)" in the chat$`, w.visitorSeesInChat)
	sc.Step(`^the visitor's page "([^"]*)" loads the chat widget$`, w.visitorPageLoadsWidget)
	sc.Step(`^the chat widget script is served as JavaScript$`, w.widgetServed)
	sc.Step(`^the owner gets (\d+) support emails? to "([^"]*)"$`, w.ownerGetsSupportMails)
}
