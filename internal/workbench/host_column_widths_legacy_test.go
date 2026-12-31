package workbench

import (
	"encoding/json"
	"testing"
)

func TestHostColumnWidthsFromFewerColumnsAreIgnored(t *testing.T) {
	// The reporter's stale six-value fit list: it names every column the old
	// header had, but this build shows the account column too.
	var fits hostColumnWidths
	if err := json.Unmarshal([]byte("[271,110.21484,68,68,285.6504,0]"), &fits); err != nil {
		t.Fatal(err)
	}
	if fits != (hostColumnWidths{}) {
		t.Fatalf("a six-value list was kept: %v", fits)
	}

	// A savedState carrying it restores an empty preference, so a drag lands in
	// the widths the user sees.
	saved, err := json.Marshal(savedState{HostColumnFits: mustDecodeWidths(t, "[271,110.21484,68,68,285.6504,0]")})
	_ = saved
	if err != nil {
		t.Fatal(err)
	}
	var state savedState
	if err := json.Unmarshal(mustEncode(t, map[string]any{"host_column_fits": []float64{271, 110.21484, 68, 68, 285.6504, 0}}), &state); err != nil {
		t.Fatal(err)
	}
	if state.HostColumnFits != (hostColumnWidths{}) {
		t.Fatalf("savedState kept the short list: %v", state.HostColumnFits)
	}

	// The current column count decodes as before.
	var kept hostColumnWidths
	if err := json.Unmarshal([]byte("[0,300,68,190,198,124,110]"), &kept); err != nil {
		t.Fatal(err)
	}
	if kept != (hostColumnWidths{0, 300, 68, 190, 198, 124, 110}) {
		t.Fatalf("a full list was changed: %v", kept)
	}

	// A malformed element still fails the decode.
	var bad hostColumnWidths
	if err := json.Unmarshal([]byte(`[0,"x",0,0,0,0,0]`), &bad); err == nil {
		t.Fatal("a malformed element was accepted")
	}
}

func mustDecodeWidths(t *testing.T, raw string) hostColumnWidths {
	t.Helper()
	var w hostColumnWidths
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatal(err)
	}
	return w
}

func mustEncode(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
