package service

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

// The native desktop client still passes its original settings by value.
// An unnamed struct keeps this local-only API source compatible without
// importing the legacy catalog or forwarding a mail password to a plugin.
type mailSettings = struct {
	To           string `json:"to"`
	From         string `json:"from"`
	SMTPHost     string `json:"smtp_host"`
	SMTPPort     int    `json:"smtp_port"`
	SMTPSecurity string `json:"smtp_security,omitempty"`
}

func (a *App) SendToKindle(ctx context.Context, id string, cfg mailSettings, password string) error {
	mode := strings.ToLower(strings.TrimSpace(cfg.SMTPSecurity))
	if mode == "" {
		mode = "starttls"
		if cfg.SMTPPort == 465 {
			mode = "tls"
		}
	}
	if mode != "tls" && mode != "starttls" || cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 || cfg.SMTPHost == "" || strings.TrimSpace(password) == "" {
		return errors.New("invalid mail settings")
	}
	for _, addr := range []string{cfg.From, cfg.To} {
		parsed, err := mail.ParseAddress(addr)
		if err != nil || parsed.Address != addr || strings.ContainsAny(addr, "\r\n") {
			return errors.New("invalid mail address")
		}
	}
	b, err := a.ConvertToEPUB(ctx, id)
	if err != nil {
		return err
	}
	file, err := a.BookFile(b.ID, "epub")
	if err != nil {
		return err
	}
	in, err := os.Open(file.LocalPath)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	host := strings.ToLower(cfg.SMTPHost)
	gmail := host == "smtp.gmail.com" || host == "smtp.googlemail.com"
	if info.Size() > 200<<20 || gmail && (info.Size()+56)/57*78+2048 > 25<<20 {
		return errors.New("attachment too large")
	}
	dial := net.Dialer{Timeout: 30 * time.Second}
	conn, err := dial.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(cfg.SMTPPort)))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err = conn.SetDeadline(time.Now().Add(2 * time.Minute)); err != nil {
		return err
	}
	config := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	var transport net.Conn = conn
	if mode == "tls" {
		transport = tls.Client(conn, config)
	}
	c, err := smtp.NewClient(transport, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if mode == "starttls" {
		if err = c.StartTLS(config); err != nil {
			return err
		}
	}
	if err = c.Auth(smtp.PlainAuth("", cfg.From, password, host)); err != nil {
		return err
	}
	if err = c.Mail(cfg.From); err != nil {
		return err
	}
	if err = c.Rcpt(cfg.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if err = writeAttachment(w, cfg.From, cfg.To, in); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func writeAttachment(dst io.Writer, from, to string, src io.Reader) error {
	w := bufio.NewWriter(dst)
	fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: Send to Kindle\r\nMIME-Version: 1.0\r\n", from, to, time.Now().Format(time.RFC1123Z))
	fmt.Fprint(w, "Content-Type: application/epub+zip; name=book.epub\r\nContent-Disposition: attachment; filename=book.epub\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	var raw [57]byte
	var line [76]byte
	for {
		n, err := io.ReadFull(src, raw[:])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return err
		}
		if n > 0 {
			base64.StdEncoding.Encode(line[:], raw[:n])
			if _, e := w.Write(line[:base64.StdEncoding.EncodedLen(n)]); e != nil {
				return e
			}
			w.WriteString("\r\n")
		}
		if err != nil {
			return w.Flush()
		}
	}
}
