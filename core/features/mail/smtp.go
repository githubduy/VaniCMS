package mail

import (
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// errNotConfigured is the reason a message waits while the owner has not set up the mail server.
var errNotConfigured = errors.New("the mail server is not set up")

// send delivers one message through the owner's mail server. It makes one attempt; the worker retries.
func send(st Settings, to, subject, body string) error {
	addr := net.JoinHostPort(st.Host, strconv.Itoa(st.Port))
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	tlsConf := &tls.Config{ServerName: st.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	var err error
	if st.Security == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConf)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, st.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if st.Security == "starttls" {
		if err := c.StartTLS(tlsConf); err != nil {
			return err
		}
	}
	if st.User != "" {
		// net/smtp refuses to send the password over a connection that is not encrypted, except to localhost.
		if err := c.Auth(smtp.PlainAuth("", st.User, st.Password, st.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(st.FromEmail); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(message(st, to, subject, body)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = c.Quit() // the server has accepted the message; a failed goodbye does not make it unsent
	return nil
}

// message builds the text of one message: headers, a blank line, then the body with CRLF line ends.
func message(st Settings, to, subject, body string) []byte {
	from := st.FromEmail
	if st.FromName != "" {
		from = (&netmail.Address{Name: st.FromName, Address: st.FromEmail}).String()
	}
	subject = strings.ReplaceAll(subject, "\n", " ")
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%d@vanicms>\r\n",
		from, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z), time.Now().UnixNano())
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n"))
	return []byte(b.String())
}
