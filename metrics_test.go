package main

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestMetricsUNAS(t *testing.T) (*UNAS, *prometheus.Registry) {
	t.Helper()
	conf := &config{flagMetricPrefix: "unas"}
	setupLogging(conf)
	u := NewUNAS("127.0.0.1", conf)
	reg := prometheus.NewRegistry()
	u.m = u.newMetrics(reg)
	return u, reg
}

// metricFamilyNames returns the names of all exposed metric families.
func metricFamilyNames(t *testing.T, reg *prometheus.Registry) []string {
	t.Helper()
	mfs, err := reg.Gather()
	require.NoError(t, err)
	names := make([]string, 0, len(mfs))
	for _, mf := range mfs {
		names = append(names, mf.GetName())
	}
	return names
}

// driveUsageSeries returns the exposed unas_drive_usage series keyed by their
// "label=value," signature.
func driveUsageSeries(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	mfs, err := reg.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, mf := range mfs {
		if mf.GetName() != "unas_drive_usage" {
			continue
		}
		for _, m := range mf.GetMetric() {
			key := ""
			for _, lp := range m.GetLabel() {
				key += lp.GetName() + "=" + lp.GetValue() + ","
			}
			out[key] = m.GetGauge().GetValue()
		}
	}
	return out
}

// TestDriveMetricsResetRemovesStaleSeries verifies both that the per-drive
// usage metric is exposed under the corrected name (unas_drive_usage) and that
// resetting each poll drops series for drives that no longer exist.
func TestDriveMetricsResetRemovesStaleSeries(t *testing.T) {
	u, reg := newTestMetricsUNAS(t)

	// First poll: two drives.
	require.NoError(t, u.driveAPIV2DrivesMetrics(DriveApiV2Drives{
		Drives: []DriveApiV2DrivesDrive{
			{Name: "misc", StoragePoolId: "pool1", Type: "shared", Usage: 100, Quota: -1},
			{Name: "vm", StoragePoolId: "pool1", Type: "shared", Usage: 200, Quota: -1},
		},
	}))
	assert.Len(t, driveUsageSeries(t, reg), 2)

	// Second poll: the "vm" drive has been removed.
	require.NoError(t, u.driveAPIV2DrivesMetrics(DriveApiV2Drives{
		Drives: []DriveApiV2DrivesDrive{
			{Name: "misc", StoragePoolId: "pool1", Type: "shared", Usage: 150, Quota: -1},
		},
	}))

	// Only the surviving drive should remain, with its fresh value; the removed
	// drive must not linger at 200.
	series := driveUsageSeries(t, reg)
	assert.Len(t, series, 1)
	assert.Equal(t, 150.0, series["name=misc,poolId=pool1,"])

	// The metric must be exposed under the corrected name only.
	names := metricFamilyNames(t, reg)
	assert.Contains(t, names, "unas_drive_usage")
	assert.NotContains(t, names, "unas_drive_size")
}
