package config

import (
	"math"
	"testing"
)

func TestNearlyFull(t *testing.T) {
	for _, c := range []struct {
		used, quota int64
		want        bool
	}{
		{0, 0, false},
		{1 << 40, 0, false}, // no quota: never full
		{899, 1000, false},
		{900, 1000, true},
		{1000, 1000, true},
		{1200, 1000, true},
		{94, 105, false}, // 90 % of 105 is 94.5
		{95, 105, true},
		{math.MaxInt64 / 10 * 9, math.MaxInt64, false},
		{math.MaxInt64 - 1, math.MaxInt64, true},
	} {
		if got := NearlyFull(c.used, c.quota); got != c.want {
			t.Errorf("NearlyFull(%d, %d) = %v, want %v", c.used, c.quota, got, c.want)
		}
	}
}

func TestRoomAgain(t *testing.T) {
	for _, c := range []struct {
		used, quota int64
		want        bool
	}{
		{1 << 40, 0, true}, // quota removed
		{849, 1000, true},
		{850, 1000, false},
		{899, 1000, false}, // below the mark but not clearly: still told
		{950, 1000, false},
	} {
		if got := RoomAgain(c.used, c.quota); got != c.want {
			t.Errorf("RoomAgain(%d, %d) = %v, want %v", c.used, c.quota, got, c.want)
		}
	}
}
