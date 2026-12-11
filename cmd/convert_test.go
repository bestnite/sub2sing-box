package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigMergesPluralKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub2sing-box.json")
	content := `{
		"subscriptions": ["https://example.com/sub"],
		"proxies": ["vless://00000000-0000-0000-0000-000000000000@example.com:443"],
		"output": "config.json"
	}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	origConfig, origSubscriptions, origProxies, origOutput := config, subscriptions, proxies, output
	defer func() {
		config, subscriptions, proxies, output = origConfig, origSubscriptions, origProxies, origOutput
	}()

	config, subscriptions, proxies, output = path, nil, nil, ""
	if err := loadConfig(); err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}

	if len(subscriptions) != 1 {
		t.Fatalf("subscriptions = %v, want one entry", subscriptions)
	}
	if len(proxies) != 1 {
		t.Fatalf("proxies = %v, want one entry", proxies)
	}
	if output != "config.json" {
		t.Fatalf("output = %q, want %q", output, "config.json")
	}
}

func TestLoadConfigFailsOnUnknownKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub2sing-box.json")
	content := `{"subscription": ["https://example.com/sub"]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	origConfig, origSubscriptions := config, subscriptions
	defer func() {
		config, subscriptions = origConfig, origSubscriptions
	}()

	config, subscriptions = path, nil
	if err := loadConfig(); err == nil {
		t.Fatal("loadConfig() error = nil, want unknown field error")
	}
	if len(subscriptions) != 0 {
		t.Fatalf("subscriptions = %v, want empty on error", subscriptions)
	}
}

func TestLoadConfigMergesHeaders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub2sing-box.json")
	content := `{
		"template": "https://example.com/template.json",
		"headers": { "Referer": "https://example.com/owner/repo" }
	}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	origConfig, origHeaders := config, headers
	defer func() {
		config, headers = origConfig, origHeaders
	}()

	config, headers = path, make(map[string]string)
	if err := loadConfig(); err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if got := headers["Referer"]; got != "https://example.com/owner/repo" {
		t.Fatalf("headers = %v, want Referer from config", headers)
	}
}

func TestParseHeaderFlags(t *testing.T) {
	got, err := parseHeaderFlags([]string{
		"Referer: https://git.example.com/owner/repo",
		"Authorization: token abc:def",
	})
	if err != nil {
		t.Fatalf("parseHeaderFlags() error = %v", err)
	}
	if got["Referer"] != "https://git.example.com/owner/repo" {
		t.Errorf("Referer = %q", got["Referer"])
	}
	// 值里可以继续带冒号：Cookie、Authorization 都会带。
	if got["Authorization"] != "token abc:def" {
		t.Errorf("Authorization = %q", got["Authorization"])
	}

	for _, invalid := range [][]string{{"no-colon"}, {": value"}} {
		if _, err := parseHeaderFlags(invalid); err == nil {
			t.Errorf("parseHeaderFlags(%v) error = nil, want error", invalid)
		}
	}
}

func TestMergeHeaderMapsPrefersFlagValue(t *testing.T) {
	merged := mergeHeaderMaps(
		map[string]string{"Referer": "config", "X-From-Config": "1"},
		map[string]string{"Referer": "flag"},
	)
	if merged["Referer"] != "flag" {
		t.Errorf("Referer = %q, want flag value", merged["Referer"])
	}
	if merged["X-From-Config"] != "1" {
		t.Errorf("config header dropped: %v", merged)
	}
}
