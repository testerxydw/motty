package dbclient

import (
	"sort"
	"strings"
	"unicode"
)

const DatabaseSQLCompletionLimit = 50

type SQLCompletionSchema struct {
	Database     string
	Table        string
	Databases    []string
	Tables       []string
	Columns      []string
	TableColumns map[string][]string
}

type SQLCompletion struct {
	Label  string
	Insert string
	Kind   string
	Start  int
	End    int
}

var mysqlCompletionKeywords = []string{
	"SELECT", "FROM", "WHERE", "INSERT", "INTO", "VALUES", "UPDATE", "SET", "DELETE",
	"CREATE", "ALTER", "DROP", "TRUNCATE", "TABLE", "DATABASE", "SCHEMA", "USE", "SHOW",
	"DESCRIBE", "EXPLAIN", "WITH", "AS", "DISTINCT", "ALL", "UNION", "JOIN", "LEFT", "RIGHT",
	"INNER", "OUTER", "CROSS", "NATURAL", "ON", "USING", "GROUP", "ORDER", "BY", "HAVING",
	"LIMIT", "OFFSET", "AND", "OR", "NOT", "NULL", "IS", "IN", "EXISTS", "BETWEEN", "LIKE",
	"ESCAPE", "CASE", "WHEN", "THEN", "ELSE", "END", "ASC", "DESC", "FOR", "UPDATE", "LOCK",
	"COUNT", "SUM", "AVG", "MIN", "MAX", "COALESCE", "IFNULL", "NULLIF", "CAST", "CONVERT",
	"CURRENT_DATE", "CURRENT_TIME", "CURRENT_TIMESTAMP", "TRUE", "FALSE", "MATCH", "AGAINST",
}

func CompleteMySQLSQL(sql string, cursor int, schema SQLCompletionSchema) []SQLCompletion {
	runes := []rune(sql)
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	start := cursor
	for start > 0 && isMySQLCompletionPrefixRune(runes[start-1]) {
		start--
	}
	if start < cursor && unicode.IsDigit(runes[start]) {
		return nil
	}
	byteCursor := len(string(runes[:cursor]))
	if !mysqlCompletionSafePosition(sql[:byteCursor]) {
		return nil
	}
	prefix := string(runes[start:cursor])
	tokens := mysqlCompletionTokens(sql[:len(string(runes[:start]))])
	chain := mysqlCompletionChain(tokens)
	context := mysqlCompletionContext(tokens, chain)
	var candidates []SQLCompletion
	add := func(label, insert, kind string) {
		if prefix != "" && !strings.HasPrefix(strings.ToLower(label), strings.ToLower(prefix)) && !strings.HasPrefix(strings.ToLower(insert), strings.ToLower(prefix)) {
			return
		}
		candidates = append(candidates, SQLCompletion{Label: label, Insert: insert, Kind: kind, Start: start, End: cursor})
	}
	addKeywords := func() {
		for _, keyword := range mysqlCompletionKeywords {
			add(keyword, keyword, "keyword")
		}
	}
	addIdentifiers := func(names []string, kind string) {
		for _, name := range names {
			if name != "" {
				add(name, quoteMySQLCompletionIdentifier(name), kind)
			}
		}
	}
	addColumns := func(names []string) {
		addIdentifiers(names, "column")
		if schema.Table != "" {
			key := schema.Table
			if schema.Database != "" {
				key = schema.Database + "\x00" + schema.Table
			}
			addIdentifiers(schema.TableColumns[key], "column")
		}
	}
	switch context {
	case "databases":
		addIdentifiers(schema.Databases, "database")
	case "tables":
		addIdentifiers(schema.Tables, "table")
	case "database-tables":
		for qualified := range schema.TableColumns {
			database, table, ok := strings.Cut(qualified, "\x00")
			if ok && strings.EqualFold(database, chain[0]) {
				addIdentifiers([]string{table}, "table")
			}
		}
		if strings.EqualFold(chain[0], schema.Database) {
			addIdentifiers(schema.Tables, "table")
		}
	case "columns":
		addColumns(schema.Columns)
	case "table-columns":
		addColumns(schema.TableColumns[strings.Join(chain, "\x00")])
		if len(chain) == 1 && schema.Database != "" {
			addColumns(schema.TableColumns[schema.Database+"\x00"+chain[0]])
		}
	default:
		addColumns(schema.Columns)
		addIdentifiers(schema.Tables, "table")
		addKeywords()
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		leftExact := strings.EqualFold(left.Label, prefix)
		rightExact := strings.EqualFold(right.Label, prefix)
		if leftExact != rightExact {
			return leftExact
		}
		if left.Kind != right.Kind {
			return mysqlCompletionKindRank(left.Kind) < mysqlCompletionKindRank(right.Kind)
		}
		if !strings.EqualFold(left.Label, right.Label) {
			return strings.ToLower(left.Label) < strings.ToLower(right.Label)
		}
		return left.Insert < right.Insert
	})
	seen := make(map[string]bool, len(candidates))
	result := make([]SQLCompletion, 0, min(len(candidates), DatabaseSQLCompletionLimit))
	for _, candidate := range candidates {
		key := candidate.Kind + "\x00" + candidate.Insert
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, candidate)
		if len(result) == DatabaseSQLCompletionLimit {
			break
		}
	}
	return result
}

func mysqlCompletionKindRank(kind string) int {
	switch kind {
	case "column":
		return 0
	case "table":
		return 1
	case "database":
		return 2
	default:
		return 3
	}
}

func mysqlCompletionContext(tokens []string, chain []string) string {
	if len(chain) > 0 {
		before := len(tokens) - len(chain)*2
		if before < 0 {
			before = 0
		}
		if before > 0 {
			switch strings.ToUpper(tokens[before-1]) {
			case "USE":
				if len(chain) == 1 {
					return "databases"
				}
			case "FROM", "JOIN", "UPDATE", "INTO":
				if len(chain) == 1 {
					return "tables"
				}
				return "database-tables"
			}
		}
		if len(chain) > 1 {
			return "table-columns"
		}
		return "columns"
	}
	for index := len(tokens) - 1; index >= 0; index-- {
		switch strings.ToUpper(tokens[index]) {
		case "USE":
			return "databases"
		case "FROM", "JOIN", "UPDATE", "INTO":
			return "tables"
		case "SELECT", "WHERE", "SET", "ON", "HAVING", "BY", "AND", "OR":
			return "columns"
		case ";":
			return "default"
		}
	}
	return "default"
}

func mysqlCompletionChain(tokens []string) []string {
	if len(tokens) == 0 || tokens[len(tokens)-1] != "." {
		return nil
	}
	var reversed []string
	for index := len(tokens) - 2; index >= 0; index -= 2 {
		if index-1 < 0 || tokens[index-1] != "." {
			break
		}
		reversed = append(reversed, tokens[index])
	}
	if len(reversed) == 0 {
		return nil
	}
	chain := make([]string, len(reversed))
	for index := range reversed {
		chain[len(reversed)-1-index] = reversed[index]
	}
	return chain
}

func mysqlCompletionTokens(sql string) []string {
	var tokens []string
	for index := 0; index < len(sql); {
		ch := sql[index]
		if unicodeSpace(ch) {
			index++
			continue
		}
		start := index
		switch {
		case ch == '`':
			index++
			var value strings.Builder
			closed := false
			for index < len(sql) {
				if sql[index] == '`' {
					if index+1 < len(sql) && sql[index+1] == '`' {
						value.WriteByte('`')
						index += 2
						continue
					}
					index++
					closed = true
					break
				}
				value.WriteByte(sql[index])
				index++
			}
			if closed {
				tokens = append(tokens, value.String())
			}
		case ch == '\'' || ch == '"':
			index++
			closed := false
			for index < len(sql) {
				if sql[index] == '\\' && index+1 < len(sql) {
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
			if closed {
				tokens = append(tokens, "literal")
			}
		case ch == '#' || ch == '-' && index+1 < len(sql) && sql[index+1] == '-' && (index+2 == len(sql) || sql[index+2] <= ' '):
			index = skipMySQLComment(sql, index)
		case strings.HasPrefix(sql[index:], "/*"):
			end, ok := skipMySQLBlockComment(sql, index)
			if !ok {
				return tokens
			}
			index = end
		case ch == '$' && mysqlDollarDelimiter(sql, index) != "":
			delimiter := mysqlDollarDelimiter(sql, index)
			end := strings.Index(sql[index+len(delimiter):], delimiter)
			if end < 0 {
				return tokens
			}
			index += len(delimiter) + end + len(delimiter)
			tokens = append(tokens, "literal")
		case isMySQLWordByte(ch):
			for index < len(sql) && isMySQLWordByte(sql[index]) {
				index++
			}
			tokens = append(tokens, sql[start:index])
		default:
			index++
			tokens = append(tokens, sql[start:index])
		}
	}
	return tokens
}

func mysqlCompletionSafePosition(sql string) bool {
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
		case ch == '#' || ch == '-' && index+1 < len(sql) && sql[index+1] == '-' && (index+2 == len(sql) || sql[index+2] <= ' '):
			next := skipMySQLComment(sql, index)
			if next >= len(sql) {
				return false
			}
			index = next
		case strings.HasPrefix(sql[index:], "/*"):
			end, ok := skipMySQLBlockComment(sql, index)
			if !ok {
				return false
			}
			index = end
		case ch == '$' && mysqlDollarDelimiter(sql, index) != "":
			delimiter := mysqlDollarDelimiter(sql, index)
			end := strings.Index(sql[index+len(delimiter):], delimiter)
			if end < 0 {
				return false
			}
			index += len(delimiter) + end + len(delimiter)
		default:
			index++
		}
	}
	return quote == 0
}

func isMySQLCompletionPrefixRune(ch rune) bool {
	return ch == '_' || ch == '$' || unicode.IsLetter(ch) || unicode.IsDigit(ch)
}

func quoteMySQLCompletionIdentifier(name string) string {
	if name == "" {
		return name
	}
	for index, ch := range name {
		if !(ch == '_' || unicode.IsLetter(ch) || index > 0 && unicode.IsDigit(ch)) {
			return "`" + strings.ReplaceAll(name, "`", "``") + "`"
		}
	}
	return name
}
