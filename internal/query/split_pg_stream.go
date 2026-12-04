// SPDX-License-Identifier: GPL-3.0-or-later

package query

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// SplitterPG reads PostgreSQL statements one at a time from a stream, with the quoting SplitPG knows,
// so imports run at constant memory.
type SplitterPG struct {
	r    *bufio.Reader
	line int
	// MaxStatement caps one statement in bytes; 0 means no cap
	MaxStatement int
}

// NewSplitterPG reads PostgreSQL statements from r.
func NewSplitterPG(r io.Reader) *SplitterPG {
	return &SplitterPG{r: bufio.NewReaderSize(r, 64<<10), line: 1}
}

// Next returns the next statement, or io.EOF when the input is done.
func (s *SplitterPG) Next() (Statement, error) {
	var b strings.Builder
	content := false
	start := 0
	var prev, prev2 byte
	// write adds text to the statement; text before any content, comments and blanks, is dropped
	write := func(c byte) {
		if content {
			b.WriteByte(c)
		}
		if c == '\n' {
			s.line++
		}
	}
	mark := func() {
		if !content {
			content, start = true, s.line
		}
	}
	for {
		if s.MaxStatement > 0 && b.Len() > s.MaxStatement {
			return Statement{}, ErrStatementTooLarge
		}
		c, err := s.r.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) && content {
				return Statement{SQL: strings.TrimSpace(b.String()), Line: start}, nil
			}
			return Statement{}, err
		}
		switch {
		case c == '-' && s.peekIs("-"):
			// a line comment runs to the end of the line
			write(c)
			for {
				n, err := s.r.ReadByte()
				if err != nil {
					break
				}
				write(n)
				if n == '\n' {
					break
				}
			}
		case c == '/' && s.peekIs("*"):
			write(c)
			d, _ := s.r.ReadByte()
			write(d)
			depth := 1
			for depth > 0 {
				n, err := s.r.ReadByte()
				if err != nil {
					break
				}
				write(n)
				switch {
				case n == '/' && s.peekIs("*"):
					d, _ := s.r.ReadByte()
					write(d)
					depth++
				case n == '*' && s.peekIs("/"):
					d, _ := s.r.ReadByte()
					write(d)
					depth--
				}
			}
		case c == '\'':
			mark()
			escapes := (prev == 'E' || prev == 'e') && !isIdentChar(prev2)
			write(c)
			for {
				n, err := s.r.ReadByte()
				if err != nil {
					break
				}
				write(n)
				if escapes && n == '\\' {
					if d, err := s.r.ReadByte(); err == nil {
						write(d)
					}
					continue
				}
				if n == '\'' {
					if s.peekIs("'") {
						d, _ := s.r.ReadByte()
						write(d)
						continue
					}
					break
				}
			}
		case c == '"':
			mark()
			write(c)
			for {
				n, err := s.r.ReadByte()
				if err != nil {
					break
				}
				write(n)
				if n == '"' {
					if s.peekIs(`"`) {
						d, _ := s.r.ReadByte()
						write(d)
						continue
					}
					break
				}
			}
		case c == '$' && !isIdentChar(prev):
			mark()
			write(c)
			ahead, _ := s.r.Peek(64)
			tag := dollarTag.Find(append([]byte{'$'}, ahead...))
			if tag == nil {
				break
			}
			for range len(tag) - 1 {
				d, _ := s.r.ReadByte()
				write(d)
			}
			// read to the closing tag
			end := string(tag)
			var tail []byte
			for {
				n, err := s.r.ReadByte()
				if err != nil {
					break
				}
				write(n)
				tail = append(tail, n)
				if len(tail) > len(end) {
					tail = tail[1:]
				}
				if string(tail) == end {
					break
				}
			}
			c = '$'
		case c == ';':
			if content {
				return Statement{SQL: strings.TrimSpace(b.String()), Line: start}, nil
			}
		default:
			if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
				mark()
			}
			write(c)
		}
		prev2, prev = prev, c
	}
}

func (s *SplitterPG) peekIs(want string) bool {
	n, err := s.r.Peek(len(want))
	return err == nil && string(n) == want
}
