package api

import "testing"

func TestValidateID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		code string // "" means no error
	}{
		{"plain number", "123456789", ""},
		{"alphanumeric guide", "CM12345AB", ""},
		{"path traversal", "../../etc/passwd", ErrCodeInvalidID},
		{"question mark", "123?foo=bar", ErrCodeInvalidID},
		{"hash", "123#frag", ErrCodeInvalidID},
		{"percent encoding", "12%2e3", ErrCodeInvalidID},
		{"control char", "12\x003", ErrCodeInvalidControl},
		{"tab is allowed in text but is control for id", "12\t3", ErrCodeInvalidControl},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateID(tt.in, "numeroGuia")
			gotCode := ""
			if err != nil {
				gotCode = err.(*APIError).Code
			}
			if gotCode != tt.code {
				t.Errorf("ValidateID(%q) code = %q, want %q", tt.in, gotCode, tt.code)
			}
		})
	}
}

func TestValidateText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{"plain", "Calle 10 # 45-20", true},
		{"accents", "Bogotá — Cundinamarca", true},
		{"tab allowed", "a\tb", true},
		{"newline allowed", "line1\nline2", true},
		{"null byte rejected", "bad\x00", false},
		{"bell rejected", "bad\x07", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateText(tt.in, "contenido")
			if (err == nil) != tt.ok {
				t.Errorf("ValidateText(%q) err = %v, want ok=%v", tt.in, err, tt.ok)
			}
		})
	}
}

func TestValidateNumeric(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want int
		ok   bool
	}{
		{"plain", "484", 484, true},
		{"whitespace trimmed", " 170 ", 170, true},
		{"prefixed key", "id=123", 0, false},
		{"empty", "", 0, false},
		{"alpha", "abc", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateNumeric(tt.in, "codigoPais")
			if (err == nil) != tt.ok {
				t.Fatalf("ValidateNumeric(%q) err = %v, want ok=%v", tt.in, err, tt.ok)
			}
			if tt.ok && got != tt.want {
				t.Errorf("ValidateNumeric(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}
