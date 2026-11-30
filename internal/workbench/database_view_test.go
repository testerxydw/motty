package workbench

import (
	"encoding/hex"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"motty/internal/dbclient"
)

func TestDatabaseViewConditionsBuildLeftNestedSafeExpressions(t *testing.T) {
	columns := []string{"status", "name", "score", "odd`name"}
	conditions := []databaseFilterCondition{
		{enabled: true, column: "status", operator: "=", value: "active"},
		{enabled: true, column: "name", operator: "contains", value: "a!%_'中文\n", joiner: "OR"},
		{enabled: true, column: "score", operator: ">=", value: "1.25e2", joiner: "AND"},
		{enabled: true, column: "odd`name", operator: "IS NULL", joiner: "AND"},
	}
	got, err := databaseConditionsWhere(columns, conditions)
	if err != nil {
		t.Fatal(err)
	}
	literal := func(value string) string {
		return "CONVERT(0x" + hex.EncodeToString([]byte(value)) + " USING utf8mb4)"
	}
	termStatus := "CAST(`status` AS CHAR) = " + literal("active")
	termName := "CAST(`name` AS CHAR) LIKE CONCAT('%', " + literal("a!!!%!_'中文\n") + ", '%') ESCAPE '!'"
	termScore := "`score` >= 125"
	termNull := "`odd``name` IS NULL"
	want := " WHERE (((" + termStatus + " OR " + termName + ") AND " + termScore + ") AND " + termNull + ")"
	if got != want {
		t.Fatalf("conditions SQL = %q, want %q", got, want)
	}
	for _, value := range []string{"active", "a!%_'中文\n"} {
		if strings.Contains(got, value) {
			t.Fatalf("raw filter value %q entered SQL", value)
		}
	}
}

func TestDatabaseViewConditionOperatorsAndEmptyValues(t *testing.T) {
	columns := []string{"name", "created_at", "id"}
	tests := []struct {
		condition databaseFilterCondition
		want      string
	}{
		{databaseFilterCondition{enabled: true, column: "name", operator: "=", value: ""}, " WHERE CAST(`name` AS CHAR) = ''"},
		{databaseFilterCondition{enabled: true, column: "name", operator: "!=", value: "x"}, " WHERE CAST(`name` AS CHAR) != CONVERT(0x78 USING utf8mb4)"},
		{databaseFilterCondition{enabled: true, column: "name", operator: "not contains", value: "x"}, " WHERE NOT (CAST(`name` AS CHAR) LIKE CONCAT('%', CONVERT(0x78 USING utf8mb4), '%') ESCAPE '!')"},
		{databaseFilterCondition{enabled: true, column: "name", operator: "starts with", value: "x"}, " WHERE CAST(`name` AS CHAR) LIKE CONCAT(CONVERT(0x78 USING utf8mb4), '%') ESCAPE '!'"},
		{databaseFilterCondition{enabled: true, column: "name", operator: "ends with", value: "x"}, " WHERE CAST(`name` AS CHAR) LIKE CONCAT('%', CONVERT(0x78 USING utf8mb4)) ESCAPE '!'"},
		{databaseFilterCondition{enabled: true, column: "created_at", operator: "=", value: "2026-11-28"}, " WHERE CAST(`created_at` AS CHAR) = CONVERT(0x323032362d31312d3238 USING utf8mb4)"},
		{databaseFilterCondition{enabled: true, column: "id", operator: "IS NOT NULL", value: "ignored"}, " WHERE `id` IS NOT NULL"},
	}
	for _, test := range tests {
		got, err := databaseConditionsWhere(columns, []databaseFilterCondition{test.condition})
		if err != nil {
			t.Fatalf("%s: %v", test.condition.operator, err)
		}
		if got != test.want {
			t.Fatalf("%s SQL = %q, want %q", test.condition.operator, got, test.want)
		}
	}
}

func TestDatabaseViewConditionsValidateBoundariesAndDisabledDrafts(t *testing.T) {
	columns := []string{"id"}
	condition := databaseFilterCondition{enabled: true, column: "id", operator: ">", value: "1", joiner: "ignored"}
	conditions := make([]databaseFilterCondition, databaseMaxFilterConditions)
	for index := range conditions {
		conditions[index] = condition
		if index > 0 {
			conditions[index].joiner = "AND"
		}
	}
	if _, err := databaseConditionsWhere(columns, conditions); err != nil {
		t.Fatalf("20 conditions: %v", err)
	}
	conditions = append(conditions, condition)
	if _, err := databaseConditionsWhere(columns, conditions); !errors.Is(err, errDatabaseFilterLimit) {
		t.Fatalf("21 conditions error = %v", err)
	}
	invalid := []struct {
		condition databaseFilterCondition
		want      error
	}{
		{databaseFilterCondition{enabled: true, column: "", operator: "=", value: "x"}, errDatabaseFilterColumn},
		{databaseFilterCondition{enabled: true, column: "missing", operator: "=", value: "x"}, errDatabaseFilterColumn},
		{databaseFilterCondition{enabled: true, column: "id", operator: "", value: "x"}, errDatabaseFilterOperator},
		{databaseFilterCondition{enabled: true, column: "id", operator: ">", value: ""}, errDatabaseFilterNumber},
		{databaseFilterCondition{enabled: true, column: "id", operator: ">", value: "NaN"}, errDatabaseFilterNumber},
		{databaseFilterCondition{enabled: true, column: "id", operator: ">=", value: "+Inf"}, errDatabaseFilterNumber},
		{databaseFilterCondition{enabled: true, column: "id", operator: ">", value: "1x"}, errDatabaseFilterNumber},
	}
	for _, test := range invalid {
		if _, err := databaseConditionsWhere(columns, []databaseFilterCondition{test.condition}); !errors.Is(err, test.want) {
			t.Fatalf("condition %+v error = %v, want %v", test.condition, err, test.want)
		}
	}
	if _, err := databaseConditionsWhere(columns, []databaseFilterCondition{
		{enabled: true, column: "id", operator: "=", value: "1"},
		{enabled: true, column: "id", operator: "=", value: "2", joiner: "XOR"},
	}); !errors.Is(err, errDatabaseFilterJoiner) {
		t.Fatalf("invalid joiner error = %v", err)
	}
	got, err := databaseConditionsWhere(columns, []databaseFilterCondition{
		{enabled: false, column: "", operator: "bad", value: "", joiner: "bad"},
		{enabled: true, column: "id", operator: "IS NULL", joiner: "OR"},
	})
	if err != nil || got != " WHERE `id` IS NULL" {
		t.Fatalf("disabled draft SQL = %q, error %v", got, err)
	}
}

func TestDatabaseViewSortsValidateAndNormalize(t *testing.T) {
	columns := []string{"id", "select", "name"}
	sorts := []databaseSortSpec{
		{column: "select", descending: true},
		{column: "id"},
		{column: "name", descending: true},
	}
	got, err := databaseSortsOrder(columns, sorts)
	if err != nil || got != " ORDER BY `select` DESC, `id` ASC, `name` DESC" {
		t.Fatalf("sort SQL = %q, error %v", got, err)
	}
	for _, test := range []struct {
		sorts []databaseSortSpec
		want  error
	}{
		{append(append([]databaseSortSpec(nil), sorts...), databaseSortSpec{column: "id"}), errDatabaseSortLimit},
		{[]databaseSortSpec{{column: "missing"}}, errDatabaseSortColumn},
		{[]databaseSortSpec{{column: "id"}, {column: "id"}}, errDatabaseSortDuplicate},
	} {
		if _, err := databaseSortsOrder(columns, test.sorts); !errors.Is(err, test.want) {
			t.Fatalf("sort error = %v, want %v", err, test.want)
		}
	}
	normalized := databaseNormalizeSorts(columns, []databaseSortSpec{
		{column: "missing"}, {column: "id", descending: true}, {column: "id"}, {column: "name"}, {column: "select"}, {column: "select"},
	})
	want := []databaseSortSpec{{column: "id", descending: true}, {column: "name"}, {column: "select"}}
	if !reflect.DeepEqual(normalized, want) {
		t.Fatalf("normalized sorts = %+v, want %+v", normalized, want)
	}
	if got, err := databaseSortsOrder(columns, nil); err != nil || got != "" {
		t.Fatalf("empty sort SQL = %q, error %v", got, err)
	}
}

func TestDatabaseViewColumnNormalizationAndProjection(t *testing.T) {
	columns := []string{"id", "name", "email", "new_column"}
	view := databaseColumnView{
		columns: []databaseViewColumn{
			{name: "email", width: 220},
			{name: "id", width: -1, frozen: true},
			{name: "name", width: 999, hidden: true, frozen: true},
			{name: "gone", width: 180},
		},
		numberFormat: "invalid",
		dateFormat:   databaseDateFormatISO8601,
	}
	normalized := databaseNormalizeColumnView(columns, view)
	want := databaseColumnView{
		columns: []databaseViewColumn{
			{name: "email", width: 220},
			{name: "id", width: 80},
			{name: "name", width: 360, hidden: true},
			{name: "new_column"},
		},
		numberFormat: databaseNumberFormatRaw,
		dateFormat:   databaseDateFormatISO8601,
	}
	if !reflect.DeepEqual(normalized, want) {
		t.Fatalf("normalized view = %+v, want %+v", normalized, want)
	}
	indexes := databaseDisplayColumnIndexes(columns, view)
	if !reflect.DeepEqual(indexes, []int{2, 0, 3}) {
		t.Fatalf("display indexes = %v", indexes)
	}
	names := databaseDisplayColumnNames(columns, view)
	if !reflect.DeepEqual(names, []string{"email", "id", "new_column"}) {
		t.Fatalf("display names = %v", names)
	}
	rows := [][]string{{"1", "Alice", "a@example", "new"}}
	projected := databaseProjectRows(rows, indexes)
	if !reflect.DeepEqual(projected, [][]string{{"a@example", "1", "new"}}) {
		t.Fatalf("projected rows = %#v", projected)
	}
	if !reflect.DeepEqual(rows, [][]string{{"1", "Alice", "a@example", "new"}}) {
		t.Fatalf("projection modified raw rows: %#v", rows)
	}
	view.columns[0].hidden = true
	view.columns[1].hidden = true
	view.columns[2].hidden = true
	view.columns = append(view.columns, databaseViewColumn{name: "new_column", hidden: true})
	normalized = databaseNormalizeColumnView(columns, view)
	visible := 0
	for _, column := range normalized.columns {
		if !column.hidden {
			visible++
		}
	}
	if visible != 1 || normalized.columns[0].hidden {
		t.Fatalf("last visible column was not preserved: %+v", normalized.columns)
	}
}

func TestDatabaseViewColumnValidationAndClone(t *testing.T) {
	valid := databaseColumnView{
		columns: []databaseViewColumn{
			{name: "id", width: 80, frozen: true},
			{name: "name", width: 0, frozen: true},
			{name: "email", width: 360, hidden: true},
		},
		numberFormat: databaseNumberFormatGroup,
		dateFormat:   databaseDateFormatRaw,
	}
	if err := databaseValidateColumnView(valid); err != nil {
		t.Fatalf("valid view: %v", err)
	}
	clone := databaseCloneColumnView(valid)
	clone.columns[0].name = "changed"
	if valid.columns[0].name != "id" {
		t.Fatal("column view clone shared its slice")
	}
	invalid := []struct {
		view databaseColumnView
		want error
	}{
		{databaseColumnView{columns: make([]databaseViewColumn, databaseMaxViewColumns+1)}, errDatabaseViewColumns},
		{databaseColumnView{columns: []databaseViewColumn{{name: ""}}}, errDatabaseViewColumn},
		{databaseColumnView{columns: []databaseViewColumn{{name: "id"}, {name: "id"}}}, errDatabaseViewDuplicate},
		{databaseColumnView{columns: []databaseViewColumn{{name: "id", width: 79}}}, errDatabaseViewWidth},
		{databaseColumnView{columns: []databaseViewColumn{{name: "id", width: 361}}}, errDatabaseViewWidth},
		{databaseColumnView{columns: []databaseViewColumn{{name: "id", hidden: true}}}, errDatabaseViewHidden},
		{databaseColumnView{columns: []databaseViewColumn{{name: "id"}, {name: "name", frozen: true}}}, errDatabaseViewFrozen},
		{databaseColumnView{columns: []databaseViewColumn{{name: "id", hidden: true, frozen: true}}}, errDatabaseViewFrozen},
		{databaseColumnView{numberFormat: "invalid"}, errDatabaseViewFormat},
		{databaseColumnView{dateFormat: "invalid"}, errDatabaseViewFormat},
	}
	for _, test := range invalid {
		if err := databaseValidateColumnView(test.view); !errors.Is(err, test.want) {
			t.Fatalf("view %+v error = %v, want %v", test.view, err, test.want)
		}
	}
}

func TestDatabaseViewEscapesLikeWildcards(t *testing.T) {
	if got := databaseEscapeLikeValue("!%_"); got != "!!!%!_" {
		t.Fatalf("escaped LIKE value = %q", got)
	}
}

func TestDatabaseColumnViewsPersistAndDeleteWithProfile(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profile := databaseProfile{ID: "database_view_persist", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
	state.database.profiles = []databaseProfile{profile}
	view := databaseColumnView{
		columns: []databaseViewColumn{
			{name: "email", width: 220, frozen: true},
			{name: "id", width: 80},
			{name: "secret", hidden: true},
		},
		numberFormat: databaseNumberFormatGroup,
		dateFormat:   databaseDateFormatISO8601,
	}
	if !state.saveDatabaseColumnView(profile.ID, "app", "users", view, 100) {
		t.Fatal("valid column view was rejected")
	}
	restarted := newTestState(t, options)
	got := restarted.databaseColumnViewFor(profile.ID, "app", "users")
	if !reflect.DeepEqual(got, view) {
		t.Fatalf("restored view = %+v, want %+v", got, view)
	}
	got.columns[0].name = "changed"
	if again := restarted.databaseColumnViewFor(profile.ID, "app", "users"); again.columns[0].name != "email" {
		t.Fatal("column view lookup shared its stored slice")
	}
	snapshot := restarted.snapshot()
	snapshot.DatabaseColumnViews[0].Columns[0].Name = "snapshot-change"
	if restarted.database.columnViews[0].Columns[0].Name != "email" {
		t.Fatal("snapshot shared stored column view data")
	}
	restarted.deleteDatabaseProfile(profile.ID)
	if len(restarted.database.columnViews) != 0 {
		t.Fatalf("profile deletion left column views: %+v", restarted.database.columnViews)
	}
	if restarted := newTestState(t, options); len(restarted.database.columnViews) != 0 {
		t.Fatalf("deleted column views returned after restart: %+v", restarted.database.columnViews)
	}
}

func TestRestoreDatabaseColumnViewsRejectsDamageAndKeepsNewestPerProfile(t *testing.T) {
	state := &State{database: databaseState{profiles: []databaseProfile{
		{ID: "database_view_mysql", Kind: dbclient.MySQL},
		{ID: "database_view_redis", Kind: dbclient.Redis},
	}}}
	var saved []savedDatabaseColumnView
	for index := 0; index < databaseColumnViewsLimit+5; index++ {
		saved = append(saved, savedDatabaseColumnView{
			ProfileID: "database_view_mysql", Database: "app", Table: "table_" + strconv.Itoa(index),
			Columns: []savedDatabaseColumn{{Name: "id"}}, NumberFormat: databaseNumberFormatRaw,
			DateFormat: databaseDateFormatRaw, UpdatedAt: int64(index + 1),
		})
	}
	valid := saved[10]
	saved = append(saved,
		valid,
		savedDatabaseColumnView{ProfileID: "missing", Database: "app", Table: "users", Columns: []savedDatabaseColumn{{Name: "id"}}, UpdatedAt: 300},
		savedDatabaseColumnView{ProfileID: "database_view_redis", Database: "0", Table: "key", Columns: []savedDatabaseColumn{{Name: "id"}}, UpdatedAt: 300},
		savedDatabaseColumnView{ProfileID: "database_view_mysql", Database: "app", Table: "", Columns: []savedDatabaseColumn{{Name: "id"}}, UpdatedAt: 300},
		savedDatabaseColumnView{ProfileID: "database_view_mysql", Database: "app", Table: "bad_width", Columns: []savedDatabaseColumn{{Name: "id", Width: 79}}, UpdatedAt: 300},
		savedDatabaseColumnView{ProfileID: "database_view_mysql", Database: "app", Table: "bad_hidden", Columns: []savedDatabaseColumn{{Name: "id", Hidden: true}}, UpdatedAt: 300},
		savedDatabaseColumnView{ProfileID: "database_view_mysql", Database: "app", Table: "bad_utf8", Columns: []savedDatabaseColumn{{Name: string([]byte{0xff})}}, UpdatedAt: 300},
		savedDatabaseColumnView{ProfileID: "database_view_mysql", Database: "app", Table: "bad_time", Columns: []savedDatabaseColumn{{Name: "id"}}},
	)
	state.restoreDatabaseColumnViews(saved)
	if len(state.database.columnViews) != databaseColumnViewsLimit {
		t.Fatalf("restored view count = %d, want %d", len(state.database.columnViews), databaseColumnViewsLimit)
	}
	for _, entry := range state.database.columnViews {
		if entry.ProfileID != "database_view_mysql" || entry.UpdatedAt <= 5 {
			t.Fatalf("invalid or evicted view survived: %+v", entry)
		}
	}
	seen := make(map[databaseColumnViewKey]bool)
	for _, entry := range state.database.columnViews {
		key := savedDatabaseColumnViewKey(entry)
		if seen[key] {
			t.Fatalf("duplicate view survived: %+v", entry)
		}
		seen[key] = true
	}
	if state.databaseColumnViewFor("database_view_mysql", "app", "table_204").numberFormat != databaseNumberFormatRaw {
		t.Fatal("newest view was not restored")
	}
}

func TestDatabaseViewFormatsNumbersAndDatesWithoutChangingRawValues(t *testing.T) {
	for _, test := range []struct{ value, want string }{
		{"-1234567.50", "-1,234,567.50"},
		{"+1234", "+1,234"},
		{" 42 ", "42"},
		{"0.125", "0.125"},
		{"0012.30", "0,012.30"},
		{"1e6", "1e6"},
		{"NaN", "NaN"},
		{"12x", "12x"},
		{"", ""},
	} {
		if got := databaseGroupNumber(test.value); got != test.want {
			t.Errorf("group %q = %q, want %q", test.value, got, test.want)
		}
	}
	for _, test := range []struct{ value, want string }{
		{"2026-11-28 12:34:56.123456789", "2026-11-28T12:34:56.123456789Z"},
		{"2026-11-28T12:34:56+08:00", "2026-11-28T12:34:56+08:00"},
		{"2026-11-28", "2026-11-28T00:00:00Z"},
		{"2026-02-30", "2026-02-30"},
		{"not a date", "not a date"},
	} {
		if got := databaseISODate(test.value); got != test.want {
			t.Errorf("ISO date %q = %q, want %q", test.value, got, test.want)
		}
	}
	view := databaseColumnView{numberFormat: databaseNumberFormatGroup, dateFormat: databaseDateFormatISO8601}
	if got := databaseFormatDisplayValue("-1234", true, view); got != "NULL" {
		t.Fatalf("NULL display = %q", got)
	}
	if got := databaseFormatDisplayValue("-1234", false, view); got != "-1,234" {
		t.Fatalf("number display = %q", got)
	}
}

func TestDatabaseColumnWidthSlidersKeepDraftUntilViewChanges(t *testing.T) {
	w := &databaseWindow{
		resultColumns: []string{"id", "name"},
		resultView: databaseColumnView{columns: []databaseViewColumn{
			{name: "id", width: 80}, {name: "name", width: 200},
		}},
	}
	w.syncColumnWidthSliders(false)
	if len(w.columnWidthSliders) != 2 || w.columnWidthSliders[0].Value != 80 || w.columnWidthSliders[1].Value != 200 {
		t.Fatalf("initial sliders = %+v", w.columnWidthSliders)
	}
	w.columnWidthSliders[0].Value = 250
	w.syncColumnWidthSliders(false)
	if w.columnWidthSliders[0].Value != 250 {
		t.Fatalf("paint reset slider draft to %v", w.columnWidthSliders[0].Value)
	}
	w.resultView.columns[0].width = 120
	w.syncColumnWidthSliders(true)
	if w.columnWidthSliders[0].Value != 120 || w.columnWidthSliders[1].Value != 200 {
		t.Fatalf("view update did not refresh sliders: %+v", w.columnWidthSliders)
	}
}
