package workbench

import (
	"strings"
	"testing"
)

// TestRedisTypeBadgeColorUnknownBlankAndDashStayGray 未知、空白与占位破折号都
// 映射灰色（键表 skip 空/—后，颜色层兜底仍是 muted，不落到任意彩色）。
func TestRedisTypeBadgeColorUnknownBlankAndDashStayGray(t *testing.T) {
	for _, kind := range []string{"", "   ", "—", "unknown", "BLOB", " module "} {
		if got := redisTypeBadgeColor(kind, &darkPalette); got != darkPalette.muted {
			t.Fatalf("kind %q color = %v, want the muted gray", kind, got)
		}
	}
}

func TestRedisTypeBadgeColorMapsAllKeyTypes(t *testing.T) {
	for kind, want := range redisTypeBadgeColors {
		if got := redisTypeBadgeColor(kind, &darkPalette); got != want {
			t.Fatalf("type %s color = %v, want %v", kind, got, want)
		}
		if got := redisTypeBadgeColor(strings.ToUpper(kind), &darkPalette); got != want {
			t.Fatalf("type %s color = %v, want %v", strings.ToUpper(kind), got, want)
		}
	}
	if got := redisTypeBadgeColor("unknown", &darkPalette); got != darkPalette.muted {
		t.Fatalf("unknown type color = %v, want the muted gray", got)
	}
	if got := redisTypeBadgeColor("  hash ", &darkPalette); got != redisTypeBadgeColors["hash"] {
		t.Fatalf("padded type color = %v, want %v", got, redisTypeBadgeColors["hash"])
	}
}
