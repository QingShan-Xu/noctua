package service

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/mail"
	"testing"
)

func TestNativeAttachment(t *testing.T) {
	for _, n := range []int{1, 56, 57, 58, 2048} {
		payload := bytes.Repeat([]byte("a"), n)
		var buf bytes.Buffer
		if err := writeAttachment(&buf, "you@example.org", "reader@kindle.com", bytes.NewReader(payload)); err != nil {
			t.Fatal(err)
		}
		msg, err := mail.ReadMessage(&buf)
		if err != nil || msg.Header.Get("Content-Transfer-Encoding") != "base64" {
			t.Fatal(err)
		}
		data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, msg.Body))
		if err != nil || !bytes.Equal(data, payload) {
			t.Fatalf("attachment of size %d: %v", n, err)
		}
	}
}
