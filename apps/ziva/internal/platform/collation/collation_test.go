package collation_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
)

func sorted(t *testing.T, locale string, names ...string) []string {
	t.Helper()
	compare, err := collation.New(locale)
	if err != nil {
		t.Fatalf("New(%q) returned %v", locale, err)
	}
	slices.SortFunc(names, compare)
	return names
}

func TestNewSortsByTheLocale(t *testing.T) {
	tests := []struct {
		locale string
		names  []string
		want   []string
	}{
		{"pl", []string{"ćma", "dynia", "cukier"}, []string{"cukier", "ćma", "dynia"}},
		{"pl", []string{"żurek", "tofu", "śmietana", "sól", "zupa"}, []string{"sól", "śmietana", "tofu", "zupa", "żurek"}},
		{"pl_PL.UTF-8", []string{"ćma", "cukier"}, []string{"cukier", "ćma"}},
		{"pl_PL.UTF-8@euro", []string{"ćma", "cukier"}, []string{"cukier", "ćma"}},
		{"en", []string{"ćma", "cukier"}, []string{"ćma", "cukier"}},
		{"C", []string{"zupa", "żurek", "apple"}, []string{"apple", "zupa", "żurek"}},
		{"POSIX", []string{"zupa", "apple"}, []string{"apple", "zupa"}},
		{"", []string{"zupa", "apple"}, []string{"apple", "zupa"}},
	}
	for _, tt := range tests {
		t.Run(tt.locale, func(t *testing.T) {
			if got := sorted(t, tt.locale, slices.Clone(tt.names)...); !slices.Equal(got, tt.want) {
				t.Errorf("sorted %v = %v, want %v", tt.names, got, tt.want)
			}
		})
	}
}

func TestNewIgnoresCase(t *testing.T) {
	compare, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	if got := compare("Mleko", "mleko"); got != 0 {
		t.Errorf("compare(Mleko, mleko) = %d, want 0", got)
	}
	if got := compare("Żurek", "zupa"); got <= 0 {
		t.Errorf("compare(Żurek, zupa) = %d, want after", got)
	}
}

func TestNewRejectsAnUnknownLocale(t *testing.T) {
	if _, err := collation.New("not a locale"); err == nil {
		t.Error("New returned no error")
	}
}

func TestCompareIsSafeForConcurrentUse(t *testing.T) {
	compare, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				if compare("cukier", "ćma") >= 0 {
					t.Error("cukier should sort before ćma")
				}
			}
		})
	}
	wg.Wait()
}
