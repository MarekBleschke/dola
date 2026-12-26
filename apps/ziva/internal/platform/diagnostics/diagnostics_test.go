package diagnostics_test

import (
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

func TestReportKeepsFirstSeenOrderAndDropsExactDuplicates(t *testing.T) {
	var r diagnostics.Report[string]
	r.Warn("leftovers", "days[0].meals[1]", "chili leaves leftovers")
	r.Fail("days[2].meals[0].servings", "servings must be above 0")
	r.Warn("placeholder_meal", "days[1].meals[0]", "soup has no recipe")
	r.Warn("leftovers", "days[0].meals[1]", "chili leaves leftovers")
	r.Fail("days[2].meals[0].servings", "servings must be above 0")

	wantWarnings := []diagnostics.Diagnostic[string]{
		{Severity: diagnostics.Warning, Code: "leftovers", Location: "days[0].meals[1]", Message: "chili leaves leftovers"},
		{Severity: diagnostics.Warning, Code: "placeholder_meal", Location: "days[1].meals[0]", Message: "soup has no recipe"},
	}
	wantErrors := []diagnostics.Diagnostic[string]{
		{Severity: diagnostics.Error, Location: "days[2].meals[0].servings", Message: "servings must be above 0"},
	}
	if got := r.Warnings(); !slices.Equal(got, wantWarnings) {
		t.Errorf("Warnings() = %+v, want %+v", got, wantWarnings)
	}
	if got := r.Errors(); !slices.Equal(got, wantErrors) {
		t.Errorf("Errors() = %+v, want %+v", got, wantErrors)
	}
}

func TestReportDedupeComparesEveryField(t *testing.T) {
	tests := []struct {
		name string
		add  func(r *diagnostics.Report[string])
		want int
	}{
		{
			name: "same message at two locations",
			add: func(r *diagnostics.Report[string]) {
				r.Warn("placeholder_meal", "days[0].meals[0]", "x")
				r.Warn("placeholder_meal", "days[0].meals[1]", "x")
			},
			want: 2,
		},
		{
			name: "same message under two codes",
			add: func(r *diagnostics.Report[string]) {
				r.Warn("leftovers", "days[0].meals[0]", "x")
				r.Warn("placeholder_meal", "days[0].meals[0]", "x")
			},
			want: 2,
		},
		{
			name: "warning and error with the same text",
			add: func(r *diagnostics.Report[string]) {
				r.Warn("", "name", "x")
				r.Fail("name", "x")
			},
			want: 2,
		},
		{
			name: "identical entries",
			add: func(r *diagnostics.Report[string]) {
				r.Fail("name", "x")
				r.Fail("name", "x")
			},
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r diagnostics.Report[string]
			tt.add(&r)
			if got := len(r.Warnings()) + len(r.Errors()); got != tt.want {
				t.Errorf("report holds %d entries, want %d", got, tt.want)
			}
		})
	}
}

// A module locates its warnings with a type of its own, compared by value.
func TestReportTakesAStructuredLocation(t *testing.T) {
	type place struct{ day, meal int }
	var r diagnostics.Report[place]

	r.Warn("leftovers", place{day: 1, meal: 2}, "x")
	r.Warn("leftovers", place{day: 1, meal: 2}, "x")
	r.Warn("leftovers", place{day: 1, meal: 3}, "x")

	want := []diagnostics.Diagnostic[place]{
		{Severity: diagnostics.Warning, Code: "leftovers", Location: place{day: 1, meal: 2}, Message: "x"},
		{Severity: diagnostics.Warning, Code: "leftovers", Location: place{day: 1, meal: 3}, Message: "x"},
	}
	if got := r.Warnings(); !slices.Equal(got, want) {
		t.Errorf("Warnings() = %+v, want %+v", got, want)
	}
}

func TestReportHasErrors(t *testing.T) {
	var r diagnostics.Report[string]
	if r.HasErrors() {
		t.Error("empty report HasErrors() = true")
	}
	r.Warn("leftovers", "days[0].meals[0]", "w")
	if r.HasErrors() {
		t.Error("report with only a warning HasErrors() = true")
	}
	r.Fail("name", "e")
	if !r.HasErrors() {
		t.Error("report with an error HasErrors() = false")
	}
}
