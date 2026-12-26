package externals

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestKirimEmailClientSend(t *testing.T) {
	status, body := http.StatusAccepted, `{"success":true,"message":"queued","messages":[{"to":"a@example.com","message_guid":"x"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, token, _ := r.BasicAuth()
		if r.Method != http.MethodPost || r.URL.Path != "/api/domains/lestari.example/message" || username != "user" || token != "secret" {
			t.Errorf("%s %s as %s", r.Method, r.URL.Path, username)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		for name, want := range map[string]string{"from": "noreply@lestari.example", "from_name": "Lestari", "to": "a@example.com", "subject": "Kode", "text": "Kode Anda: 123456"} {
			if got := r.FormValue(name); got != want {
				t.Errorf("%s: %q, want %q", name, got, want)
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	client := NewKirimEmailClient(server.URL+"/", "user", "secret", "lestari.example", "noreply@lestari.example", "Lestari", time.Second)
	send := func() error { return client.Send(t.Context(), "email", "a@example.com", "Kode", "Kode Anda: 123456") }
	if err := send(); err != nil {
		t.Fatal(err)
	}
	for _, answer := range []struct {
		status int
		body   string
		want   string
	}{
		{401, `{"error":"Invalid credentials"}`, "Invalid credentials"},
		{403, `{"success":false,"error":{"code":"forbidden","message":"No access"}}`, "No access"},
		{422, `{"success":false,"message":"Validation error","errors":{"to":["bad"]}}`, "bad"},
		{429, `{"success":false,"message":"Too many requests"}`, "429"},
		{502, `<html>`, "502"},
		{200, `{"success":false,"message":"no"}`, "no"},
	} {
		status, body = answer.status, answer.body
		err := send()
		if !errors.Is(err, ErrKirimEmail) || !strings.Contains(err.Error(), answer.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%d: %v", answer.status, err)
		}
	}
	if err := client.Send(t.Context(), "whatsapp", "+62", "", "x"); !errors.Is(err, ErrKirimEmail) {
		t.Errorf("whatsapp: %v", err)
	}
	server.Close()
	if err := send(); !errors.Is(err, ErrKirimEmail) || strings.Contains(err.Error(), "secret") {
		t.Errorf("server down: %v", err)
	}
}
