package oneonefivecookie

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFormatCookieOutputs(t *testing.T) {
	cookie := Cookie{UID: "uid", CID: "cid", SEID: "seid", KID: "kid"}
	if got, want := FormatCookieText(cookie), "UID=uid; CID=cid; SEID=seid; KID=kid"; got != want {
		t.Fatalf("FormatCookieText() = %q, want %q", got, want)
	}
	entries := FormatCookieJSON(cookie)
	if len(entries) != 4 || entries[0].Name != "UID" || entries[3].Name != "KID" {
		t.Fatalf("FormatCookieJSON() = %#v", entries)
	}
}

func TestAppCompatibilityMapping(t *testing.T) {
	for _, app := range []string{"web", "alipaymini", "qandroid", "windows", "mac", "linux"} {
		if !IsValidApp(app) {
			t.Fatalf("expected %q to be valid", app)
		}
	}
	for _, app := range []string{"windows", "mac", "linux"} {
		if got := loginAppSpecFor(app).App; got != "web" {
			t.Fatalf("loginAppSpecFor(%q) = %q, want web", app, got)
		}
	}
}

func TestServiceCompletesQRCodeFlow(t *testing.T) {
	var statusCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/1.0/web/1.0/token/":
			_, _ = w.Write([]byte(`{"state":true,"code":0,"data":{"uid":"remote-uid","time":123,"sign":"remote-sign"}}`))
		case "/api/1.0/mac/1.0/qrcode":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("png"))
		case "/get/status/":
			status := 0
			if statusCalls.Add(1) > 1 {
				status = 2
			}
			_, _ = w.Write([]byte(`{"state":true,"code":0,"data":{"status":` + string(rune('0'+status)) + `}}`))
		case "/app/1.0/web/1.0/login/qrcode/":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if r.FormValue("account") != "remote-uid" || r.FormValue("app") != "web" {
				t.Fatalf("login form = %#v", r.Form)
			}
			_, _ = w.Write([]byte(`{"state":true,"code":0,"data":{"cookie":{"UID":"u","CID":"c","SEID":"s","KID":"k"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service, err := NewService(Config{
		PassportAPIBaseURL: server.URL,
		QRCodeAPIBaseURL:   server.URL,
		RequestTimeout:     time.Second,
		PollInterval:       5 * time.Millisecond,
		SessionTimeout:     time.Second,
		SessionRetention:   time.Second,
		HTTPClient:         server.Client(),
		ProxyHTTPClient:    server.Client(),
		LoginHTTPClient:    server.Client(),
	})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	defer service.CancelAll()

	session, err := service.CreateSession(context.Background(), "windows")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	if !strings.HasPrefix(session.QRCodePNGDataURL, "data:image/png;base64,") {
		t.Fatalf("qrcode data URL = %q", session.QRCodePNGDataURL)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		current, ok := service.GetSession(session.ID)
		if ok && current.Status == sessionStatusAuthorized {
			if current.CookieText != "UID=u; CID=c; SEID=s; KID=k" || len(current.CookieJSON) != 4 {
				t.Fatalf("authorized cookie output = %#v", current)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("session did not become authorized")
}
