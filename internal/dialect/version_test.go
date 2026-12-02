// SPDX-License-Identifier: GPL-3.0-or-later

package dialect

import "testing"

func TestParseServer(t *testing.T) {
	cases := []struct {
		version, comment string
		flavor           Flavor
		major, minor     int
	}{
		{"8.0.40", "MySQL Community Server - GPL", MySQL, 8, 0},
		{"8.4.3", "MySQL Community Server - GPL", MySQL, 8, 4},
		{"10.11.10-MariaDB-ubu2204", "mariadb.org binary distribution", MariaDB, 10, 11},
		{"11.4.4-MariaDB-log", "MariaDB Server", MariaDB, 11, 4},
		// old replication-compatible prefix some MariaDB builds report
		{"5.5.5-10.6.12-MariaDB", "", MariaDB, 10, 6},
		{"8.0.35-27", "Percona Server (GPL), Release 27", MySQL, 8, 0},
		{"garbage", "", MySQL, 0, 0},
	}
	for _, tc := range cases {
		s := ParseServer(tc.version, tc.comment)
		if s.Flavor != tc.flavor || s.Major != tc.major || s.Minor != tc.minor {
			t.Errorf("%q: %+v", tc.version, s)
		}
	}
}

func TestServerFeatures(t *testing.T) {
	my80 := ParseServer("8.0.40", "")
	my57 := ParseServer("5.7.44", "")
	ma := ParseServer("11.4.4-MariaDB", "")
	if !my80.AtLeast(8, 0) || my57.AtLeast(8, 0) || !ma.AtLeast(10, 11) {
		t.Error("AtLeast")
	}
	if my80.TimeoutVariable() != "max_execution_time" || ma.TimeoutVariable() != "max_statement_time" {
		t.Error("timeout variable")
	}
	if !my80.HasStatsExpiry() || my57.HasStatsExpiry() || ma.HasStatsExpiry() {
		t.Error("stats expiry")
	}
	if my80.Name() != "MySQL" || ma.Name() != "MariaDB" {
		t.Error("name")
	}
}
