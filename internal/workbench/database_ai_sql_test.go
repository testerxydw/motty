package workbench

import "testing"

func TestDatabaseAISQLStatementStripsFences(t *testing.T) {
	cases := map[string]string{
		"```sql\nSELECT 1\n```":     "SELECT 1",
		"SELECT 2":                  "SELECT 2",
		"  ```\nSELECT 3\n```  ":    "SELECT 3",
		"```sql\r\nSELECT 4\r\n```": "SELECT 4",
	}
	for input, want := range cases {
		if got := databaseAISQLStatement(input); got != want {
			t.Fatalf("databaseAISQLStatement(%q) = %q, want %q", input, got, want)
		}
	}
}
