package workbench

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"motty/internal/dbclient"
)

const (
	databaseMaxFilterConditions = 20
	databaseMaxSorts            = 3
	databaseMaxViewColumns      = 500
	databaseMinColumnWidth      = 80
	databaseMaxColumnWidth      = 360
	databaseMaxColumnNameBytes  = 255
	databaseColumnViewsLimit    = 200

	databaseNumberFormatRaw   = "raw"
	databaseNumberFormatGroup = "grouped"
	databaseDateFormatRaw     = "raw"
	databaseDateFormatISO8601 = "iso8601"
)

var (
	errDatabaseFilterLimit    = errors.New("database filter condition limit exceeded")
	errDatabaseFilterColumn   = errors.New("database filter column is unknown")
	errDatabaseFilterOperator = errors.New("database filter operator is invalid")
	errDatabaseFilterJoiner   = errors.New("database filter joiner is invalid")
	errDatabaseFilterNumber   = errors.New("database filter value is not a finite number")
	errDatabaseSortLimit      = errors.New("database sort limit exceeded")
	errDatabaseSortColumn     = errors.New("database sort column is unknown")
	errDatabaseSortDuplicate  = errors.New("database sort column is duplicated")
	errDatabaseViewColumns    = errors.New("database column view has too many columns")
	errDatabaseViewColumn     = errors.New("database column view column is invalid")
	errDatabaseViewDuplicate  = errors.New("database column view column is duplicated")
	errDatabaseViewWidth      = errors.New("database column view width is invalid")
	errDatabaseViewFormat     = errors.New("database column view format is invalid")
	errDatabaseViewHidden     = errors.New("database column view hides every column")
	errDatabaseViewFrozen     = errors.New("database column view frozen columns are not a visible prefix")
)

type databaseFilterCondition struct {
	enabled  bool
	column   string
	operator string
	value    string
	joiner   string
}

type databaseSortSpec struct {
	column     string
	descending bool
}

type databaseViewColumn struct {
	name   string
	width  int
	hidden bool
	frozen bool
}

type databaseColumnView struct {
	columns      []databaseViewColumn
	numberFormat string
	dateFormat   string
}

type savedDatabaseColumn struct {
	Name   string `json:"name"`
	Width  int    `json:"width,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Frozen bool   `json:"frozen,omitempty"`
}

type savedDatabaseColumnView struct {
	ProfileID    string                `json:"profile_id"`
	Database     string                `json:"database"`
	Table        string                `json:"table"`
	Columns      []savedDatabaseColumn `json:"columns"`
	NumberFormat string                `json:"number_format,omitempty"`
	DateFormat   string                `json:"date_format,omitempty"`
	UpdatedAt    int64                 `json:"updated_at"`
}

type databaseColumnViewKey struct {
	profileID string
	database  string
	table     string
}

func databaseConditionsWhere(columns []string, conditions []databaseFilterCondition) (string, error) {
	if len(conditions) > databaseMaxFilterConditions {
		return "", errDatabaseFilterLimit
	}
	known := databaseKnownColumns(columns)
	expression := ""
	emitted := 0
	for index, condition := range conditions {
		if !condition.enabled {
			continue
		}
		if condition.column == "" || !known[condition.column] {
			return "", fmt.Errorf("%w: %q", errDatabaseFilterColumn, condition.column)
		}
		term, err := databaseConditionExpression(condition)
		if err != nil {
			return "", err
		}
		if emitted == 0 {
			expression = term
			emitted++
			continue
		}
		joiner := strings.ToUpper(strings.TrimSpace(condition.joiner))
		if joiner != "AND" && joiner != "OR" {
			return "", fmt.Errorf("%w: %q", errDatabaseFilterJoiner, condition.joiner)
		}
		if index == 0 {
			joiner = "AND"
		}
		expression = "(" + expression + " " + joiner + " " + term + ")"
		emitted++
	}
	if expression == "" {
		return "", nil
	}
	return " WHERE " + expression, nil
}

func databaseConditionExpression(condition databaseFilterCondition) (string, error) {
	column := quoteMySQLIdentifier(condition.column)
	switch condition.operator {
	case "IS NULL":
		return column + " IS NULL", nil
	case "IS NOT NULL":
		return column + " IS NOT NULL", nil
	case "=", "!=", "contains", "not contains", "starts with", "ends with":
		value := databaseSafeUTF8Literal(condition.value)
		likeValue := databaseSafeUTF8Literal(databaseEscapeLikeValue(condition.value))
		textColumn := "CAST(" + column + " AS CHAR)"
		switch condition.operator {
		case "=":
			return textColumn + " = " + value, nil
		case "!=":
			return textColumn + " != " + value, nil
		case "contains":
			return textColumn + " LIKE CONCAT('%', " + likeValue + ", '%') ESCAPE '!'", nil
		case "not contains":
			return "NOT (" + textColumn + " LIKE CONCAT('%', " + likeValue + ", '%') ESCAPE '!')", nil
		case "starts with":
			return textColumn + " LIKE CONCAT(" + likeValue + ", '%') ESCAPE '!'", nil
		default:
			return textColumn + " LIKE CONCAT('%', " + likeValue + ") ESCAPE '!'", nil
		}
	case ">", ">=", "<", "<=":
		value, err := strconv.ParseFloat(strings.TrimSpace(condition.value), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return "", fmt.Errorf("%w: %q", errDatabaseFilterNumber, condition.value)
		}
		return column + " " + condition.operator + " " + strconv.FormatFloat(value, 'g', -1, 64), nil
	default:
		return "", fmt.Errorf("%w: %q", errDatabaseFilterOperator, condition.operator)
	}
}

func databaseKnownColumns(columns []string) map[string]bool {
	known := make(map[string]bool, len(columns))
	for _, column := range columns {
		if column != "" {
			known[column] = true
		}
	}
	return known
}

func databaseSafeUTF8Literal(value string) string {
	if value == "" {
		return "''"
	}
	return "CONVERT(0x" + hex.EncodeToString([]byte(value)) + " USING utf8mb4)"
}

func databaseEscapeLikeValue(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

func databaseSortsOrder(columns []string, sorts []databaseSortSpec) (string, error) {
	if len(sorts) > databaseMaxSorts {
		return "", errDatabaseSortLimit
	}
	known := databaseKnownColumns(columns)
	seen := make(map[string]bool, len(sorts))
	parts := make([]string, 0, len(sorts))
	for _, sort := range sorts {
		if sort.column == "" || !known[sort.column] {
			return "", fmt.Errorf("%w: %q", errDatabaseSortColumn, sort.column)
		}
		if seen[sort.column] {
			return "", fmt.Errorf("%w: %q", errDatabaseSortDuplicate, sort.column)
		}
		seen[sort.column] = true
		direction := "ASC"
		if sort.descending {
			direction = "DESC"
		}
		parts = append(parts, quoteMySQLIdentifier(sort.column)+" "+direction)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
}

func databaseNormalizeSorts(columns []string, sorts []databaseSortSpec) []databaseSortSpec {
	known := databaseKnownColumns(columns)
	normalized := make([]databaseSortSpec, 0, min(len(sorts), databaseMaxSorts))
	seen := make(map[string]bool, len(sorts))
	for _, sort := range sorts {
		if len(normalized) == databaseMaxSorts {
			break
		}
		if sort.column == "" || !known[sort.column] || seen[sort.column] {
			continue
		}
		seen[sort.column] = true
		normalized = append(normalized, sort)
	}
	return normalized
}

func databaseDefaultColumnView(columns []string) databaseColumnView {
	view := databaseColumnView{
		columns:      make([]databaseViewColumn, 0, min(len(columns), databaseMaxViewColumns)),
		numberFormat: databaseNumberFormatRaw,
		dateFormat:   databaseDateFormatRaw,
	}
	for _, column := range columns {
		if len(view.columns) == databaseMaxViewColumns {
			break
		}
		if column != "" {
			view.columns = append(view.columns, databaseViewColumn{name: column})
		}
	}
	return view
}

func databaseNormalizeColumnView(columns []string, view databaseColumnView) databaseColumnView {
	known := databaseKnownColumns(columns)
	normalized := databaseColumnView{
		columns:      make([]databaseViewColumn, 0, min(len(columns), databaseMaxViewColumns)),
		numberFormat: databaseNormalizeNumberFormat(view.numberFormat),
		dateFormat:   databaseNormalizeDateFormat(view.dateFormat),
	}
	added := make(map[string]bool, len(columns))
	appendColumn := func(column databaseViewColumn) {
		if len(normalized.columns) == databaseMaxViewColumns || added[column.name] {
			return
		}
		if column.width != 0 {
			column.width = max(databaseMinColumnWidth, min(databaseMaxColumnWidth, column.width))
		}
		normalized.columns = append(normalized.columns, column)
		added[column.name] = true
	}
	for _, column := range view.columns {
		if known[column.name] {
			appendColumn(column)
		}
	}
	for _, name := range columns {
		if name != "" && !added[name] {
			appendColumn(databaseViewColumn{name: name})
		}
	}
	visible := 0
	for _, column := range normalized.columns {
		if !column.hidden {
			visible++
		}
	}
	if visible == 0 && len(normalized.columns) > 0 {
		normalized.columns[0].hidden = false
	}
	frozen := 0
	for frozen < len(normalized.columns) && normalized.columns[frozen].frozen && !normalized.columns[frozen].hidden {
		frozen++
	}
	for index := range normalized.columns {
		normalized.columns[index].frozen = index < frozen
	}
	return normalized
}

func databaseValidateColumnView(view databaseColumnView) error {
	if len(view.columns) > databaseMaxViewColumns {
		return errDatabaseViewColumns
	}
	seen := make(map[string]bool, len(view.columns))
	visible := 0
	frozenEnded := false
	for _, column := range view.columns {
		if column.name == "" || len([]byte(column.name)) > databaseMaxColumnNameBytes || !utf8.ValidString(column.name) {
			return fmt.Errorf("%w: %q", errDatabaseViewColumn, column.name)
		}
		if seen[column.name] {
			return fmt.Errorf("%w: %q", errDatabaseViewDuplicate, column.name)
		}
		seen[column.name] = true
		if column.width != 0 && (column.width < databaseMinColumnWidth || column.width > databaseMaxColumnWidth) {
			return fmt.Errorf("%w: %d", errDatabaseViewWidth, column.width)
		}
		if !column.hidden {
			visible++
		}
		if column.frozen {
			if column.hidden || frozenEnded {
				return errDatabaseViewFrozen
			}
		} else {
			frozenEnded = true
		}
	}
	if len(view.columns) > 0 && visible == 0 {
		return errDatabaseViewHidden
	}
	if _, err := databaseValidateNumberFormat(view.numberFormat); err != nil {
		return err
	}
	if _, err := databaseValidateDateFormat(view.dateFormat); err != nil {
		return err
	}
	return nil
}

func databaseNormalizeNumberFormat(format string) string {
	if format == databaseNumberFormatGroup {
		return format
	}
	return databaseNumberFormatRaw
}

func databaseNormalizeDateFormat(format string) string {
	if format == databaseDateFormatISO8601 {
		return format
	}
	return databaseDateFormatRaw
}

func databaseValidateNumberFormat(format string) (string, error) {
	switch format {
	case "", databaseNumberFormatRaw:
		return databaseNumberFormatRaw, nil
	case databaseNumberFormatGroup:
		return format, nil
	default:
		return "", fmt.Errorf("%w: %q", errDatabaseViewFormat, format)
	}
}

func databaseValidateDateFormat(format string) (string, error) {
	switch format {
	case "", databaseDateFormatRaw:
		return databaseDateFormatRaw, nil
	case databaseDateFormatISO8601:
		return format, nil
	default:
		return "", fmt.Errorf("%w: %q", errDatabaseViewFormat, format)
	}
}

func databaseDisplayColumnIndexes(columns []string, view databaseColumnView) []int {
	normalized := databaseNormalizeColumnView(columns, view)
	positions := make(map[string]int, len(columns))
	for index, column := range columns {
		if column != "" {
			if _, ok := positions[column]; !ok {
				positions[column] = index
			}
		}
	}
	indexes := make([]int, 0, len(normalized.columns))
	for _, column := range normalized.columns {
		if !column.hidden {
			indexes = append(indexes, positions[column.name])
		}
	}
	return indexes
}

func databaseDisplayColumnNames(columns []string, view databaseColumnView) []string {
	normalized := databaseNormalizeColumnView(columns, view)
	names := make([]string, 0, len(normalized.columns))
	for _, column := range normalized.columns {
		if !column.hidden {
			names = append(names, column.name)
		}
	}
	return names
}

func databaseProjectRows(rows [][]string, indexes []int) [][]string {
	projected := make([][]string, len(rows))
	for row, values := range rows {
		projected[row] = make([]string, len(indexes))
		for column, index := range indexes {
			if index >= 0 && index < len(values) {
				projected[row][column] = values[index]
			}
		}
	}
	return projected
}

func databaseCloneColumnView(view databaseColumnView) databaseColumnView {
	view.columns = slices.Clone(view.columns)
	return view
}

func databaseFormatDisplayValue(value string, null bool, view databaseColumnView) string {
	if null {
		return "NULL"
	}
	if view.numberFormat == databaseNumberFormatGroup {
		value = databaseGroupNumber(value)
	}
	if view.dateFormat == databaseDateFormatISO8601 {
		value = databaseISODate(value)
	}
	return value
}

func databaseGroupNumber(value string) string {
	trimmed := strings.TrimSpace(value)
	number, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || strings.ContainsAny(trimmed, "eE") {
		return value
	}
	sign := ""
	if strings.HasPrefix(trimmed, "+") || strings.HasPrefix(trimmed, "-") {
		sign, trimmed = trimmed[:1], trimmed[1:]
	}
	integer, fraction, _ := strings.Cut(trimmed, ".")
	if integer == "" || strings.IndexFunc(integer, func(ch rune) bool { return ch < '0' || ch > '9' }) >= 0 ||
		fraction != "" && strings.IndexFunc(fraction, func(ch rune) bool { return ch < '0' || ch > '9' }) >= 0 {
		return value
	}
	var grouped strings.Builder
	grouped.WriteString(sign)
	for index, ch := range integer {
		if index > 0 && (len(integer)-index)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(ch)
	}
	if fraction != "" {
		grouped.WriteByte('.')
		grouped.WriteString(fraction)
	}
	return grouped.String()
}

func databaseISODate(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05", "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format(time.RFC3339Nano)
		}
	}
	return value
}

func databaseAutoColumnWidth(name string, rows [][]string, column int) int {
	width := utf8.RuneCountInString(name)
	for _, row := range rows {
		if column < len(row) {
			width = max(width, utf8.RuneCountInString(row[column]))
		}
	}
	return max(databaseMinColumnWidth, min(databaseMaxColumnWidth, width*8+28))
}

func savedDatabaseColumnViewKey(entry savedDatabaseColumnView) databaseColumnViewKey {
	return databaseColumnViewKey{profileID: entry.ProfileID, database: entry.Database, table: entry.Table}
}

func databaseColumnViewToSaved(entry databaseColumnViewKey, view databaseColumnView, updatedAt int64) savedDatabaseColumnView {
	saved := savedDatabaseColumnView{
		ProfileID: entry.profileID, Database: entry.database, Table: entry.table,
		NumberFormat: view.numberFormat, DateFormat: view.dateFormat, UpdatedAt: updatedAt,
		Columns: make([]savedDatabaseColumn, len(view.columns)),
	}
	for index, column := range view.columns {
		saved.Columns[index] = savedDatabaseColumn{Name: column.name, Width: column.width, Hidden: column.hidden, Frozen: column.frozen}
	}
	return saved
}

func databaseColumnViewFromSaved(saved savedDatabaseColumnView) databaseColumnView {
	view := databaseColumnView{
		columns:      make([]databaseViewColumn, len(saved.Columns)),
		numberFormat: saved.NumberFormat, dateFormat: saved.DateFormat,
	}
	for index, column := range saved.Columns {
		view.columns[index] = databaseViewColumn{name: column.Name, width: column.Width, hidden: column.Hidden, frozen: column.Frozen}
	}
	return view
}

func (state *State) databaseColumnViewFor(profileID, database, table string) databaseColumnView {
	key := databaseColumnViewKey{profileID: profileID, database: database, table: table}
	for _, entry := range state.database.columnViews {
		if savedDatabaseColumnViewKey(entry) == key {
			return databaseColumnViewFromSaved(entry)
		}
	}
	return databaseColumnView{}
}

func (state *State) saveDatabaseColumnView(profileID, database, table string, view databaseColumnView, updatedAt int64) bool {
	key := databaseColumnViewKey{profileID: profileID, database: database, table: table}
	profile, ok := state.databaseProfileByID(profileID)
	if !ok || profile.Kind != dbclient.MySQL || database == "" || table == "" || updatedAt <= 0 ||
		len([]byte(database)) > databaseMaxColumnNameBytes || len([]byte(table)) > databaseMaxColumnNameBytes ||
		!utf8.ValidString(database) || !utf8.ValidString(table) || databaseValidateColumnView(view) != nil {
		return false
	}
	numberFormat, _ := databaseValidateNumberFormat(view.numberFormat)
	dateFormat, _ := databaseValidateDateFormat(view.dateFormat)
	view = databaseCloneColumnView(view)
	view.numberFormat, view.dateFormat = numberFormat, dateFormat
	entry := databaseColumnViewToSaved(key, view, updatedAt)
	state.database.columnViews = slices.DeleteFunc(state.database.columnViews, func(have savedDatabaseColumnView) bool {
		return savedDatabaseColumnViewKey(have) == key
	})
	state.database.columnViews = append(state.database.columnViews, entry)
	state.trimDatabaseColumnViews(profileID)
	state.save()
	return true
}

func (state *State) trimDatabaseColumnViews(profileID string) {
	indexes := make([]int, 0, databaseColumnViewsLimit+1)
	for index, entry := range state.database.columnViews {
		if entry.ProfileID == profileID {
			indexes = append(indexes, index)
		}
	}
	for len(indexes) > databaseColumnViewsLimit {
		oldest := 0
		for candidate := 1; candidate < len(indexes); candidate++ {
			if state.database.columnViews[indexes[candidate]].UpdatedAt < state.database.columnViews[indexes[oldest]].UpdatedAt {
				oldest = candidate
			}
		}
		remove := indexes[oldest]
		state.database.columnViews = slices.Delete(state.database.columnViews, remove, remove+1)
		indexes = slices.Delete(indexes, oldest, oldest+1)
		for index := range indexes {
			if indexes[index] > remove {
				indexes[index]--
			}
		}
	}
}

func (state *State) restoreDatabaseColumnViews(saved []savedDatabaseColumnView) {
	state.database.columnViews = nil
	seen := make(map[databaseColumnViewKey]bool)
	for _, entry := range saved {
		key := savedDatabaseColumnViewKey(entry)
		profile, ok := state.databaseProfileByID(entry.ProfileID)
		if !ok || profile.Kind != dbclient.MySQL || seen[key] || entry.Database == "" || entry.Table == "" ||
			entry.UpdatedAt <= 0 || len([]byte(entry.Database)) > databaseMaxColumnNameBytes ||
			len([]byte(entry.Table)) > databaseMaxColumnNameBytes || !utf8.ValidString(entry.Database) ||
			!utf8.ValidString(entry.Table) || databaseValidateColumnView(databaseColumnViewFromSaved(entry)) != nil {
			continue
		}
		view := databaseColumnViewFromSaved(entry)
		view.numberFormat, _ = databaseValidateNumberFormat(view.numberFormat)
		view.dateFormat, _ = databaseValidateDateFormat(view.dateFormat)
		entry = databaseColumnViewToSaved(key, view, entry.UpdatedAt)
		state.database.columnViews = append(state.database.columnViews, entry)
		seen[key] = true
	}
	for _, profile := range state.database.profiles {
		state.trimDatabaseColumnViews(profile.ID)
	}
}

func cloneSavedDatabaseColumnViews(views []savedDatabaseColumnView) []savedDatabaseColumnView {
	cloned := slices.Clone(views)
	for index := range cloned {
		cloned[index].Columns = slices.Clone(cloned[index].Columns)
	}
	return cloned
}
