package emailvalidator

import (
	"testing"
)

func TestIsPersonalEmail(t *testing.T) {
	tests := []struct {
		email    string
		expected bool
	}{
		{"user@gmail.com", true},
		{"user@googlemail.com", true},
		{"user@yahoo.com", true},
		{"user@hotmail.com", true},
		{"user@outlook.com", true},
		{"user@icloud.com", true},
		{"user@proton.me", true},
		{"user@protonmail.com", true},
		{"user@hey.com", true},
		{"user@mailinator.com", true},
		{"user@COMPANY.COM", false},
		{"john.doe@acmecorp.io", false},
		{"alex@startup.tech", false},
		{"invalid-email", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			got := IsPersonalEmail(tt.email)
			if got != tt.expected {
				t.Errorf("IsPersonalEmail(%q) = %v; want %v", tt.email, got, tt.expected)
			}
		})
	}
}
