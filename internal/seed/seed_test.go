package seed

import "testing"

func TestFixed(t *testing.T) {
	tests := []struct {
		text   string
		places int
		want   int64
		ok     bool
	}{
		{"8.5", 4, 85000, true},
		{"0.02", 4, 200, true},
		{"400", 2, 40000, true},
		{"3350", 0, 3350, true},
		{"1.005", 2, 0, false},
		{"-5", 2, 0, false},
		{"", 2, 0, false},
		{"abc", 2, 0, false},
	}
	for _, tt := range tests {
		got, err := fixed(tt.text, tt.places)
		if got != tt.want || (err == nil) != tt.ok {
			t.Errorf("fixed(%q, %d) = %d, %v", tt.text, tt.places, got, err)
		}
	}
}

// The first outputs of SplitMix64 for seed 0, as published with the algorithm.
func TestRandomIsSplitMix64(t *testing.T) {
	var r random
	for _, want := range []uint64{0xe220a8397b1dcdaf, 0x6e789e6aa1b965f4, 0x06c45d188009454f} {
		if got := r.next(); got != want {
			t.Errorf("got %x, want %x", got, want)
		}
	}
}
