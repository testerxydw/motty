package dbclient

import (
	"strings"
)

type mysqlFormatToken struct {
	text string
	kind byte
}

const (
	mysqlFormatWord byte = iota
	mysqlFormatLiteral
	mysqlFormatComment
	mysqlFormatSymbol
)

var mysqlFormatClause = map[string]bool{
	"FROM": true, "WHERE": true, "GROUP": true, "ORDER": true, "HAVING": true,
	"LIMIT": true, "UNION": true, "JOIN": true, "LEFT": true, "RIGHT": true,
	"INNER": true, "OUTER": true, "CROSS": true, "NATURAL": true, "SET": true,
	"VALUES": true, "RETURNING": true, "ON": true,
}

var mysqlFormatKeywords = map[string]bool{
	"ADD": true, "ALL": true, "ALTER": true, "AND": true, "AS": true, "ASC": true,
	"BETWEEN": true, "BY": true, "CASE": true, "CAST": true, "COALESCE": true, "COLLATE": true,
	"CREATE": true, "CROSS": true, "CURRENT_DATE": true, "CURRENT_TIME": true,
	"CURRENT_TIMESTAMP": true, "DATABASE": true, "DATABASES": true, "DELETE": true,
	"DESC": true, "DESCRIBE": true, "DISTINCT": true, "DROP": true, "ELSE": true,
	"END": true, "ESCAPE": true, "EXISTS": true, "EXPLAIN": true, "FALSE": true,
	"FOR": true, "FROM": true, "FULL": true, "GROUP": true, "HAVING": true,
	"IF": true, "IGNORE": true, "IN": true, "INNER": true, "INSERT": true,
	"INTERVAL": true, "INTO": true, "IS": true, "JOIN": true, "JSON_EXTRACT": true, "KEY": true,
	"LEFT": true, "LIKE": true, "LIMIT": true, "LOCK": true, "MATCH": true,
	"NATURAL": true, "NOT": true, "NULL": true, "OFFSET": true, "ON": true,
	"OR": true, "ORDER": true, "OUTER": true, "OVER": true, "PARTITION": true,
	"RENAME": true, "REPLACE": true, "RETURNING": true, "RIGHT": true,
	"SCHEMA": true, "SCHEMAS": true, "SELECT": true, "SET": true, "SHOW": true,
	"TABLE": true, "THEN": true, "TRUE": true, "TRUNCATE": true, "UNION": true,
	"UPDATE": true, "USE": true, "USING": true, "VALUES": true, "WHEN": true,
	"WHERE": true, "WITH": true,
}

func FormatMySQLSQL(sql string) (string, error) {
	tokens, err := mysqlFormatTokens(sql)
	if err != nil {
		return "", err
	}
	if len(tokens) == 0 {
		return "", nil
	}
	var out strings.Builder
	indent, depth := 0, 0
	lineStart := true
	var previous mysqlFormatToken
	writeIndent := func() {
		if lineStart {
			out.WriteString(strings.Repeat("  ", indent))
			lineStart = false
		}
	}
	writeSpace := func() {
		if !lineStart {
			out.WriteByte(' ')
		}
	}
	newline := func() {
		if !lineStart {
			out.WriteByte('\n')
			lineStart = true
		}
	}
	write := func(token mysqlFormatToken, text string) {
		writeIndent()
		out.WriteString(text)
		previous = token
	}
	for _, token := range tokens {
		upper := strings.ToUpper(token.text)
		if token.kind == mysqlFormatComment && strings.HasPrefix(token.text, "--") || token.kind == mysqlFormatComment && strings.HasPrefix(token.text, "#") {
			if !lineStart {
				writeSpace()
			}
			write(token, token.text)
			newline()
			continue
		}
		if token.kind == mysqlFormatWord {
			switch upper {
			case "SELECT":
				if !lineStart {
					newline()
				}
				indent = 0
				write(token, upper)
				newline()
				indent = 1
				continue
			case "FROM":
				if previous.text != "DELETE" && !lineStart {
					newline()
				} else if previous.text == "DELETE" {
					writeSpace()
				}
				indent = 0
				write(token, upper)
				continue
			case "WHERE":
				newline()
				indent = 0
				write(token, upper)
				newline()
				indent = 1
				continue
			case "SET":
				if !lineStart {
					newline()
				}
				indent = 0
				write(token, upper)
				newline()
				indent = 1
				continue
			case "ON":
				newline()
				indent = 1
				write(token, upper)
				continue
			case "AND", "OR":
				newline()
				indent = 1
				write(token, upper)
				continue
			}
			if mysqlFormatClause[upper] && !lineStart && !(upper == "BY" && (previous.text == "GROUP" || previous.text == "ORDER")) && !(upper == "JOIN" && (previous.text == "LEFT" || previous.text == "RIGHT" || previous.text == "INNER" || previous.text == "OUTER" || previous.text == "CROSS" || previous.text == "NATURAL")) {
				newline()
				indent = 0
			}
			if mysqlFormatKeywords[upper] {
				token.text = upper
			}
		}
		switch token.text {
		case ",":
			writeIndent()
			out.WriteByte(',')
			previous = token
			if depth == 0 {
				newline()
			}
			continue
		case ";":
			writeIndent()
			out.WriteByte(';')
			previous = token
			newline()
			indent = 0
			continue
		case "(":
			if mysqlFormatNeedsSpace(previous, token) {
				writeSpace()
			}
			write(token, token.text)
			indent++
			depth++
			continue
		case ")":
			if indent > 0 {
				indent--
			}
			if depth > 0 {
				depth--
			}
			write(token, token.text)
			continue
		case ".":
			write(token, token.text)
			continue
		}
		if token.kind == mysqlFormatSymbol && mysqlFormatNeedsSpace(previous, token) {
			writeSpace()
		} else if token.kind != mysqlFormatSymbol && mysqlFormatNeedsSpace(previous, token) {
			writeSpace()
		}
		write(token, token.text)
	}
	return strings.TrimRight(out.String(), " \t\r\n"), nil
}

func mysqlFormatNeedsSpace(previous, current mysqlFormatToken) bool {
	if previous.text == "" || previous.text == "(" || previous.text == "." || previous.text == ":" {
		return false
	}
	if current.text == "," || current.text == ";" || current.text == ")" || current.text == "." {
		return false
	}
	if current.text == "(" {
		switch strings.ToUpper(previous.text) {
		case "IN", "EXISTS", "OVER", "VALUES", "USING":
			return true
		default:
			return false
		}
	}
	return true
}

func mysqlFormatTokens(sql string) ([]mysqlFormatToken, error) {
	var tokens []mysqlFormatToken
	for index := 0; index < len(sql); {
		ch := sql[index]
		if unicodeSpace(ch) {
			index++
			continue
		}
		start := index
		switch {
		case ch == '\'' || ch == '"' || ch == '`':
			index++
			closed := false
			for index < len(sql) {
				if ch != '`' && sql[index] == '\\' && index+1 < len(sql) {
					index += 2
					continue
				}
				if sql[index] == ch {
					if index+1 < len(sql) && sql[index+1] == ch {
						index += 2
						continue
					}
					index++
					closed = true
					break
				}
				index++
			}
			if !closed {
				return nil, ErrInvalidMySQLStatement
			}
			tokens = append(tokens, mysqlFormatToken{text: sql[start:index], kind: mysqlFormatLiteral})
		case ch == '$' && mysqlDollarDelimiter(sql, index) != "":
			delimiter := mysqlDollarDelimiter(sql, index)
			end := strings.Index(sql[index+len(delimiter):], delimiter)
			if end < 0 {
				return nil, ErrInvalidMySQLStatement
			}
			index += len(delimiter) + end + len(delimiter)
			tokens = append(tokens, mysqlFormatToken{text: sql[start:index], kind: mysqlFormatLiteral})
		case ch == '#' || ch == '-' && index+1 < len(sql) && sql[index+1] == '-' && (index+2 == len(sql) || sql[index+2] <= ' '):
			index = skipMySQLComment(sql, index)
			tokens = append(tokens, mysqlFormatToken{text: strings.TrimSuffix(sql[start:index], "\n"), kind: mysqlFormatComment})
		case ch == '/' && index+1 < len(sql) && sql[index+1] == '*':
			end, ok := skipMySQLBlockComment(sql, index)
			if !ok {
				return nil, ErrInvalidMySQLStatement
			}
			index = end
			tokens = append(tokens, mysqlFormatToken{text: sql[start:index], kind: mysqlFormatComment})
		case isMySQLWordByte(ch):
			for index < len(sql) && isMySQLWordByte(sql[index]) {
				index++
			}
			tokens = append(tokens, mysqlFormatToken{text: sql[start:index], kind: mysqlFormatWord})
		case ch >= '0' && ch <= '9' || ch == '.' && index+1 < len(sql) && sql[index+1] >= '0' && sql[index+1] <= '9':
			index++
			for index < len(sql) {
				if sql[index] >= '0' && sql[index] <= '9' || sql[index] == '.' || sql[index] == 'e' || sql[index] == 'E' {
					index++
					continue
				}
				if sql[index] == '+' || sql[index] == '-' {
					if index > start && (sql[index-1] == 'e' || sql[index-1] == 'E') {
						index++
						continue
					}
				}
				break
			}
			tokens = append(tokens, mysqlFormatToken{text: sql[start:index], kind: mysqlFormatLiteral})
		default:
			index++
			if index < len(sql) {
				if strings.HasPrefix(sql[start:], "<=>") {
					index += 2
				} else {
					pair := sql[start : index+1]
					if pair == "<=" || pair == ">=" || pair == "<>" || pair == "!=" || pair == "=>" || pair == ":=" || pair == "||" || pair == "&&" {
						index++
					} else if strings.HasPrefix(sql[start:], "->>") {
						index += 2
					} else if pair == "->" || pair == "::" {
						index++
					}
				}
			}
			tokens = append(tokens, mysqlFormatToken{text: sql[start:index], kind: mysqlFormatSymbol})
		}
	}
	return tokens, nil
}
