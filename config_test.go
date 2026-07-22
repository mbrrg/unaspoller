package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvString(t *testing.T) {
	tests := []struct {
		name     string
		flagSet  bool
		flagVal  string
		envVal   string
		expected string
	}{
		{"env used when flag unset", false, "default", "fromenv", "fromenv"},
		{"flag wins when explicitly set", true, "fromflag", "fromenv", "fromflag"},
		{"empty env keeps flag value", false, "default", "", "default"},
		{"flag set and empty env keeps flag", true, "fromflag", "", "fromflag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, envString(tt.flagSet, tt.flagVal, tt.envVal))
		})
	}
}

func TestEnvBool(t *testing.T) {
	tests := []struct {
		name     string
		flagSet  bool
		flagVal  bool
		envVal   string
		expected bool
		wantErr  bool
	}{
		{"env used when flag unset", false, true, "false", false, false},
		{"flag wins when explicitly set", true, false, "true", false, false},
		{"empty env keeps flag value", false, true, "", true, false},
		{"numeric env parses", false, false, "1", true, false},
		{"invalid env keeps flag value and errors", false, true, "nope", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := envBool(tt.flagSet, tt.flagVal, tt.envVal)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.expected, got)
		})
	}
}
