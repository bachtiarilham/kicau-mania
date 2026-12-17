package mediamtx

import (
	"fmt"
	"testing"
	"time"
)

func TestDecodeRecoveryRequiresTwoSustainedSourceBursts(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		second    func(int) string
		recoverAt int
	}{
		{
			name: "incident pattern",
			second: func(second int) string {
				return fmt.Sprintf("%d decode errors", 43+83*(second%2))
			},
			recoverAt: 20,
		},
		{
			name: "background warnings",
			second: func(second int) string {
				if second%5 == 0 {
					return "2 decode errors"
				}
				return ""
			},
			recoverAt: -1,
		},
		{
			name: "isolated spikes",
			second: func(second int) string {
				if second%4 == 0 {
					return "130 decode errors"
				}
				return ""
			},
			recoverAt: -1,
		},
		{
			name: "source reconnect clears burst",
			second: func(second int) string {
				if second == 12 {
					return "stopped: an error occurred"
				}
				return "130 decode errors"
			},
			recoverAt: -1,
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			r := decodeRecovery{bursts: make(map[string]decodeBurst)}
			start := time.Now()
			for second := 0; second <= 25; second++ {
				at := start.Add(time.Duration(second) * time.Second)
				_, other := r.observe(at, "2026/12/17 08:26:01 WAR [path arena-overview] [RTSP source] 122 decode errors")
				if other != "" {
					t.Fatalf("unexpected recovery before second source report at %ds", second)
				}
				message := scenario.second(second)
				first, other := r.observe(at, "2026/12/17 08:26:01 WAR [path gantangan02] [RTSP source] "+message)
				if other != "" {
					if second != scenario.recoverAt || first != "gantangan02" || other != "arena-overview" {
						t.Fatalf("unexpected recovery at %ds with paths %q and %q", second, first, other)
					}
					return
				}
			}
			if scenario.recoverAt >= 0 {
				t.Fatal("sustained warnings did not trigger recovery")
			}
		})
	}
}

func TestMediaMTXLoggerCombinesSplitLines(t *testing.T) {
	writer := &mediaMTXLogger{recovery: decodeRecovery{bursts: make(map[string]decodeBurst)}}
	for _, chunk := range []string{
		"2026/12/17 08:26:01 WAR [path arena-overview] [RT",
		"SP source] 122 decode errors\r\n",
	} {
		n, err := writer.Write([]byte(chunk))
		if n != len(chunk) || err != nil {
			t.Fatalf("write returned %d, %v", n, err)
		}
	}
	if writer.recovery.bursts["arena-overview"].last.IsZero() {
		t.Fatal("split warning was not processed")
	}
}
