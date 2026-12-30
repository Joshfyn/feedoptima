package main

import "testing"

func TestListenAddr(t *testing.T) {
	tests := []struct {
		host, port, want string
		wantErr          bool
	}{
		{"", "", "127.0.0.1:8080", false},
		{"0.0.0.0", "9000", "0.0.0.0:9000", false},
		{"", "abc", "", true},
		{"", "0", "", true},
		{"", "65536", "", true},
	}
	for _, tt := range tests {
		got, err := listenAddr(tt.host, tt.port)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("listenAddr(%q, %q) = %q, %v", tt.host, tt.port, got, err)
		}
	}
}
