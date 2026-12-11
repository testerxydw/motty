package dbclient

import (
	"fmt"
	"sort"
	"strings"
)

var redisClientFields = []string{
	"id", "addr", "laddr", "fd", "name", "age", "idle", "flags", "db", "sub", "psub", "ssub",
	"multi", "qbuf", "qbuf-free", "argv-mem", "multi-mem", "rbs", "rbp", "obl", "oll", "omem",
	"tot-mem", "events", "cmd", "user", "redir", "resp", "lib-name", "lib-ver",
}

func ParseRedisClientList(result Result) (Result, error) {
	var lines []string
	for _, row := range result.Rows {
		for _, cell := range row {
			if cell != "" {
				lines = append(lines, strings.Split(cell, "\n")...)
			}
		}
	}
	records := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			records++
		}
	}
	parsed := make([]map[string]string, 0, min(len(lines), maxRedisRows))
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := make(map[string]string)
		for _, part := range strings.Fields(line) {
			key, value, ok := strings.Cut(part, "=")
			if !ok || key == "" {
				return Result{}, fmt.Errorf("dbclient: invalid Redis CLIENT LIST record %q", line)
			}
			fields[key] = value
		}
		parsed = append(parsed, fields)
		if len(parsed) == maxRedisRows {
			break
		}
	}
	columns := append([]string(nil), redisClientFields...)
	seen := make(map[string]bool, len(columns))
	for _, column := range columns {
		seen[column] = true
	}
	var extra []string
	for _, fields := range parsed {
		for key := range fields {
			if !seen[key] {
				seen[key] = true
				extra = append(extra, key)
			}
		}
	}
	sort.Strings(extra)
	columns = append(columns, extra...)
	out := Result{Columns: columns, Rows: make([][]string, 0, len(parsed)), Truncated: records > len(parsed)}
	for _, fields := range parsed {
		row := make([]string, len(columns))
		for index, column := range columns {
			row[index] = fields[column]
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
