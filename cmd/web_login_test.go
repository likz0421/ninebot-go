package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ninecli/internal/api"
	"ninecli/internal/config"
)

func TestWebLoginKeepsGoAndLegacyCredentials(t *testing.T) {
	cases := []struct {
		name     string
		login    http.HandlerFunc
		body     string
		passport string
	}{
		{"password", handleWebLogin, `{"user":"test-account","pass":"test-password"}`, "/v6/user/login"},
		{"sms", handleWebLoginCode, `{"phone":"test-account","code":"123456"}`, "/v6/user/phoneCodeLogin"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("NINEBOT_CONFIG_DIR", dir)
			api.SetCaptureDir(dir)
			t.Cleanup(func() { api.SetCaptureDir("") })

			businessUIDHeader := make(chan string, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case tc.passport:
					_, _ = w.Write([]byte(`{"resultCode":"90000","data":{"access_token":"test-token","refresh_token":"test-refresh","uuid":"test-uuid","expires_in":3600}}`))
				case "/user/user/login":
					businessUIDHeader <- r.Header.Get("Uid")
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					http.NotFound(w, r)
				}
			}))
			defer upstream.Close()

			oldPassportBase, oldBizHost := flagPassportBase, flagBizHost
			t.Cleanup(func() { flagPassportBase, flagBizHost = oldPassportBase, oldBizHost })
			flagPassportBase, flagBizHost = upstream.URL, upstream.URL

			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			res := httptest.NewRecorder()
			tc.login.ServeHTTP(res, req)
			if res.Code != http.StatusOK || res.Body.String() != "{\"ok\":true}\n" {
				t.Fatalf("login failed: %d %s", res.Code, res.Body)
			}
			select {
			case uid := <-businessUIDHeader:
				if uid != "" {
					t.Fatal("business login sent a UID header")
				}
			default:
				t.Fatal("business login request was skipped")
			}

			tokens, err := config.Dir(dir).LoadTokens()
			if err != nil {
				t.Fatal(err)
			}
			if tokens == nil || tokens.UID != "test-uuid" || tokens.AccessToken != "test-token" ||
				tokens.LoginType != tc.name || tokens.ExpiresAt == 0 {
				t.Fatal("saved Go credentials did not retain the login metadata")
			}
			raw, err := os.ReadFile(filepath.Join(dir, "tokens.json"))
			if err != nil {
				t.Fatal(err)
			}
			var legacy origTokens
			if err := json.Unmarshal(raw, &legacy); err != nil {
				t.Fatal(err)
			}
			if legacy.UUID != "test-uuid" || legacy.AccessTokenValidity == "" {
				t.Fatal("saved credentials did not retain the legacy fields")
			}

			capture, err := os.ReadFile(filepath.Join(dir, "capture.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			var exchange struct {
				InnerPlain string `json:"inner_plain"`
			}
			lines := bytes.Split(bytes.TrimSpace(capture), []byte("\n"))
			if err := json.Unmarshal(lines[len(lines)-1], &exchange); err != nil {
				t.Fatal(err)
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(exchange.InnerPlain), &payload); err != nil {
				t.Fatal(err)
			}
			if payload["uuid"] != "test-uuid" || payload["token"] != "test-token" ||
				payload["refresh_token"] != "test-refresh" || payload["region"] != "bj" ||
				payload["uid"] != nil {
				t.Fatal("business login payload did not match the expected fields")
			}
		})
	}
}
