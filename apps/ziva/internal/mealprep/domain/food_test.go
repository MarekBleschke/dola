package domain_test

import (
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

func oats() domain.Food {
	return domain.Food{
		Name:     "Płatki owsiane",
		Basis:    domain.BasisGrams,
		Macros:   domain.Macros{Calories: 372, Protein: 13.5, Carbs: 58.7, Fat: 7},
		Portions: []domain.Portion{{Name: "łyżka", Amount: 10}},
	}
}

func problemsOf(report *diagnostics.Report[string]) []string {
	var problems []string
	for _, e := range report.Errors() {
		problems = append(problems, e.Location+": "+e.Message)
	}
	return problems
}

func TestAFoodWithNameBasisAndMacrosIsValid(t *testing.T) {
	if problems := problemsOf(oats().Validate()); problems != nil {
		t.Errorf("Validate() = %v, want none", problems)
	}
}

func TestTidyingAFoodTrimsTextAndStoresItsBarcodeAsGTIN14(t *testing.T) {
	food := oats()
	food.Name = "  Płatki owsiane "
	food.Barcode = " 5900259000002 "
	food.Portions = []domain.Portion{{Name: " łyżka ", Amount: 10}}

	got := food.Tidied()

	if got.Name != "Płatki owsiane" || got.Barcode != "05900259000002" || got.Portions[0].Name != "łyżka" {
		t.Errorf("Tidied() = %+v", got)
	}
}

func TestTidyingAFoodLeavesAnUnreadableBarcodeForValidateToReport(t *testing.T) {
	food := oats()
	food.Barcode = "12-34"
	got := food.Tidied()
	want := []string{"barcode: Enter a barcode of 8 to 14 digits."}
	if problems := problemsOf(got.Validate()); !slices.Equal(problems, want) {
		t.Errorf("Validate() = %v, want %v", problems, want)
	}
}

func TestAFoodNeedsANameABasisAndMacrosThatArentNegative(t *testing.T) {
	food := domain.Food{
		Name:   " ",
		Basis:  "oz",
		Macros: domain.Macros{Calories: -1, Protein: -1, Carbs: -1, Fat: -1},
	}
	want := []string{
		"name: Enter a food name.",
		"basis: Choose per 100 g or per 100 ml.",
		"macros.calories: Enter 0 or more.",
		"macros.protein: Enter 0 or more.",
		"macros.carbs: Enter 0 or more.",
		"macros.fat: Enter 0 or more.",
	}
	if problems := problemsOf(food.Validate()); !slices.Equal(problems, want) {
		t.Errorf("Validate() =\n%v\nwant\n%v", problems, want)
	}
}

func TestPortionNamesAreUniquePerFoodIgnoringCaseAndAmountsArePositive(t *testing.T) {
	food := oats()
	food.Portions = []domain.Portion{
		{Name: "łyżka", Amount: 10},
		{Name: "ŁYŻKA", Amount: 12},
		{Name: "", Amount: 5},
		{Name: "szt", Amount: 0},
	}
	want := []string{
		"portions[1].name: There is already a portion named ŁYŻKA.",
		"portions[2].name: Enter a portion name.",
		"portions[3].amount: Enter an amount above 0.",
	}
	if problems := problemsOf(food.Validate()); !slices.Equal(problems, want) {
		t.Errorf("Validate() =\n%v\nwant\n%v", problems, want)
	}
}

func TestFoodNameSearchMatchesEveryWordAsAPrefixIgnoringCaseAndDiacritics(t *testing.T) {
	tests := []struct {
		name, query string
		want        bool
	}{
		{"Płatki owsiane", "plat ows", true},
		{"Płatki owsiane", "OWS płat", true},
		{"Ser żółty", "zolty", true},
		{"Mleko łaciate 3,2%", "laciate 3", true},
		{"Mleko łaciate 3,2%", "mleko 3,2", true},
		{"Płatki owsiane", "latki", false},
		{"Płatki owsiane", "plat ryz", false},
		{"Płatki owsiane", "", true},
		{"Crème fraîche", "creme fra", true},
	}
	for _, tt := range tests {
		t.Run(tt.name+"/"+tt.query, func(t *testing.T) {
			if got := domain.NameMatches(tt.name, tt.query); got != tt.want {
				t.Errorf("NameMatches(%q, %q) = %v, want %v", tt.name, tt.query, got, tt.want)
			}
		})
	}
}
