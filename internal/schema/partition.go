// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
)

// Partition is one partition of a table, with the server's estimates of its size.
type Partition struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Rows        int64  `json:"rows"`
	DataLength  int64  `json:"dataLength"`
	IndexLength int64  `json:"indexLength"`
	Comment     string `json:"comment"`
}

// Partitioning is how a table is split; Method is empty for a table that is not partitioned.
type Partitioning struct {
	Method        string      `json:"method"`
	Expression    string      `json:"expression"`
	SubMethod     string      `json:"subMethod"`
	SubExpression string      `json:"subExpression"`
	Partitions    []Partition `json:"partitions"`
}

// Partitions reads a table's partitions; subpartitions are summed into their partition.
func Partitions(ctx context.Context, db *sql.DB, database, table string) (Partitioning, error) {
	out := Partitioning{Partitions: []Partition{}}
	rows, err := db.QueryContext(ctx, `SELECT PARTITION_NAME, PARTITION_METHOD, PARTITION_EXPRESSION, SUBPARTITION_METHOD, SUBPARTITION_EXPRESSION,
		PARTITION_DESCRIPTION, SUM(TABLE_ROWS), SUM(DATA_LENGTH), SUM(INDEX_LENGTH), MAX(PARTITION_COMMENT)
		FROM information_schema.PARTITIONS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND PARTITION_NAME IS NOT NULL
		GROUP BY PARTITION_NAME, PARTITION_ORDINAL_POSITION, PARTITION_METHOD, PARTITION_EXPRESSION, SUBPARTITION_METHOD, SUBPARTITION_EXPRESSION, PARTITION_DESCRIPTION
		ORDER BY PARTITION_ORDINAL_POSITION`, database, table)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Partition
		var method, expr, subMethod, subExpr, desc, comment sql.NullString
		var n, data, index sql.NullInt64
		if err := rows.Scan(&p.Name, &method, &expr, &subMethod, &subExpr, &desc, &n, &data, &index, &comment); err != nil {
			return out, err
		}
		out.Method, out.Expression, out.SubMethod, out.SubExpression = method.String, expr.String, subMethod.String, subExpr.String
		p.Description, p.Rows, p.DataLength, p.IndexLength, p.Comment = desc.String, n.Int64, data.Int64, index.Int64, comment.String
		out.Partitions = append(out.Partitions, p)
	}
	return out, rows.Err()
}
