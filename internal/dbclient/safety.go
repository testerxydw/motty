package dbclient

import "strings"

func MySQLStatementReturnsRows(statement string) bool {
	verb, _ := mysqlLeadingKeyword(statement)
	switch verb {
	case "SELECT":
		return true
	case "WITH":
		_, pos := mysqlLeadingKeyword(statement)
		return mysqlWithSelect(statement[pos:])
	case "SHOW", "EXPLAIN", "DESC", "DESCRIBE", "HELP":
		return true
	}
	return false
}

func StatementNeedsConfirmation(kind Kind, statement string) bool {
	return StatementMayWrite(kind, statement)
}

func StatementMayWrite(kind Kind, statement string) bool {
	if kind == Redis {
		return redisCommandNeedsConfirmation(statement)
	}
	return !MySQLStatementReturnsRows(statement) || mysqlKeywordsNeedConfirmation(statement)
}

func redisCommandNeedsConfirmation(statement string) bool {
	tokens, err := tokenize(statement)
	if err != nil || len(tokens) == 0 {
		return true
	}
	switch strings.ToUpper(tokens[0]) {
	case "AUTH", "HELLO", "ECHO", "PING", "QUIT", "SELECT",
		"GET", "MGET", "STRLEN", "EXISTS", "TYPE", "TTL", "PTTL", "EXPIRETIME", "PEXPIRETIME",
		"KEYS", "SCAN", "RANDOMKEY", "DUMP",
		"HGET", "HMGET", "HGETALL", "HEXISTS", "HLEN", "HKEYS", "HVALS", "HRANDFIELD", "HSCAN",
		"LRANGE", "LLEN", "LINDEX", "LPOS",
		"SMEMBERS", "SISMEMBER", "SMISMEMBER", "SCARD", "SRANDMEMBER", "SSCAN", "SDIFF", "SINTER", "SUNION", "SINTERCARD",
		"ZRANGE", "ZREVRANGE", "ZRANGEBYSCORE", "ZREVRANGEBYSCORE", "ZRANGEBYLEX", "ZREVRANGEBYLEX",
		"ZRANK", "ZREVRANK", "ZSCORE", "ZMSCORE", "ZCARD", "ZCOUNT", "ZLEXCOUNT", "ZRANDMEMBER", "ZSCAN", "ZINTERCARD",
		"XRANGE", "XREVRANGE", "XLEN", "XPENDING", "XPENDING_RANGE", "XINFO", "XINFO_STREAM", "XINFO_GROUPS", "XINFO_CONSUMERS",
		"PFCOUNT", "GEOHASH", "GEOPOS", "GEODIST", "GEORADIUS_RO", "GEORADIUSBYMEMBER_RO",
		"BITCOUNT", "BITPOS", "GETRANGE", "GETBIT", "BITFIELD_RO", "PUBSUB",
		"DBSIZE", "INFO", "COMMAND", "TIME", "ROLE", "WAIT", "WAITAOF", "SORT_RO":
		return false
	}
	return true
}

var mysqlConfirmationKeywords = [...]string{
	"INSERT", "UPDATE", "DELETE", "REPLACE", "DROP", "ALTER", "CREATE", "TRUNCATE", "RENAME",
	"GRANT", "REVOKE", "LOAD", "CALL", "DO", "SET", "HANDLER", "LOCK", "UNLOCK", "OPTIMIZE",
	"REPAIR", "ANALYZE", "INSTALL", "UNINSTALL", "RESET", "FLUSH", "KILL", "SHUTDOWN", "PURGE",
	"EXECUTABLE_COMMENT", "UNTERMINATED_SQL", "AMBIGUOUS_SQL", "INTO",
	"FOR UPDATE", "FOR SHARE", "LOCK IN SHARE MODE",
}

func mysqlKeywordsNeedConfirmation(statement string) bool {
	keywords := " " + strings.ToUpper(mysqlSQLKeywords(statement)) + " "
	for _, keyword := range mysqlConfirmationKeywords {
		if strings.Contains(keywords, " "+keyword+" ") {
			return true
		}
	}
	return false
}

func mysqlSQLKeywords(statement string) string {
	var result strings.Builder
	result.Grow(len(statement))
	for pos := 0; pos < len(statement); {
		switch {
		case statement[pos] == '\'' || statement[pos] == '"' || statement[pos] == '`':
			next, ok, ambiguous := skipMySQLQuoted(statement, pos)
			if !ok {
				return " UNTERMINATED_SQL "
			}
			if ambiguous {
				return " AMBIGUOUS_SQL "
			}
			result.WriteByte(' ')
			pos = next
		case statement[pos] == '$' && mysqlDollarDelimiter(statement, pos) != "":
			delimiter := mysqlDollarDelimiter(statement, pos)
			end := strings.Index(statement[pos+len(delimiter):], delimiter)
			if end < 0 {
				return " UNTERMINATED_SQL "
			}
			result.WriteByte(' ')
			pos += len(delimiter) + end + len(delimiter)
		case strings.HasPrefix(statement[pos:], "/*"):
			end := strings.Index(statement[pos+2:], "*/")
			if end < 0 {
				return " UNTERMINATED_SQL "
			}
			if strings.HasPrefix(statement[pos:], "/*!") || strings.HasPrefix(statement[pos:], "/*M!") {
				return " EXECUTABLE_COMMENT "
			}
			result.WriteByte(' ')
			pos += end + 4
		case statement[pos] == '#':
			end := strings.IndexByte(statement[pos:], '\n')
			if end < 0 {
				pos = len(statement)
				continue
			}
			result.WriteByte(' ')
			pos += end + 1
		case strings.HasPrefix(statement[pos:], "--"):
			rest := statement[pos+2:]
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\r' || rest[0] == '\n' {
				end := strings.IndexByte(rest, '\n')
				if end < 0 {
					pos = len(statement)
					continue
				}
				result.WriteByte(' ')
				pos += end + 3
			} else {
				result.WriteByte(statement[pos])
				pos++
			}
		default:
			if isMySQLWordByte(statement[pos]) {
				result.WriteByte(statement[pos])
			} else {
				result.WriteByte(' ')
			}
			pos++
		}
	}
	return strings.Join(strings.Fields(strings.ToUpper(result.String())), " ")
}

func isMySQLWordByte(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_'
}
