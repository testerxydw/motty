package workbench

import "testing"

func TestDatabaseCompareRowsMarksChanges(t *testing.T) {
	left := [][]string{
		{"id", "int", "NO"},
		{"name", "varchar(20)", "YES"},
		{"old", "text", "YES"},
	}
	right := [][]string{
		{"id", "int", "NO"},
		{"name", "varchar(40)", "YES"},
		{"new", "text", "YES"},
	}
	diffs := databaseCompareRows(left, right)
	if len(diffs) != 3 {
		t.Fatalf("diff count = %d, want 3: %+v", len(diffs), diffs)
	}
	byName := make(map[string]databaseCompareDiff, len(diffs))
	for _, diff := range diffs {
		byName[diff.name] = diff
	}
	if _, ok := byName["id"]; ok {
		t.Fatal("identical column reported as a difference")
	}
	if byName["name"].change != databaseCompareChanged || byName["name"].left != "varchar(20) · YES" || byName["name"].right != "varchar(40) · YES" {
		t.Fatalf("changed column = %+v", byName["name"])
	}
	if byName["old"].change != databaseCompareOnlyLeft || byName["old"].right != "" {
		t.Fatalf("left-only column = %+v", byName["old"])
	}
	if byName["new"].change != databaseCompareOnlyRight || byName["new"].left != "" {
		t.Fatalf("right-only column = %+v", byName["new"])
	}
}
