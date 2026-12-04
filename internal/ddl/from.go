// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"regexp"
	"strings"

	"github.com/stefanpejcic/gavran/internal/schema"
)

var numberRe = regexp.MustCompile(`^-?\d+(\.\d+)?([eE][-+]?\d+)?$`)

// FromSchema turns an existing column into a definition, so editing starts from what is there.
// MySQL reports literal defaults bare and marks expressions DEFAULT_GENERATED; MariaDB quotes
// literals, writes NULL for a null default and leaves expressions bare.
func FromSchema(c schema.Column, mariadb bool) Column {
	out := Column{
		Name:          c.Name,
		Type:          c.Type,
		Nullable:      c.Nullable,
		AutoIncrement: c.AutoIncr,
		Collation:     c.Collation,
		Comment:       c.Comment,
	}
	extra := strings.ToLower(c.Extra)
	out.OnUpdateNow = strings.Contains(extra, "on update")
	if c.Generated {
		out.Generated = &Generated{Expression: c.Expression, Stored: strings.Contains(extra, "stored") || strings.Contains(extra, "persistent")}
		return out
	}
	if c.Default == nil {
		if c.Nullable && !mariadb {
			out.Default = &Default{Kind: "null"}
		}
		return out
	}
	d := *c.Default
	switch {
	case mariadb && d == "NULL":
		out.Default = &Default{Kind: "null"}
	case mariadb && strings.HasPrefix(d, "'") && strings.HasSuffix(d, "'") && len(d) >= 2:
		v := d[1 : len(d)-1]
		v = strings.ReplaceAll(v, "''", "'")
		v = strings.ReplaceAll(v, `\\`, `\`)
		out.Default = &Default{Kind: "value", Value: v}
	case mariadb && numberRe.MatchString(d):
		out.Default = &Default{Kind: "value", Value: d}
	case mariadb:
		out.Default = &Default{Kind: "expression", Value: d}
	case strings.Contains(extra, "default_generated"):
		out.Default = &Default{Kind: "expression", Value: d}
	default:
		out.Default = &Default{Kind: "value", Value: d}
	}
	return out
}

var pgLiteralRe = regexp.MustCompile(`^'((?:[^']|'')*)'(?:::[a-zA-Z_][\w ."\[\]()]*)?$`)
var pgNumberRe = regexp.MustCompile(`^\(?(-?\d+(\.\d+)?([eE][-+]?\d+)?)\)?(?:::[a-zA-Z_][\w ."\[\]()]*)?$`)

// FromPG turns a PostgreSQL column into a definition. Its default comes as an expression, such as
// 'x'::text or now(); quoted literals and numbers become values, the rest stays an expression.
// Serial columns keep their nextval default rather than becoming identity columns.
func FromPG(c schema.Column) Column {
	out := Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable, Collation: c.Collation, Comment: c.Comment}
	if c.Generated {
		out.Generated = &Generated{Expression: c.Expression, Stored: true}
		return out
	}
	if c.Extra == "identity" {
		out.AutoIncrement = true
		return out
	}
	if c.Default == nil {
		return out
	}
	d := *c.Default
	if m := pgLiteralRe.FindStringSubmatch(d); m != nil {
		out.Default = &Default{Kind: "value", Value: strings.ReplaceAll(m[1], "''", "'")}
	} else if m := pgNumberRe.FindStringSubmatch(d); m != nil {
		out.Default = &Default{Kind: "value", Value: m[1]}
	} else if strings.HasPrefix(strings.ToUpper(d), "NULL::") {
		out.Default = &Default{Kind: "null"}
	} else {
		out.Default = &Default{Kind: "expression", Value: d}
	}
	return out
}
