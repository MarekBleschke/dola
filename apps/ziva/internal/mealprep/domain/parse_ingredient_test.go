package domain_test

import (
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestParseIngredient(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		want        domain.Ingredient
		wantWarning bool
	}{
		// No leading digit: the whole line is a name.
		{
			name: "bare name gets an implicit amount of one",
			text: "carrot",
			want: domain.Ingredient{Name: "carrot", Amount: 1},
		},
		{
			name: "phrase without an amount is a name",
			text: "salt to taste",
			want: domain.Ingredient{Name: "salt to taste", Amount: 1},
		},
		{
			name:        "unit without an amount is part of the name, with a warning",
			text:        "g carrot",
			want:        domain.Ingredient{Name: "g carrot", Amount: 1},
			wantWarning: true,
		},
		// A leading amount with a unit glued to it.
		{
			name: "amount and glued unit",
			text: "300g chicken breast",
			want: domain.Ingredient{Name: "chicken breast", Amount: 300, Unit: "g"},
		},
		{
			name: "millilitres",
			text: "500ml milk",
			want: domain.Ingredient{Name: "milk", Amount: 500, Unit: "ml"},
		},
		{
			name: "comma decimal separator",
			text: "1,5kg potatoes",
			want: domain.Ingredient{Name: "potatoes", Amount: 1.5, Unit: "kg"},
		},
		{
			name: "period decimal separator",
			text: "1.5kg potatoes",
			want: domain.Ingredient{Name: "potatoes", Amount: 1.5, Unit: "kg"},
		},
		{
			name: "any run of letters is a unit",
			text: "5dag butter",
			want: domain.Ingredient{Name: "butter", Amount: 5, Unit: "dag"},
		},
		{
			name: "multi-letter unit",
			text: "2tbsp soy sauce",
			want: domain.Ingredient{Name: "soy sauce", Amount: 2, Unit: "tbsp"},
		},
		{
			name: "pcs is an ordinary unit with no special meaning",
			text: "3pcs eggs",
			want: domain.Ingredient{Name: "eggs", Amount: 3, Unit: "pcs"},
		},
		{
			name: "name keeps its capitalisation",
			text: "100g Greek Yogurt",
			want: domain.Ingredient{Name: "Greek Yogurt", Amount: 100, Unit: "g"},
		},
		// A glued x says there is no unit.
		{
			name: "glued x means no unit",
			text: "1x carrot",
			want: domain.Ingredient{Name: "carrot", Amount: 1},
		},
		{
			name: "glued x before a plural name",
			text: "2x lemons",
			want: domain.Ingredient{Name: "lemons", Amount: 2},
		},
		{
			name: "glued uppercase X means no unit",
			text: "3X lemon",
			want: domain.Ingredient{Name: "lemon", Amount: 3},
		},
		// A leading amount and a space: no unit.
		{
			name: "amount and space has no unit",
			text: "3 carrot",
			want: domain.Ingredient{Name: "carrot", Amount: 3},
		},
		{
			name:        "space breaks the unit bond",
			text:        "123 g carrot",
			want:        domain.Ingredient{Name: "g carrot", Amount: 123},
			wantWarning: true,
		},
		{
			name: "separate x token is dropped",
			text: "1 x carrot",
			want: domain.Ingredient{Name: "carrot", Amount: 1},
		},
		{
			name: "separate uppercase X token is dropped",
			text: "2 X lemon",
			want: domain.Ingredient{Name: "lemon", Amount: 2},
		},
		{
			name:        "decimal amount with a space has no unit either",
			text:        "1,5 kg chicken",
			want:        domain.Ingredient{Name: "kg chicken", Amount: 1.5},
			wantWarning: true,
		},
		{
			name: "token merely starting with x is kept",
			text: "1 xl eggs",
			want: domain.Ingredient{Name: "xl eggs", Amount: 1},
		},
		{
			name: "multi-word name after a count",
			text: "4 large eggs",
			want: domain.Ingredient{Name: "large eggs", Amount: 4},
		},
		{
			name:        "zero is read as an amount, with a warning",
			text:        "0 carrots",
			want:        domain.Ingredient{Name: "carrots", Amount: 0},
			wantWarning: true,
		},
		{
			name: "a second number that starts the name",
			text: "2 7up",
			want: domain.Ingredient{Name: "7up", Amount: 2},
		},
		{
			name: "a fraction later in the name",
			text: "milk 1/2 fat",
			want: domain.Ingredient{Name: "milk 1/2 fat", Amount: 1},
		},
		{
			name: "a fraction sign later in the name",
			text: "2 pints ½ fat milk",
			want: domain.Ingredient{Name: "pints ½ fat milk", Amount: 2},
		},
		// Lines that begin with a digit but match no form.
		{
			name:        "slash after the amount",
			text:        "1/2 lemon",
			want:        domain.Ingredient{Name: "1/2 lemon", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "hyphen after the amount",
			text:        "2-3 carrots",
			want:        domain.Ingredient{Name: "2-3 carrots", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "unit run not terminated by whitespace",
			text:        "2x4 lumber",
			want:        domain.Ingredient{Name: "2x4 lumber", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "trailing period with no fractional digit is not a decimal",
			text:        "3.",
			want:        domain.Ingredient{Name: "3.", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "trailing comma with no fractional digit is not a decimal",
			text:        "3,",
			want:        domain.Ingredient{Name: "3,", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "period followed by a letter is not a decimal separator",
			text:        "3.g flour",
			want:        domain.Ingredient{Name: "3.g flour", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "unit with no name",
			text:        "300g",
			want:        domain.Ingredient{Name: "300g", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "amount with no name",
			text:        "3",
			want:        domain.Ingredient{Name: "3", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "nothing remains after a separate x token",
			text:        "1 x",
			want:        domain.Ingredient{Name: "1 x", Amount: 1},
			wantWarning: true,
		},
		{
			name:        "nothing remains after a glued x unit",
			text:        "1X",
			want:        domain.Ingredient{Name: "1X", Amount: 1},
			wantWarning: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, warnings := domain.ParseIngredient(tt.text)

			if got != tt.want {
				t.Errorf("ParseIngredient(%q) = %+v, want %+v", tt.text, got, tt.want)
			}
			if tt.wantWarning && len(warnings) == 0 {
				t.Errorf("ParseIngredient(%q) produced no warning, want one", tt.text)
			}
			if !tt.wantWarning && len(warnings) != 0 {
				t.Errorf("ParseIngredient(%q) warned unexpectedly: %+v", tt.text, warnings)
			}
		})
	}
}

func TestParseIngredientReadsNoAmountFromAFraction(t *testing.T) {
	for _, text := range []string{
		"½ cup sugar", "½cup sugar", "⅓ cup oats", "⅞ tsp salt", "⅐ loaf", "↉ lemon",
		"1½ cup sugar", "1½cup sugar", "1 ½ cup sugar", "1 ½cup sugar",
		"1/2 cup sugar", "1/2cup sugar", "1 1/2 cup flour", "1  1/2cup flour",
		"1⁄2 cup sugar", "1⁄2cup sugar", "1 1⁄2 cup sugar",
		"2 1/2-inch nails",
	} {
		t.Run(text, func(t *testing.T) {
			got, warnings := domain.ParseIngredient(text)

			if want := (domain.Ingredient{Name: text, Amount: 1}); got != want {
				t.Errorf("ParseIngredient(%q) = %+v, want %+v", text, got, want)
			}
			if len(warnings) != 1 || warnings[0].Code != domain.CodeMalformedAmount {
				t.Errorf("warnings = %+v, want one %q", warnings, domain.CodeMalformedAmount)
			}
		})
	}
}

func TestParseIngredientWarnsThatZeroCannotBeSaved(t *testing.T) {
	for _, text := range []string{"0g flour", "0 carrots", "0,0kg rice", "0x lemon"} {
		t.Run(text, func(t *testing.T) {
			_, warnings := domain.ParseIngredient(text)

			if len(warnings) != 1 {
				t.Fatalf("warnings = %+v, want one", warnings)
			}
			if warnings[0].Code != domain.CodeZeroAmount || warnings[0].Location != "amount" {
				t.Errorf("warning = %+v, want %q on the amount", warnings[0], domain.CodeZeroAmount)
			}
			if !strings.Contains(warnings[0].Message, "can't be saved") {
				t.Errorf("warning %q does not say it can't be saved", warnings[0].Message)
			}
		})
	}
}

func TestParseIngredientEmptyText(t *testing.T) {
	for _, text := range []string{"", "   ", "\t"} {
		got, warnings := domain.ParseIngredient(text)

		if got != (domain.Ingredient{}) {
			t.Errorf("ParseIngredient(%q) = %+v, want a zero Ingredient", text, got)
		}
		if len(warnings) != 0 {
			t.Errorf("ParseIngredient(%q) warned unexpectedly: %+v", text, warnings)
		}
	}
}

func TestParseIngredientTrimsSurroundingSpace(t *testing.T) {
	got, warnings := domain.ParseIngredient("  300g flour  ")

	want := domain.Ingredient{Name: "flour", Amount: 300, Unit: "g"}
	if got != want {
		t.Errorf("ParseIngredient = %+v, want %+v", got, want)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %+v", warnings)
	}
}

func TestParseIngredientWarningNamesTheLineAndTheFormat(t *testing.T) {
	_, warnings := domain.ParseIngredient("1/2 lemon")

	if len(warnings) != 1 {
		t.Fatalf("warnings = %+v, want one", warnings)
	}
	if warnings[0].Code != domain.CodeMalformedAmount {
		t.Errorf("code = %q, want %q", warnings[0].Code, domain.CodeMalformedAmount)
	}
	for _, want := range []string{`"1/2 lemon"`, "300g flour", "2 onions", "Saved as a name."} {
		if !strings.Contains(warnings[0].Message, want) {
			t.Errorf("warning %q does not mention %q", warnings[0].Message, want)
		}
	}
}

func TestParseIngredientWarnsWhenTheNameStartsWithAUnitLikeWord(t *testing.T) {
	tests := []struct {
		text string
		word string
	}{
		{text: "500 ml milk", word: "ml"},
		{text: "2 tbsp honey", word: "tbsp"},
		{text: "2 Tbsp honey", word: "Tbsp"},
		{text: "tbsp honey", word: "tbsp"},
		{text: "1 cup rice", word: "cup"},
		{text: "2 cups rice", word: "cups"},
		{text: "3 x tsp cumin", word: "tsp"},
		{text: "2x kg potatoes", word: "kg"},
		{text: "1 tbsp. honey", word: "tbsp"},
		{text: "pinch salt", word: "pinch"},
		{text: "2 g", word: "g"},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			_, warnings := domain.ParseIngredient(tt.text)

			if len(warnings) != 1 {
				t.Fatalf("warnings = %+v, want one", warnings)
			}
			if warnings[0].Code != domain.CodeUnitLikeName {
				t.Errorf("code = %q, want %q", warnings[0].Code, domain.CodeUnitLikeName)
			}
			if !strings.Contains(warnings[0].Message, `"`+tt.word+`"`) {
				t.Errorf("warning %q does not name %q", warnings[0].Message, tt.word)
			}
		})
	}
}

func TestParseIngredientKeepsTheNameItWarnsAbout(t *testing.T) {
	got, _ := domain.ParseIngredient("500 ml milk")

	want := domain.Ingredient{Name: "ml milk", Amount: 500}
	if got != want {
		t.Errorf("ParseIngredient = %+v, want %+v", got, want)
	}
}

func TestParseIngredientDoesNotWarnAboutNamesThatOnlyBeginLikeAUnit(t *testing.T) {
	for _, text := range []string{"500ml milk", "2x lemons", "2 lemons", "gouda", "3 limes", "1 kgb cake", "cupcakes"} {
		if _, warnings := domain.ParseIngredient(text); len(warnings) != 0 {
			t.Errorf("ParseIngredient(%q) warned unexpectedly: %+v", text, warnings)
		}
	}
}
