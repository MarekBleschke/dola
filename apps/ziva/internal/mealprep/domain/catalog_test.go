package domain_test

import (
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

func TestACatalogProductBecomesAFoodWithItsServingAsAPortion(t *testing.T) {
	product := domain.CatalogProduct{
		Key:         "off:5900259000002",
		Name:        "Płatki owsiane górskie",
		Brand:       "Melvit",
		Macros:      domain.Macros{Calories: 372, Protein: 13.5, Carbs: 58.7, Fat: 7},
		Barcode:     "05900259000002",
		ServingSize: "1 porcja (40 g)",
	}

	want := domain.Food{
		Name:       "Płatki owsiane górskie (Melvit)",
		Basis:      domain.BasisGrams,
		Macros:     domain.Macros{Calories: 372, Protein: 13.5, Carbs: 58.7, Fat: 7},
		Barcode:    "05900259000002",
		CatalogKey: "off:5900259000002",
		Portions:   []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 40}},
	}
	if got := product.Food(); !reflect.DeepEqual(got, want) {
		t.Errorf("Food() = %+v, want %+v", got, want)
	}
}

func TestACatalogProductsFoodNamesItsBrandOnlyWhenTheNameLacksIt(t *testing.T) {
	for _, tt := range []struct{ name, brand, want string }{
		{"Skyr naturalny", "Piątnica", "Skyr naturalny (Piątnica)"},
		{"Piątnica Skyr naturalny", "piątnica", "Piątnica Skyr naturalny"},
		{"Oats, raw", "", "Oats, raw"},
	} {
		product := domain.CatalogProduct{Name: tt.name, Brand: tt.brand}
		if got := product.Food().Name; got != tt.want {
			t.Errorf("Food().Name for %q by %q = %q, want %q", tt.name, tt.brand, got, tt.want)
		}
	}
}

func TestACatalogServingSizeIsReadInGramsOrMillilitres(t *testing.T) {
	for _, tt := range []struct {
		serving  string
		basis    domain.Basis
		portions []domain.Portion
	}{
		{"30 g", domain.BasisGrams, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 30}}},
		{"30g", domain.BasisGrams, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 30}}},
		{"2 ciastka (25,5 g)", domain.BasisGrams, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 25.5}}},
		{"1 cup (240 mL)", domain.BasisMillilitres, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 240}}},
		{"250 ml", domain.BasisMillilitres, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 250}}},
		{"0.5 l", domain.BasisMillilitres, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 500}}},
		{"0.25 kg", domain.BasisGrams, []domain.Portion{{Name: domain.CatalogServingPortion, Amount: 250}}},
		{"1 slice", domain.BasisGrams, []domain.Portion{}},
		{"", domain.BasisGrams, []domain.Portion{}},
		{"0 g", domain.BasisGrams, []domain.Portion{}},
		{"5 gummies", domain.BasisGrams, []domain.Portion{}},
	} {
		food := domain.CatalogProduct{Name: "x", ServingSize: tt.serving}.Food()
		if food.Basis != tt.basis || !reflect.DeepEqual(food.Portions, tt.portions) {
			t.Errorf("serving %q gives basis %q and portions %+v, want %q and %+v", tt.serving, food.Basis, food.Portions, tt.basis, tt.portions)
		}
	}
}

func TestABasicFoodBecomesAFoodWithAllItsPortions(t *testing.T) {
	portions := []domain.Portion{{Name: "szt", Amount: 118}, {Name: "mała szt", Amount: 101}}
	banana := domain.CatalogProduct{
		Key: "basic:banan", Name: "Banan", Macros: domain.Macros{Calories: 89},
		Basic: &domain.BasicMeasures{Basis: domain.BasisGrams, Portions: portions},
	}
	want := domain.Food{Name: "Banan", Basis: domain.BasisGrams, Macros: domain.Macros{Calories: 89}, CatalogKey: "basic:banan", Portions: portions}
	if got := banana.Food(); !reflect.DeepEqual(got, want) {
		t.Errorf("Food() = %+v, want %+v", got, want)
	}
	milk := domain.CatalogProduct{Name: "Mleko 2%", Basic: &domain.BasicMeasures{Basis: domain.BasisMillilitres}}
	if got := milk.Food(); got.Basis != domain.BasisMillilitres || got.Portions == nil {
		t.Errorf("Food() = %+v, want ml and no portions, not nil", got)
	}
}
