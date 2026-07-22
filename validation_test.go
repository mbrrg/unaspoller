package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestStrictValidationAcceptsObservedValues ensures values seen on real UNAS
// hardware (5400rpm disks reporting SATA 3.3 / ACS-4, and "personal" drives
// with an empty role) pass strict validation instead of logging an error on
// every poll.
func TestStrictValidationAcceptsObservedValues(t *testing.T) {
	u, _ := newTestMetricsUNAS(t)

	storage := DriveApiV2Storage{
		Disks: []DriveApiV2Disk{{
			Type:         "HDD",
			State:        "optimal",
			RPM:          5400,
			Sata:         "SATA 3.3",
			Ata:          "ACS-4",
			SectorFormat: "512E",
			Temperature:  40,
			HealthScore:  5,
		}},
	}
	assert.NoError(t, u.driveAPIV2StorageValidateStrict(storage))

	drives := DriveApiV2Drives{
		Drives: []DriveApiV2DrivesDrive{{
			Type:        "personal",
			Status:      "active",
			Role:        "",
			Protections: DriveApiV2DrivesDriveProtection{EncryptionStatus: "unencrypted"},
		}},
	}
	assert.NoError(t, u.driveAPIV2DrivesValidateStrict(drives))
}
