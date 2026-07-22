package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/op/go-logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStrictValidateGating verifies that strict validation only runs (and logs)
// when it is enabled, and is skipped by default.
func TestStrictValidateGating(t *testing.T) {
	// A storage response whose disk RPM is not in the expected list, so strict
	// validation would flag it when enabled.
	storageJSON := `{"pools":[],"cacheSlots":[],"disks":[{"type":"HDD","state":"optimal","rpm":9999,"sata":"","ata":"","nvmeVersion":"","sectorFormat":"","temperature":0,"healthScore":0}]}`

	mux := http.NewServeMux()
	mux.HandleFunc("/proxy/drive/api/v2/storage", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(storageJSON))
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()

	u, _ := newTestMetricsUNAS(t)
	u.baseURL = server.URL
	u.c.nos429retries = 3 // this helper's config leaves it at 0 (no attempts)
	require.NoError(t, u.registerAPIDefs())

	// Capture log output into a buffer.
	var buf bytes.Buffer
	logging.SetBackend(logging.NewLogBackend(&buf, "", 0))
	logging.SetLevel(logging.DEBUG, "")

	// Disabled (the default): strict validation must not run.
	u.c.optStrictValidate = false
	buf.Reset()
	require.NoError(t, u.doDriveAPIDef("/proxy/drive/api/v2/storage"))
	assert.NotContains(t, buf.String(), "strict validation", "strict validation should be skipped when disabled")

	// Enabled: strict validation runs and flags the unexpected RPM.
	u.c.optStrictValidate = true
	buf.Reset()
	require.NoError(t, u.doDriveAPIDef("/proxy/drive/api/v2/storage"))
	assert.Contains(t, buf.String(), "strict validation", "strict validation should run when enabled")
}
