package workbench

import (
	"fmt"
	"testing"
)

func TestDatabaseRedisMonitorRingBufferKeepsNewestLines(t *testing.T) {
	monitor := &databaseRedisMonitor{}
	total := databaseRedisMonitorCapacity + 2
	for index := 0; index < total; index++ {
		monitor.append(fmt.Sprintf("line-%d", index))
	}
	if got := monitor.total(); got != databaseRedisMonitorCapacity {
		t.Fatalf("buffer length = %d, want %d", got, databaseRedisMonitorCapacity)
	}
	lines := monitor.tail(databaseRedisMonitorCapacity)
	if len(lines) != databaseRedisMonitorCapacity {
		t.Fatalf("tail length = %d", len(lines))
	}
	if lines[0] != "line-2" || lines[len(lines)-1] != fmt.Sprintf("line-%d", total-1) {
		t.Fatalf("tail = %q ... %q", lines[0], lines[len(lines)-1])
	}
	monitor.clear()
	if monitor.total() != 0 || len(monitor.tail(10)) != 0 {
		t.Fatal("clear kept lines")
	}
}
