// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"strconv"
	"strings"
)

var partitionOps = map[string]bool{"ANALYZE": true, "CHECK": true, "OPTIMIZE": true, "REPAIR": true, "REBUILD": true, "TRUNCATE": true, "DROP": true}

// PartitionOp renders ALTER TABLE ... <op> PARTITION for the named partitions of a table.
func PartitionOp(db, name, op string, partitions []string) (string, error) {
	o := strings.ToUpper(op)
	if !partitionOps[o] {
		return "", bad("unknown partition operation %q", op)
	}
	list, err := quotedNames("partition", partitions)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", bad("no partitions")
	}
	return "ALTER TABLE " + table(db, name) + " " + o + " PARTITION " + strings.Join(list, ", "), nil
}

// the most partitions a table may have on MySQL and MariaDB
const maxPartitions = 8192

// PartitionBy renders partitioning by HASH or KEY, the two kinds that need nothing but column names.
// KEY with no columns uses the primary key.
func PartitionBy(db, name, method string, columns []string, count int) (string, error) {
	m := strings.ToUpper(strings.Join(strings.Fields(method), " "))
	switch m {
	case "HASH", "LINEAR HASH":
		if len(columns) != 1 {
			return "", bad("HASH takes exactly one column")
		}
	case "KEY", "LINEAR KEY":
	default:
		return "", bad("unknown partitioning %q", method)
	}
	if count < 1 || count > maxPartitions {
		return "", bad("partitions must be between 1 and %d", maxPartitions)
	}
	list, err := quotedNames("column", columns)
	if err != nil {
		return "", err
	}
	return "ALTER TABLE " + table(db, name) + " PARTITION BY " + m + " (" + strings.Join(list, ", ") + ") PARTITIONS " + strconv.Itoa(count), nil
}

// RemovePartitioning keeps the rows and turns a partitioned table back into a plain one.
func RemovePartitioning(db, name string) (string, error) {
	if err := checkName("table", name); err != nil {
		return "", err
	}
	return "ALTER TABLE " + table(db, name) + " REMOVE PARTITIONING", nil
}

func quotedNames(kind string, names []string) ([]string, error) {
	out := make([]string, len(names))
	for i, n := range names {
		if err := checkName(kind, n); err != nil {
			return nil, err
		}
		out[i] = q(n)
	}
	return out, nil
}
