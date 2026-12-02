// SPDX-License-Identifier: GPL-3.0-or-later

package dialect

import (
	"regexp"
	"strconv"
	"strings"
)

// Flavor is the server family.
type Flavor string

// Supported flavors.
const (
	MySQL   Flavor = "mysql"
	MariaDB Flavor = "mariadb"
)

// Server describes the connected server; anything that differs between flavors asks it.
type Server struct {
	Flavor  Flavor `json:"flavor"`
	Version string `json:"version"`
	Major   int    `json:"major"`
	Minor   int    `json:"minor"`
	Patch   int    `json:"patch"`
}

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// ParseServer reads SELECT VERSION() and @@version_comment.
func ParseServer(version, comment string) Server {
	s := Server{Flavor: MySQL, Version: version}
	v := version
	if strings.Contains(strings.ToLower(version+" "+comment), "mariadb") {
		s.Flavor = MariaDB
		v = strings.TrimPrefix(v, "5.5.5-")
	}
	if m := versionRe.FindStringSubmatch(v); m != nil {
		s.Major, _ = strconv.Atoi(m[1])
		s.Minor, _ = strconv.Atoi(m[2])
		s.Patch, _ = strconv.Atoi(m[3])
	}
	return s
}

// AtLeast compares major.minor.
func (s Server) AtLeast(major, minor int) bool {
	return s.Major > major || s.Major == major && s.Minor >= minor
}

// Name is the product name for display.
func (s Server) Name() string {
	if s.Flavor == MariaDB {
		return "MariaDB"
	}
	return "MySQL"
}

// TimeoutVariable is the session variable that caps statement time.
func (s Server) TimeoutVariable() string {
	if s.Flavor == MariaDB {
		return "max_statement_time"
	}
	return "max_execution_time"
}

// HasStatsExpiry reports MySQL 8's cached information_schema statistics, which Gavran turns off per session.
func (s Server) HasStatsExpiry() bool {
	return s.Flavor == MySQL && s.AtLeast(8, 0)
}
