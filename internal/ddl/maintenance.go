// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import "strings"

var maintenanceOps = map[string]bool{"CHECK": true, "ANALYZE": true, "OPTIMIZE": true, "REPAIR": true}

// MaintenanceSQL renders CHECK, ANALYZE, OPTIMIZE or REPAIR TABLE for one or more tables of a database.
func MaintenanceSQL(db, op string, tables []string) (string, error) {
	o := strings.ToUpper(op)
	if !maintenanceOps[o] {
		return "", bad("unknown maintenance %q", op)
	}
	if len(tables) == 0 {
		return "", bad("no tables")
	}
	list := make([]string, len(tables))
	for i, t := range tables {
		if err := checkName("table", t); err != nil {
			return "", err
		}
		list[i] = table(db, t)
	}
	return o + " TABLE " + strings.Join(list, ", "), nil
}
