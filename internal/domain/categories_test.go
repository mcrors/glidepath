package domain

import "testing"

func TestTargetTotalBP(t *testing.T) {
	tests := []struct {
		targets []int64
		want    int64
	}{
		{nil, 0},
		{[]int64{6000, 1500, 2500}, 10000},
		{[]int64{6000, 1500, 2000}, 9500},
	}
	for _, tt := range tests {
		var cs []Category
		for _, bp := range tt.targets {
			cs = append(cs, Category{TargetBP: bp})
		}
		if got := TargetTotalBP(cs); got != tt.want {
			t.Errorf("TargetTotalBP(%v) = %d, want %d", tt.targets, got, tt.want)
		}
	}
}
