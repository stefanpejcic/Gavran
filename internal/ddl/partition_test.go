// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import "testing"

func TestPartitionOp(t *testing.T) {
	for _, tc := range []struct {
		op    string
		names []string
		want  string
		err   bool
	}{
		{"analyze", []string{"p0", "p`1"}, "ALTER TABLE `d`.`t` ANALYZE PARTITION `p0`, `p``1`", false},
		{"TRUNCATE", []string{"p0"}, "ALTER TABLE `d`.`t` TRUNCATE PARTITION `p0`", false},
		{"rebuild", []string{"p0"}, "ALTER TABLE `d`.`t` REBUILD PARTITION `p0`", false},
		{"drop", []string{"p0"}, "ALTER TABLE `d`.`t` DROP PARTITION `p0`", false},
		{"coalesce", []string{"p0"}, "", true},
		{"check", nil, "", true},
		{"check", []string{""}, "", true},
	} {
		got, err := PartitionOp("d", "t", tc.op, tc.names)
		if (err != nil) != tc.err || got != tc.want {
			t.Errorf("%s %v: %q %v", tc.op, tc.names, got, err)
		}
	}
}

func TestPartitionBy(t *testing.T) {
	for _, tc := range []struct {
		method string
		cols   []string
		count  int
		want   string
		err    bool
	}{
		{"HASH", []string{"id"}, 4, "ALTER TABLE `d`.`t` PARTITION BY HASH (`id`) PARTITIONS 4", false},
		{"linear key", []string{"a", "b`c"}, 2, "ALTER TABLE `d`.`t` PARTITION BY LINEAR KEY (`a`, `b``c`) PARTITIONS 2", false},
		{"KEY", nil, 3, "ALTER TABLE `d`.`t` PARTITION BY KEY () PARTITIONS 3", false},
		{"HASH", []string{"a", "b"}, 2, "", true},
		{"HASH", nil, 2, "", true},
		{"RANGE", []string{"id"}, 2, "", true},
		{"KEY", []string{"id"}, 0, "", true},
		{"KEY", []string{"id"}, 8193, "", true},
	} {
		got, err := PartitionBy("d", "t", tc.method, tc.cols, tc.count)
		if (err != nil) != tc.err || got != tc.want {
			t.Errorf("%s %v %d: %q %v", tc.method, tc.cols, tc.count, got, err)
		}
	}
	if got, _ := RemovePartitioning("d", "t"); got != "ALTER TABLE `d`.`t` REMOVE PARTITIONING" {
		t.Errorf("remove: %q", got)
	}
}
