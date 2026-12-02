package support

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// chatCookie holds the visitor's chat token. It is HttpOnly: the page never reads it, the server only checks it.
const chatCookie = "vani_support_chat"

// chatMax is the longest line a visitor may send.
const chatMax = 1000

// chatLine is one line of a chat as the visitor's page reads it.
type chatLine struct {
	ID        int64  `json:"id"`
	FromStaff bool   `json:"staff"`
	Body      string `json:"body"`
	At        string `json:"at"`
}

// chatPage shows the chat box. The box asks for new lines every few seconds (see the template).
func (s *Service) chatPage(w http.ResponseWriter, r *http.Request) {
	lang := sdk.Locale(r)
	body, err := fragment("chat", map[string]any{"L": lang})
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	sdk.WritePage(w, sdk.Page{Title: T(lang, "support.chat.title"), NoIndex: true, Body: body})
}

// chatOf returns the open chat of the visitor's cookie.
func (s *Service) chatOf(r *http.Request) (int64, bool) {
	c, err := r.Cookie(chatCookie)
	if err != nil || len(c.Value) != 32 {
		return 0, false
	}
	var id int64
	err = s.DB.QueryRowContext(r.Context(), `SELECT id FROM support_chats WHERE token = ? AND status = 'open'`, c.Value).Scan(&id)
	return id, err == nil
}

// chatMessages returns the lines after the id the page already has.
func (s *Service) chatMessages(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	out := []chatLine{}
	if id, ok := s.chatOf(r); ok {
		rows, err := s.DB.QueryContext(r.Context(), `SELECT id, from_staff, body, created_at FROM support_chat_lines
			WHERE chat_id = ? AND id > ? ORDER BY id LIMIT 200`, id, after)
		if err != nil {
			http.Error(w, "Could not read", http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var l chatLine
			var staff int
			if err := rows.Scan(&l.ID, &staff, &l.Body, &l.At); err != nil {
				http.Error(w, "Could not read", http.StatusInternalServerError)
				return
			}
			l.FromStaff = staff == 1
			out = append(out, l)
		}
	}
	writeJSON(w, out)
}

// chatSend adds the visitor's line. The first line opens a chat and sets its cookie.
func (s *Service) chatSend(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	text := strings.TrimSpace(r.PostFormValue("message"))
	if text == "" || len(text) > chatMax {
		http.Error(w, "Message is empty or too long", http.StatusUnprocessableEntity)
		return
	}
	ctx := r.Context()
	id, ok := s.chatOf(r)
	if !ok {
		token := randomToken()
		res, err := s.DB.ExecContext(ctx, `INSERT INTO support_chats (token) VALUES (?)`, token)
		if err != nil {
			http.Error(w, "Could not send", http.StatusInternalServerError)
			return
		}
		id, _ = res.LastInsertId()
		http.SetCookie(w, &http.Cookie{Name: chatCookie, Value: token, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteLaxMode, Secure: sdk.IsHTTPS(r), Expires: time.Now().AddDate(0, 3, 0)})
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO support_chat_lines (chat_id, from_staff, body) VALUES (?, 0, ?)`, id, text); err != nil {
		http.Error(w, "Could not send", http.StatusInternalServerError)
		return
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE support_chats SET last_at = datetime('now') WHERE id = ?`, id)
	// One key per chat: a burst of lines mails the owner once within the core's window, not once per line.
	announce("chat:"+strconv.FormatInt(id, 10), map[string]any{"kind": "chat", "name": "", "email": "", "phone": "",
		"excerpt": clip(text, excerptMax)})
	w.WriteHeader(http.StatusNoContent)
}
