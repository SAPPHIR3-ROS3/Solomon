package vaultsvc

import "time"

var ManifestAllowsForTest = manifestAllows
var SensitiveForTest = sensitive

// SetClockForTest replaces the clock used for authorization windows.
func SetClockForTest(service *Service, now func() time.Time) { service.now = now }
