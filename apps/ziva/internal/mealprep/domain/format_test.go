package domain_test

import (
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestFormatMacro(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  string
	}{
		{name: "integer value", value: 400.0, want: "400"},
		{name: "one decimal place", value: 1.5, want: "1.5"},
		{name: "rounds to one decimal", value: 1.55, want: "1.6"},
		{name: "trims long decimals", value: 333.333, want: "333.3"},
		{name: "trims to one decimal", value: 400.1731, want: "400.2"},
		{name: "rounds up to an integer", value: 2.96, want: "3"},
		{name: "rounds down", value: 2.94, want: "2.9"},
		{name: "rounds to integer", value: 2.01, want: "2"},
		{name: "zero", value: 0, want: "0"},
		{name: "large integer", value: 2500, want: "2500"},
		{name: "large value", value: 2500.5, want: "2500.5"},
		{name: "large value with decimals", value: 1500.75, want: "1500.8"},
		{name: "small fraction", value: 0.3, want: "0.3"},
		{name: "very small rounds to zero", value: 0.04, want: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.FormatMacro(tt.value)
			if got != tt.want {
				t.Errorf("FormatMacro(%v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestFormatAmount(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  string
	}{
		{name: "integer value", value: 400.0, want: "400"},
		{name: "one decimal strips trailing zero", value: 1.5, want: "1.5"},
		{name: "two decimal places", value: 1.55, want: "1.55"},
		{name: "rounds to two decimals", value: 1.555, want: "1.56"},
		{name: "trims long decimals", value: 333.333, want: "333.33"},
		{name: "trims to two decimals", value: 400.1731, want: "400.17"},
		{name: "rounds up", value: 2.956, want: "2.96"},
		{name: "rounds down", value: 2.944, want: "2.94"},
		{name: "rounds to integer", value: 2.001, want: "2"},
		{name: "zero", value: 0, want: "0"},
		{name: "large value", value: 1500.75, want: "1500.75"},
		{name: "small fraction", value: 0.3, want: "0.3"},
		{name: "very small rounds to zero", value: 0.004, want: "0"},
		{name: "small value with two digits", value: 0.05, want: "0.05"},
		{name: "three decimals trimmed", value: 0.333, want: "0.33"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.FormatAmount(tt.value)
			if got != tt.want {
				t.Errorf("FormatAmount(%v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestFormatServings(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  string
	}{
		{name: "integer value", value: 2.0, want: "2"},
		{name: "fraction", value: 1.25, want: "1.25"},
		{name: "quarter", value: 2.5, want: "2.5"},
		{name: "third", value: 1.333333, want: "1.33333"},
		{name: "zero", value: 0.0, want: "0"},
		{name: "large integer", value: 10.0, want: "10"},
		{name: "small fraction", value: 0.5, want: "0.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.FormatServings(tt.value)
			if got != tt.want {
				t.Errorf("FormatServings(%v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}
