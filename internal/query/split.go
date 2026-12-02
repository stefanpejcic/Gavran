// SPDX-License-Identifier: GPL-3.0-or-later

// Package query splits and runs the SQL users type or import, always as the logged-in MySQL user.
package query

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// Statement is one statement and the line it starts on, counted from 1.
type Statement struct {
	SQL  string
	Line int
}

// ErrStatementTooLarge stops a runaway statement, such as an unclosed quote in a big import.
var ErrStatementTooLarge = errors.New("query: statement too large")

// Splitter reads statements one at a time from a stream, so imports run at constant memory.
// It knows quotes with backslash escapes, comments, and the mysql client's DELIMITER command.
type Splitter struct {
	r         *bufio.Reader
	delimiter string
	line      int
	// MaxStatement caps one statement in bytes; 0 means no cap
	MaxStatement int
}

// NewSplitter reads statements from r.
func NewSplitter(r io.Reader) *Splitter {
	return &Splitter{r: bufio.NewReaderSize(r, 64<<10), delimiter: ";", line: 1}
}

// Next returns the next statement, or io.EOF when the input is done.
func (s *Splitter) Next() (Statement, error) {
	var b strings.Builder
	start := 0
	var quote rune
	inLine, inBlock := false, false
	atLineStart := true
	content := false // anything besides whitespace and plain comments
	lastLine := s.line

	flush := func() Statement {
		sql := strings.TrimSpace(b.String())
		return Statement{SQL: sql, Line: start}
	}

	for {
		r, _, err := s.r.ReadRune()
		if err != nil {
			if errors.Is(err, io.EOF) && content {
				return flush(), nil
			}
			return Statement{}, err
		}
		if s.MaxStatement > 0 && b.Len() > s.MaxStatement {
			return Statement{}, ErrStatementTooLarge
		}

		// DELIMITER is a client command, valid only at the start of a line outside any statement
		if atLineStart && quote == 0 && !inBlock && !content && (r == 'd' || r == 'D') {
			if word, ok := s.peekDelimiter(); ok {
				s.delimiter = word
				s.line++
				b.Reset()
				continue
			}
		}

		if r == '\n' {
			s.line++
		}
		if r == '\r' {
			continue
		}

		switch {
		case inLine:
			b.WriteRune(r)
			if r == '\n' {
				inLine = false
			}
		case inBlock:
			b.WriteRune(r)
			if r == '*' {
				if n, _ := s.peek(1); n == "/" {
					_, _, _ = s.r.ReadRune()
					b.WriteRune('/')
					inBlock = false
				}
			}
		case quote != 0:
			b.WriteRune(r)
			if r == '\\' && quote != '`' {
				if n, _, err := s.r.ReadRune(); err == nil {
					if n == '\n' {
						s.line++
					}
					b.WriteRune(n)
				}
				continue
			}
			if r == quote {
				// a doubled quote stays inside the string
				if n, _ := s.peek(1); n == string(quote) {
					_, _, _ = s.r.ReadRune()
					b.WriteRune(r)
					continue
				}
				quote = 0
			}
		default:
			if r == '\'' || r == '"' || r == '`' {
				quote = r
				s.mark(&content, &start, lastLine)
				b.WriteRune(r)
				break
			}
			if r == '#' {
				inLine = true
				b.WriteRune(r)
				break
			}
			if r == '-' {
				if n, _ := s.peek(2); len(n) == 2 && n[0] == '-' && (n[1] == ' ' || n[1] == '\t' || n[1] == '\n' || n[1] == '\r') {
					inLine = true
					b.WriteRune(r)
					break
				}
			}
			if r == '/' {
				if n, _ := s.peek(2); strings.HasPrefix(n, "*") {
					_, _, _ = s.r.ReadRune()
					b.WriteString("/*")
					// /*! ... */ runs on the server, so it counts as a statement
					if strings.HasPrefix(n, "*!") {
						s.mark(&content, &start, lastLine)
					}
					inBlock = true
					break
				}
			}
			if strings.HasPrefix(s.delimiter, string(r)) && s.matchDelimiter(r) {
				if content {
					return flush(), nil
				}
				b.Reset()
				lastLine = s.line
				break
			}
			if r != ' ' && r != '\t' && r != '\n' {
				s.mark(&content, &start, lastLine)
			}
			b.WriteRune(r)
		}
		atLineStart = r == '\n'
		if !content {
			lastLine = s.line
		}
	}
}

func (s *Splitter) mark(content *bool, start *int, line int) {
	if !*content {
		*content = true
		*start = line
	}
}

func (s *Splitter) peek(n int) (string, error) {
	b, err := s.r.Peek(n)
	return string(b), err
}

// matchDelimiter consumes the rest of a multi-character delimiter after its first rune r.
func (s *Splitter) matchDelimiter(r rune) bool {
	rest := s.delimiter[len(string(r)):]
	if rest == "" {
		return true
	}
	if n, err := s.peek(len(rest)); err != nil || n != rest {
		return false
	}
	_, _ = s.r.Discard(len(rest))
	return true
}

// peekDelimiter checks for "DELIMITER x" after its first letter and consumes the line if so.
func (s *Splitter) peekDelimiter() (string, bool) {
	const kw = "ELIMITER"
	n, _ := s.peek(len(kw) + 1)
	if len(n) < len(kw)+1 || !strings.EqualFold(n[:len(kw)], kw) || (n[len(kw)] != ' ' && n[len(kw)] != '\t') {
		return "", false
	}
	_, _ = s.r.Discard(len(kw))
	line, err := s.r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", false
	}
	word := strings.TrimSpace(line)
	if f := strings.Fields(word); len(f) > 0 {
		word = f[0]
	}
	if word == "" {
		word = ";"
	}
	return word, true
}
