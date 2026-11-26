package support

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// message is a contact form submission in the inbox.
type message struct {
	ID                                    int64
	Name, Email, Phone, Subject, Body, At string
}

// chatRow is an open chat in the inbox.
type chatRow struct {
	ID     int64
	LastAt string
}

// chatLineRow is one line of a chat thread in the admin.
type chatLineRow struct {
	FromStaff bool
	Body, At  string
}

// inbox lists the open contact messages and the open chats.
func (s *Service) inbox(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	lang := sdk.Locale(r)
	var msgs []message
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, email, phone, subject, body, created_at FROM support_messages
		WHERE status = 'open' ORDER BY id DESC LIMIT 100`)
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.ID, &m.Name, &m.Email, &m.Phone, &m.Subject, &m.Body, &m.At); err != nil {
			http.Error(w, "Could not read", http.StatusInternalServerError)
			return
		}
		msgs = append(msgs, m)
	}
	var chats []chatRow
	crows, err := s.DB.QueryContext(ctx, `SELECT id, last_at FROM support_chats WHERE status = 'open' ORDER BY last_at DESC LIMIT 100`)
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	defer crows.Close()
	for crows.Next() {
		var c chatRow
		if err := crows.Scan(&c.ID, &c.LastAt); err != nil {
			http.Error(w, "Could not read", http.StatusInternalServerError)
			return
		}
		chats = append(chats, c)
	}
	renderAdmin(w, http.StatusOK, "inbox", map[string]any{"L": lang, "Messages": msgs, "Chats": chats,
		"Title": T(lang, "support.admin.inbox")})
}

// closeMessage marks a contact message as handled.
func (s *Service) closeMessage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE support_messages SET status = 'closed' WHERE id = ?`, id); err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/support", http.StatusSeeOther)
}

// chatThread shows one chat with its lines and the reply box.
func (s *Service) chatThread(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	lang := sdk.Locale(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var status, lastAt string
	if err := s.DB.QueryRowContext(ctx, `SELECT status, last_at FROM support_chats WHERE id = ?`, id).Scan(&status, &lastAt); err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT from_staff, body, created_at FROM support_chat_lines WHERE chat_id = ? ORDER BY id LIMIT 500`, id)
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var lines []chatLineRow
	for rows.Next() {
		var staff int
		var l chatLineRow
		if err := rows.Scan(&staff, &l.Body, &l.At); err != nil {
			http.Error(w, "Could not read", http.StatusInternalServerError)
			return
		}
		l.FromStaff = staff == 1
		lines = append(lines, l)
	}
	renderAdmin(w, http.StatusOK, "chat_thread", map[string]any{"L": lang, "ID": id, "Status": status,
		"Lines": lines, "Title": T(lang, "support.admin.chat") + " #" + strconv.FormatInt(id, 10)})
}

// chatReply adds a staff line to a chat. The visitor sees it on their next poll.
func (s *Service) chatReply(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	text := strings.TrimSpace(r.FormValue("body"))
	if text == "" || len(text) > chatMax {
		http.Error(w, "Reply is empty or too long", http.StatusUnprocessableEntity)
		return
	}
	ctx := r.Context()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO support_chat_lines (chat_id, from_staff, body)
		SELECT id, 1, ? FROM support_chats WHERE id = ? AND status = 'open'`, text, id)
	if err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.NotFound(w, r)
		return
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE support_chats SET last_at = datetime('now') WHERE id = ?`, id)
	http.Redirect(w, r, "/admin/support/chats/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// closeChat ends a chat. The visitor's next line opens a new one.
func (s *Service) closeChat(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE support_chats SET status = 'closed' WHERE id = ?`, id); err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/support", http.StatusSeeOther)
}
