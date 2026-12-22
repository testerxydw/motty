package dbclient

import (
	"errors"
	"strings"
)

var ErrInvalidMySQLStatement = errors.New("unterminated MySQL SQL construct")

func SplitMySQLStatements(sql string) ([]string, error) {
	var statements []string
	start := 0
	quote := byte(0)
	for index := 0; index < len(sql); {
		ch := sql[index]
		if quote != 0 {
			if ch == '\\' && quote != '`' && index+1 < len(sql) {
				index += 2
				continue
			}
			if ch == quote {
				if index+1 < len(sql) && sql[index+1] == quote {
					index += 2
					continue
				}
				quote = 0
			}
			index++
			continue
		}
		switch {
		case ch == '\'' || ch == '"' || ch == '`':
			quote = ch
			index++
		case ch == '#' || ch == '-' && index+2 < len(sql) && sql[index+1] == '-' && sql[index+2] <= ' ':
			index = skipMySQLComment(sql, index)
		case ch == '/' && index+1 < len(sql) && sql[index+1] == '*':
			end, ok := skipMySQLBlockComment(sql, index)
			if !ok {
				return nil, ErrInvalidMySQLStatement
			}
			index = end
		case ch == ';':
			if statement, ok := executableMySQLSegment(sql[start:index]); ok {
				statements = append(statements, statement)
			}
			start = index + 1
			index++
		default:
			index++
		}
	}
	if quote != 0 {
		return nil, ErrInvalidMySQLStatement
	}
	if statement, ok := executableMySQLSegment(sql[start:]); ok {
		statements = append(statements, statement)
	}
	return statements, nil
}

func executableMySQLSegment(segment string) (string, bool) {
	for index := 0; index < len(segment); {
		switch {
		case unicodeSpace(segment[index]):
			index++
		case segment[index] == '#':
			index = skipMySQLComment(segment, index)
		case segment[index] == '-' && index+1 < len(segment) && segment[index+1] == '-' && (index+2 == len(segment) || segment[index+2] <= ' '):
			index = skipMySQLComment(segment, index)
		case segment[index] == '/' && index+1 < len(segment) && segment[index+1] == '*':
			end, _ := skipMySQLBlockComment(segment, index)
			if strings.HasPrefix(segment[index:], "/*!") || strings.HasPrefix(segment[index:], "/*M!") {
				return strings.TrimSpace(segment), true
			}
			index = end
		default:
			return strings.TrimSpace(segment), true
		}
	}
	return "", false
}

func skipMySQLBlockComment(sql string, start int) (int, bool) {
	if end := strings.Index(sql[start+2:], "*/"); end >= 0 {
		return start + 2 + end + 2, true
	}
	return len(sql), false
}

func skipMySQLComment(sql string, start int) int {
	if end := strings.IndexByte(sql[start:], '\n'); end >= 0 {
		return start + end + 1
	}
	return len(sql)
}

func unicodeSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\f'
}
