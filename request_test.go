package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestUNAS(t *testing.T, serverURL string) *UNAS {
	t.Helper()
	conf := &config{
		optVerifySSL:  false,
		nos429retries: 3,
	}
	setupLogging(conf)
	u := NewUNAS("127.0.0.1", conf)
	u.baseURL = serverURL
	u.SetUsername("user")
	// A deliberately awkward password to exercise JSON escaping.
	u.SetPassword(`p"a\ss`)
	return u
}

// TestReloginDoesNotDuplicateCookies exercises the 401 -> relogin -> retry path
// and asserts that the retried request carries exactly one (fresh) session
// cookie rather than accumulating stale duplicates from the cookie jar.
func TestReloginDoesNotDuplicateCookies(t *testing.T) {
	var loginBodies []string
	var getCookieHeaders []string
	loginCount := 0
	getCount := 0

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		loginBodies = append(loginBodies, string(b))
		loginCount++
		http.SetCookie(w, &http.Cookie{Name: "TOKEN", Value: fmt.Sprintf("tok%d", loginCount), Path: "/"})
		w.Header().Set("x-csrf-token", "csrf")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/proxy/test", func(w http.ResponseWriter, r *http.Request) {
		getCount++
		getCookieHeaders = append(getCookieHeaders, r.Header.Get("Cookie"))
		if getCount == 1 {
			// Simulate an expired session token on the first attempt.
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	server := httptest.NewTLSServer(mux)
	defer server.Close()

	u := newTestUNAS(t, server.URL)

	require.NoError(t, u.LoginUNAS())
	body, err := u.doGetRequest("/proxy/test")
	require.NoError(t, err)
	assert.JSONEq(t, `{"ok":true}`, string(body))

	// The login body must be valid JSON with the exact password preserved.
	require.NotEmpty(t, loginBodies)
	var lp struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	require.NoError(t, json.Unmarshal([]byte(loginBodies[0]), &lp))
	assert.Equal(t, "user", lp.Username)
	assert.Equal(t, `p"a\ss`, lp.Password)

	// Two GETs are expected: the first (401) and the retry after relogin.
	require.Len(t, getCookieHeaders, 2)
	retry := getCookieHeaders[1]
	assert.Equal(t, 1, strings.Count(retry, "TOKEN="), "retry cookie header should carry one token: %q", retry)
	assert.Contains(t, retry, "TOKEN=tok2")
	assert.NotContains(t, retry, "tok1")
}
