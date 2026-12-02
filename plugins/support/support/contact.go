package support

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// excerptMax is how many characters of a message the owner's email quotes.
const excerptMax = 200

// announce tells the core that a visitor wrote in, so the owner can be told. The key is the message or chat id: a
// second event with the same key within ten minutes is handled once by the core. A failed announcement is logged
// and never reaches the shopper.
func announce(key string, data map[string]any) {
	if err := sdk.EmitOnce(key, "support.message", data); err != nil {
		log.Printf("support: %s not announced: %v", key, err)
	}
}

// contactForm is what the visitor typed on the contact page.
type contactForm struct {
	Name, Email, Phone, Subject, Body string
}

// problems returns the translation keys of what is wrong with the form. A message needs a name, the text, and a way
// back to the visitor: an email, a phone number, or both.
func (f contactForm) problems() []string {
	var errs []string
	if f.Name == "" || len(f.Name) > 120 {
		errs = append(errs, "support.err.name")
	}
	if f.Body == "" || len(f.Body) > 2000 {
		errs = append(errs, "support.err.body")
	}
	if len(f.Subject) > 200 {
		errs = append(errs, "support.err.subject")
	}
	if len(f.Email) > 200 || f.Email != "" && !strings.Contains(f.Email, "@") {
		errs = append(errs, "support.err.email")
	}
	if n := digits(f.Phone); f.Phone != "" && (n < 8 || n > 15) {
		errs = append(errs, "support.err.phone")
	}
	if f.Email == "" && f.Phone == "" {
		errs = append(errs, "support.err.reach")
	}
	return errs
}

func digits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// contactPage shows the empty form, or the thank-you line after a message was sent. A product link from the shop
// (?product=name) opens the form with a quote request for that product as the subject.
func (s *Service) contactPage(w http.ResponseWriter, r *http.Request) {
	var f contactForm
	if p := strings.TrimSpace(r.URL.Query().Get("product")); p != "" {
		f.Subject = fmt.Sprintf(T(sdk.Locale(r), "support.quote.subject"), clip(p, 150))
	}
	s.showContact(w, r, http.StatusOK, f, nil)
}

// clip shortens s to n runes, so a long product name still fits the subject field.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (s *Service) showContact(w http.ResponseWriter, r *http.Request, status int, f contactForm, errs []string) {
	lang := sdk.Locale(r)
	body, err := fragment("contact", map[string]any{"L": lang, "F": f, "Errors": errs,
		"Sent": r.URL.Query().Get("sent") == "1"})
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	sdk.WritePage(w, sdk.Page{Status: status, Title: T(lang, "support.contact.title"),
		Description: T(lang, "support.contact.lead"), Body: body})
}

// contactSubmit stores a message for the inbox. A filled-in honeypot field marks a robot, which gets a plain refusal.
func (s *Service) contactSubmit(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if r.PostFormValue("website") != "" {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}
	f := contactForm{
		Name:    strings.TrimSpace(r.PostFormValue("name")),
		Email:   strings.TrimSpace(r.PostFormValue("email")),
		Phone:   strings.TrimSpace(r.PostFormValue("phone")),
		Subject: strings.TrimSpace(r.PostFormValue("subject")),
		Body:    strings.TrimSpace(r.PostFormValue("body")),
	}
	if errs := f.problems(); len(errs) > 0 {
		s.showContact(w, r, http.StatusUnprocessableEntity, f, errs)
		return
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO support_messages (name, email, phone, subject, body) VALUES (?, ?, ?, ?, ?)`,
		f.Name, f.Email, f.Phone, f.Subject, f.Body)
	if err != nil {
		http.Error(w, "Could not send", http.StatusInternalServerError)
		return
	}
	id, _ := res.LastInsertId()
	announce("contact:"+strconv.FormatInt(id, 10), map[string]any{"kind": "contact", "name": f.Name, "email": f.Email,
		"phone": f.Phone, "excerpt": clip(f.Body, excerptMax)})
	http.Redirect(w, r, "/ho-tro/lien-he?sent=1", http.StatusSeeOther)
}
