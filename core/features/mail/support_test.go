package mail

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanicms/vanicms/core/migrations"
	"github.com/vanicms/vanicms/core/shared/sqlitex"
)

// supportDB opens a migrated database with one active administrator, the owner.
func supportDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sqlitex.Open(filepath.Join(t.TempDir(), "support.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := sqlitex.Migrate(db, "core", migrations.FS, "."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (email, name, password_hash, role) VALUES ('owner@example.com', 'Lan', 'x', 'admin')`); err != nil {
		t.Fatal(err)
	}
	return db
}

type supportMail struct{ to, subject, body string }

func supportOutbox(t *testing.T, db *sql.DB) []supportMail {
	t.Helper()
	rows, err := db.Query(`SELECT to_addr, subject, body FROM mail_outbox ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []supportMail
	for rows.Next() {
		var r supportMail
		if err := rows.Scan(&r.to, &r.subject, &r.body); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestSupportNotifierMailsOwnerAboutContactMessage(t *testing.T) {
	db := supportDB(t)
	svc := New(db, "secret")
	SupportNotifier(db, svc)(context.Background(), map[string]any{"kind": "contact", "name": "Minh",
		"email": "minh@example.com", "phone": "0901234567", "excerpt": "Đơn của tôi chưa nhận được"})

	rows := supportOutbox(t, db)
	if len(rows) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(rows))
	}
	r := rows[0]
	if r.to != "owner@example.com" {
		t.Errorf("to = %q", r.to)
	}
	if !strings.Contains(r.subject, "Đơn của tôi chưa nhận được") {
		t.Errorf("subject = %q, want the excerpt", r.subject)
	}
	for _, want := range []string{"Minh", "minh@example.com", "0901234567", "Đơn của tôi chưa nhận được", "/admin/support"} {
		if !strings.Contains(r.body, want) {
			t.Errorf("body does not contain %q:\n%s", want, r.body)
		}
	}
}

func TestSupportNotifierChatHasNoSenderDetails(t *testing.T) {
	db := supportDB(t)
	svc := New(db, "secret")
	SupportNotifier(db, svc)(context.Background(), map[string]any{"kind": "chat", "name": "", "email": "",
		"phone": "", "excerpt": "Shop có giao Hà Nội không?"})

	rows := supportOutbox(t, db)
	if len(rows) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(rows))
	}
	if !strings.Contains(rows[0].body, "Name: -") || !strings.Contains(rows[0].body, "Email: -") {
		t.Errorf("empty details should show a dash:\n%s", rows[0].body)
	}
}

func TestSupportNotifierKeepsSubjectOnOneLine(t *testing.T) {
	db := supportDB(t)
	svc := New(db, "secret")
	long := "Dòng một\nDòng hai " + strings.Repeat("é", 300)
	SupportNotifier(db, svc)(context.Background(), map[string]any{"kind": "contact", "name": "Lan",
		"email": "lan@example.com", "excerpt": long})

	rows := supportOutbox(t, db)
	if len(rows) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(rows))
	}
	if strings.ContainsAny(rows[0].subject, "\r\n") {
		t.Errorf("subject has a line break: %q", rows[0].subject)
	}
	if n := len([]rune(rows[0].subject)); n > 120 {
		t.Errorf("subject is %d runes, want a short excerpt", n)
	}
}

func TestSupportNotifierWithoutAdministratorSendsNothing(t *testing.T) {
	db := supportDB(t)
	if _, err := db.Exec(`UPDATE users SET disabled = 1`); err != nil {
		t.Fatal(err)
	}
	SupportNotifier(db, New(db, "secret"))(context.Background(), map[string]any{"kind": "chat", "excerpt": "Hello"})
	if rows := supportOutbox(t, db); len(rows) != 0 {
		t.Fatalf("outbox has %d messages, want none", len(rows))
	}
}
