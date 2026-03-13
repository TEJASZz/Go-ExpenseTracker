package domain

import "testing"

func TestParseAmount(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{name: "whole number", input: "123", want: 12300},
		{name: "two decimals", input: "123.45", want: 12345},
		{name: "single decimal", input: "99.9", want: 9990},
		{name: "leading zeros", input: "001.05", want: 105},
		{name: "zero rejected", input: "0", wantErr: true},
		{name: "negative rejected", input: "-10", wantErr: true},
		{name: "too many decimals rejected", input: "12.345", wantErr: true},
		{name: "alpha rejected", input: "abc", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAmount(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tt.input)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Fatalf("expected %d, got %d", tt.want, got)
			}
		})
	}
}

func TestFormatAmount(t *testing.T) {
	got := FormatAmount(12345)
	if got != "123.45" {
		t.Fatalf("expected 123.45, got %q", got)
	}
}

func TestFormatAmountNegative(t *testing.T) {
	got := FormatAmount(-123)
	if got != "-1.23" {
		t.Fatalf("expected -1.23, got %q", got)
	}
}
