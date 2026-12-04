// SPDX-License-Identifier: GPL-3.0-or-later

package query

import (
	"regexp"
	"strings"
)

// SplitPG splits SQL typed for PostgreSQL into statements. It knows its quoting: standard strings where a backslash
// is just a character, E” strings where it escapes, "quoted names", dollar quoting such as $$ ... $$ or
// $body$ ... $body$ around function bodies, -- comments and /* */ comments that nest. # starts no comment.
func SplitPG(sql string) []Statement {
	var out []Statement
	line, start := 1, 0
	begin := 0
	content := false
	i := 0
	flush := func(end int) {
		if content {
			out = append(out, Statement{SQL: strings.TrimSpace(sql[begin:end]), Line: start})
		}
		content = false
	}
	mark := func() {
		if !content {
			content, start = true, line
		}
	}
	count := func(s string) { line += strings.Count(s, "\n") }
	for i < len(sql) {
		c := sql[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == '-' && strings.HasPrefix(sql[i:], "--"):
			end := strings.IndexByte(sql[i:], '\n')
			if end < 0 {
				end = len(sql) - i
			}
			i += end
		case c == '/' && strings.HasPrefix(sql[i:], "/*"):
			// a comment alone is no statement; inside one it stays in the text
			depth, j := 1, i+2
			for j < len(sql) && depth > 0 {
				switch {
				case strings.HasPrefix(sql[j:], "/*"):
					depth++
					j += 2
				case strings.HasPrefix(sql[j:], "*/"):
					depth--
					j += 2
				default:
					j++
				}
			}
			count(sql[i:j])
			i = j
		case c == '\'':
			mark()
			// E'...' lets a backslash escape the next character
			escapes := i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i < 2 || !isIdentChar(sql[i-2]))
			j := i + 1
			for j < len(sql) {
				if escapes && sql[j] == '\\' {
					j += 2
					continue
				}
				if sql[j] == '\'' {
					if j+1 < len(sql) && sql[j+1] == '\'' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			j = min(j+1, len(sql))
			count(sql[i:j])
			i = j
		case c == '"':
			mark()
			j := i + 1
			for j < len(sql) {
				if sql[j] == '"' {
					if j+1 < len(sql) && sql[j+1] == '"' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			j = min(j+1, len(sql))
			count(sql[i:j])
			i = j
		case c == '$' && (i == 0 || !isIdentChar(sql[i-1])):
			mark()
			if tag := dollarTag.FindString(sql[i:]); tag != "" {
				end := strings.Index(sql[i+len(tag):], tag)
				j := len(sql)
				if end >= 0 {
					j = i + len(tag) + end + len(tag)
				}
				count(sql[i:j])
				i = j
				break
			}
			i++
		case c == ';':
			flush(i)
			i++
			begin = i
		default:
			if c != ' ' && c != '\t' && c != '\r' {
				mark()
			}
			i++
		}
		if !content {
			begin = i
		}
	}
	flush(len(sql))
	return out
}

// a dollar quote opens with $tag$, the tag a name or empty; $1 is a parameter, not a quote
var dollarTag = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)?\$`)

func isIdentChar(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

var pgResultKeywords = map[string]bool{"SELECT": true, "SHOW": true, "EXPLAIN": true, "WITH": true, "VALUES": true, "TABLE": true, "FETCH": true, "(": true}

var returningRe = regexp.MustCompile(`(?i)\bRETURNING\b`)

// ReturnsRowsPG tells whether a PostgreSQL statement answers with rows, INSERT ... RETURNING included.
func ReturnsRowsPG(q string) bool {
	if pgResultKeywords[firstKeyword(q)] {
		return true
	}
	return returningRe.MatchString(stripLiterals(q))
}
