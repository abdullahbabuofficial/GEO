package main

import (
	"fmt"
	"strings"
)

// splitSQL splits a script on semicolons that are not inside quotes, comments,
// or dollar-quoted bodies. Statement text keeps its comments.
func splitSQL(src string) ([]string, error) {
	var out []string
	var b strings.Builder
	i := 0
	n := len(src)
	for i < n {
		if src[i] == '-' && i+1 < n && src[i+1] == '-' {
			b.WriteString("--")
			i += 2
			for i < n && src[i] != '\n' {
				b.WriteByte(src[i])
				i++
			}
			continue
		}
		if src[i] == '/' && i+1 < n && src[i+1] == '*' {
			b.WriteString("/*")
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				b.WriteByte(src[i])
				i++
			}
			if i+1 >= n {
				return nil, fmt.Errorf("unterminated block comment")
			}
			b.WriteString("*/")
			i += 2
			continue
		}
		if src[i] == '\'' {
			b.WriteByte('\'')
			i++
			for i < n {
				b.WriteByte(src[i])
				if src[i] == '\'' {
					if i+1 < n && src[i+1] == '\'' {
						b.WriteByte(src[i+1])
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if src[i] == '$' {
			j := i + 1
			for j < n && isDollarTagChar(src[j]) {
				j++
			}
			if j < n && src[j] == '$' {
				tag := src[i : j+1]
				rest := src[i+len(tag):]
				k := strings.Index(rest, tag)
				if k < 0 {
					return nil, fmt.Errorf("unterminated dollar quote %s", tag)
				}
				b.WriteString(src[i : i+len(tag)+k+len(tag)])
				i = i + len(tag) + k + len(tag)
				continue
			}
		}
		if src[i] == ';' {
			if stmt := strings.TrimSpace(b.String()); stmt != "" {
				out = append(out, stmt)
			}
			b.Reset()
			i++
			continue
		}
		b.WriteByte(src[i])
		i++
	}
	if stmt := strings.TrimSpace(b.String()); stmt != "" {
		out = append(out, stmt)
	}
	return out, nil
}

func isDollarTagChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func stripLeadingComments(stmt string) string {
	s := strings.TrimSpace(stmt)
	for {
		switch {
		case strings.HasPrefix(s, "--"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return ""
			}
			s = strings.TrimSpace(s[i+1:])
		case strings.HasPrefix(s, "/*"):
			i := strings.Index(s, "*/")
			if i < 0 {
				return ""
			}
			s = strings.TrimSpace(s[i+2:])
		default:
			return s
		}
	}
}

func isCreateRole(stmt string) bool {
	s := stripLeadingComments(stmt)
	return strings.HasPrefix(strings.ToUpper(s), "CREATE ROLE")
}
