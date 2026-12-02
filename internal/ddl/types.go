// SPDX-License-Identifier: GPL-3.0-or-later

// Package ddl builds CREATE and ALTER statements from structured definitions, validating every part it inlines.
package ddl

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// ErrInvalid marks a definition that cannot be turned into safe DDL.
var ErrInvalid = errors.New("ddl: invalid definition")

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// baseTypes are the data types a column may have; anything else is refused.
var baseTypes = map[string]bool{
	"tinyint": true, "smallint": true, "mediumint": true, "int": true, "integer": true, "bigint": true,
	"decimal": true, "numeric": true, "float": true, "double": true, "real": true, "bit": true, "bool": true, "boolean": true,
	"char": true, "varchar": true, "binary": true, "varbinary": true,
	"tinytext": true, "text": true, "mediumtext": true, "longtext": true,
	"tinyblob": true, "blob": true, "mediumblob": true, "longblob": true,
	"enum": true, "set": true, "json": true,
	"date": true, "datetime": true, "timestamp": true, "time": true, "year": true,
	"geometry": true, "point": true, "linestring": true, "polygon": true, "multipoint": true,
	"multilinestring": true, "multipolygon": true, "geometrycollection": true, "geomcollection": true,
	"uuid": true, "inet4": true, "inet6": true,
}

var modifiers = map[string]bool{"unsigned": true, "signed": true, "zerofill": true}

// NormalizeType parses a column type such as "VARCHAR(255)", "decimal(10, 2) unsigned" or
// "enum('a','it”s')" and rebuilds it from its parts, so nothing but a valid type reaches the statement.
func NormalizeType(s string) (string, error) {
	p := &typeParser{s: strings.TrimSpace(s)}
	base := strings.ToLower(p.word())
	if base == "double" {
		// "double precision" is one type
		save := p.i
		if strings.EqualFold(p.word(), "precision") {
			base = "double precision"
		} else {
			p.i = save
		}
	}
	if base == "" {
		return "", bad("empty type")
	}
	if !baseTypes[strings.Fields(base)[0]] {
		return "", bad("unknown type %q", base)
	}
	var b strings.Builder
	b.WriteString(base)
	p.space()
	if p.peek() == '(' {
		p.i++
		var args []string
		isList := base == "enum" || base == "set"
		for {
			p.space()
			if isList {
				v, ok := p.quoted()
				if !ok {
					return "", bad("enum and set values must be quoted")
				}
				args = append(args, dialect.QuoteString(v))
			} else {
				n := p.number()
				if n == "" {
					return "", bad("type length must be a number")
				}
				args = append(args, n)
			}
			p.space()
			if p.peek() == ',' {
				p.i++
				continue
			}
			if p.peek() == ')' {
				p.i++
				break
			}
			return "", bad("unclosed type arguments")
		}
		if !isList && len(args) > 2 {
			return "", bad("too many type arguments")
		}
		if isList && len(args) == 0 {
			return "", bad("enum and set need values")
		}
		b.WriteString("(" + strings.Join(args, ",") + ")")
	} else if base == "enum" || base == "set" {
		return "", bad("enum and set need values")
	}
	for {
		p.space()
		w := strings.ToLower(p.word())
		if w == "" {
			break
		}
		if !modifiers[w] {
			return "", bad("unknown type modifier %q", w)
		}
		b.WriteString(" " + w)
	}
	if p.i != len(p.s) {
		return "", bad("unexpected text after the type")
	}
	return b.String(), nil
}

type typeParser struct {
	s string
	i int
}

func (p *typeParser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *typeParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n') {
		p.i++
	}
}

func (p *typeParser) word() string {
	p.space()
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' && p.i > start {
			p.i++
			continue
		}
		break
	}
	return p.s[start:p.i]
}

func (p *typeParser) number() string {
	start := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	n := p.s[start:p.i]
	if n == "" || len(n) > 10 {
		return ""
	}
	if _, err := strconv.Atoi(n); err != nil {
		return ""
	}
	return n
}

// quoted reads a single-quoted string with ” or backslash escapes and returns its value.
func (p *typeParser) quoted() (string, bool) {
	if p.peek() != '\'' {
		return "", false
	}
	p.i++
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '\\' && p.i+1 < len(p.s):
			b.WriteByte(p.s[p.i+1])
			p.i += 2
		case c == '\'' && p.i+1 < len(p.s) && p.s[p.i+1] == '\'':
			b.WriteByte('\'')
			p.i += 2
		case c == '\'':
			p.i++
			return b.String(), true
		default:
			b.WriteByte(c)
			p.i++
		}
	}
	return "", false
}

var plainName = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// checkWord validates engine, charset and collation names, which cannot be quoted as identifiers.
func checkWord(kind, v string) error {
	if !plainName.MatchString(v) {
		return bad("invalid %s %q", kind, v)
	}
	return nil
}

var nowRe = regexp.MustCompile(`(?i)^(current_timestamp|now|localtime|localtimestamp)(\(\d?\))?$`)
