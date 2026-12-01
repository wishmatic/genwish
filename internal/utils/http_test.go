package utils

import "testing"

func TestIsHTTP(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"an http URL", "http://example.com", true},
		{"an https URL", "https://example.com/path", true},
		{"a protocol-relative URL", "//example.com", false},
		{"a relative path", "/relative", false},
		{"a non-HTTP scheme", "ftp://example.com", false},
		{"an empty string", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsHTTP(tt.in); got != tt.want {
				t.Errorf("IsHTTP(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
