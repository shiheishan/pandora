package app

import "testing"

func TestReportGeoDBsAllowsMissingGeoIP(t *testing.T) {
	if got := (reportGeoDBs{}).GeoDBVersions(); len(got) != 0 {
		t.Fatalf("GeoDBVersions() = %v, want an empty list", got)
	}
}
