package util

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFetchReturnsBodyOnSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	body, err := Fetch(server.URL, 3, "", nil)
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if body != `{"ok":true}` {
		t.Fatalf("Fetch() body = %q", body)
	}
}

// 4xx 的响应体不能当成结果返回：以前它会被当作模板送去 JSON 解析，
// 用户只能看到 "invalid character 'A' looking for beginning of value"。
func TestFetchReportsHTTPStatusAndBodySnippet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("Automated scraping is not allowed.\n"))
	}))
	defer server.Close()

	body, err := Fetch(server.URL, 3, "", nil)
	if err == nil {
		t.Fatalf("Fetch() error = nil, want HTTP status error, body = %q", body)
	}
	for _, want := range []string{"403 Forbidden", "Automated scraping is not allowed.", server.URL} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Fetch() error = %q, want it to contain %q", err, want)
		}
	}
}

func TestFetchMarksEmptyErrorBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	_, err := Fetch(server.URL, 3, "", nil)
	if err == nil {
		t.Fatal("Fetch() error = nil, want HTTP status error")
	}
	if !strings.Contains(err.Error(), "(empty body)") {
		t.Fatalf("Fetch() error = %q, want empty body marker", err)
	}
}

func TestFetchTruncatesLongErrorBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(strings.Repeat("<html>", 5000)))
	}))
	defer server.Close()

	_, err := Fetch(server.URL, 3, "", nil)
	if err == nil {
		t.Fatal("Fetch() error = nil, want HTTP status error")
	}
	if !strings.Contains(err.Error(), "…") {
		t.Errorf("Fetch() error = %q, want truncated snippet", err)
	}
	if utf8.RuneCountInString(err.Error()) > bodySnippetLimit+200 {
		t.Fatalf("Fetch() error too long (%d runes)", utf8.RuneCountInString(err.Error()))
	}
}

// 报错会进终端、日志和 issue，URL 里的 token 必须打码。
func TestFetchRedactsTokenInError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("nope"))
	}))
	defer server.Close()

	_, err := Fetch(server.URL+"?token=super-secret-value", 3, "", nil)
	if err == nil {
		t.Fatal("Fetch() error = nil, want HTTP status error")
	}
	if strings.Contains(err.Error(), "super-secret-value") {
		t.Fatalf("Fetch() error leaks token: %q", err)
	}
	if !strings.Contains(err.Error(), "token=REDACTED") {
		t.Fatalf("Fetch() error = %q, want masked token parameter", err)
	}
}

func TestFetchSendsCustomHeadersAndUserAgent(t *testing.T) {
	var gotReferer, gotAuthorization, gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReferer = r.Header.Get("Referer")
		gotAuthorization = r.Header.Get("Authorization")
		gotUserAgent = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	header := HeaderFromMap(map[string]string{
		"Referer":       "https://git.example.com/owner/repo",
		"Authorization": "token abc123",
	})
	if _, err := Fetch(server.URL, 1, "v2rayN/7.25.3", header); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if gotReferer != "https://git.example.com/owner/repo" {
		t.Errorf("Referer = %q", gotReferer)
	}
	if gotAuthorization != "token abc123" {
		t.Errorf("Authorization = %q", gotAuthorization)
	}
	if gotUserAgent != "v2rayN/7.25.3" {
		t.Errorf("User-Agent = %q", gotUserAgent)
	}
}

func TestFetchWithoutRetryBudgetStillFetches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	body, err := Fetch(server.URL, 0, "", nil)
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if body != "ok" {
		t.Fatalf("Fetch() body = %q", body)
	}
}
