package dbclient

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func tokenize(command string) ([]string, error) {
	var tokens []string
	for pos := 0; pos < len(command); {
		for pos < len(command) {
			r, size := utf8.DecodeRuneInString(command[pos:])
			if !unicode.IsSpace(r) {
				break
			}
			pos += size
		}
		if pos == len(command) {
			break
		}

		var token strings.Builder
		var quote byte
		started := false
		for pos < len(command) {
			ch := command[pos]
			if quote != 0 {
				switch ch {
				case '\\':
					value, next, err := redisEscape(command, pos, quote)
					if err != nil {
						return nil, err
					}
					token.WriteString(value)
					pos = next
				case quote:
					quote = 0
					pos++
				default:
					token.WriteByte(ch)
					pos++
				}
				continue
			}

			r, size := utf8.DecodeRuneInString(command[pos:])
			if unicode.IsSpace(r) {
				break
			}
			switch ch {
			case '\'', '"':
				quote = ch
				started = true
				pos++
			case '\\':
				value, next, err := redisEscape(command, pos, 0)
				if err != nil {
					return nil, err
				}
				token.WriteString(value)
				started = true
				pos = next
			default:
				token.WriteByte(ch)
				started = true
				pos += size
			}
		}
		if quote != 0 {
			return nil, fmt.Errorf("dbclient: unterminated %q in Redis command", quote)
		}
		if started {
			tokens = append(tokens, token.String())
		}
	}
	return tokens, nil
}

func redisEscape(command string, pos int, quote byte) (string, int, error) {
	if pos+1 == len(command) {
		return "", pos, errors.New("dbclient: trailing backslash in Redis command")
	}
	next := command[pos+1]
	if quote == '\'' {
		if next == '\'' {
			return "'", pos + 2, nil
		}
		return "\\", pos + 1, nil
	}
	switch next {
	case 'a':
		return "\a", pos + 2, nil
	case 'b':
		return "\b", pos + 2, nil
	case 'n':
		return "\n", pos + 2, nil
	case 'r':
		return "\r", pos + 2, nil
	case 't':
		return "\t", pos + 2, nil
	case 'x':
		if pos+3 >= len(command) {
			return "", pos, errors.New("dbclient: incomplete hexadecimal escape in Redis command")
		}
		high, okHigh := redisHexDigit(command[pos+2])
		low, okLow := redisHexDigit(command[pos+3])
		if !okHigh || !okLow {
			return "", pos, errors.New("dbclient: invalid hexadecimal escape in Redis command")
		}
		return string([]byte{high<<4 | low}), pos + 4, nil
	default:
		return string(next), pos + 2, nil
	}
}

func redisHexDigit(ch byte) (byte, bool) {
	switch {
	case ch >= '0' && ch <= '9':
		return ch - '0', true
	case ch >= 'a' && ch <= 'f':
		return ch - 'a' + 10, true
	case ch >= 'A' && ch <= 'F':
		return ch - 'A' + 10, true
	default:
		return 0, false
	}
}
