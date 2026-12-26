package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// CatalogServingPortion names the portion a food copied from the Catalog gets
// for the package's serving size.
const CatalogServingPortion = "porcja"

// CatalogProduct is a product in the Catalog, the read-only reference that
// foods are copied out of. Its macros are per 100 g, or per 100 ml when its
// serving size is given in ml; a basic food says which itself.
type CatalogProduct struct {
	// Key names the product in a way that survives rebuilding the Catalog:
	// its source and that source's id, such as "off:5900259000002".
	Key   string
	Name  string
	Brand string
	// Macros are per 100 of the product's basis. Only meaningful when
	// Complete.
	Macros Macros
	// Complete is false when the source lacks one of the four macros; such
	// products are found by barcode but never by name.
	Complete bool
	// Barcode is a GTIN-14, or empty for generic foods.
	Barcode string
	// ServingSize is the package's serving as the source wrote it, such as
	// "1 porcja (40 g)", or empty.
	ServingSize string
	// Basic is set on basic foods only.
	Basic *BasicMeasures
}

// BasicMeasures is how a basic food is measured: the unit its macros are per
// 100 of, and its usual portions.
type BasicMeasures struct {
	Basis    Basis
	Portions []Portion
}

// Food returns the food a pick of this product creates: a copy that the
// Catalog never changes again. The brand is added to the name unless the name
// already says it, and a serving size in g or ml becomes a portion. A basic
// food brings all its portions.
func (p CatalogProduct) Food() Food {
	food := Food{
		Name:       p.displayName(),
		Basis:      BasisGrams,
		Macros:     p.Macros,
		Barcode:    p.Barcode,
		CatalogKey: p.Key,
		Portions:   []Portion{},
	}
	if p.Basic != nil {
		food.Basis = p.Basic.Basis
		food.Portions = append(food.Portions, p.Basic.Portions...)
		return food
	}
	if amount, basis, ok := parseServing(p.ServingSize); ok {
		food.Basis = basis
		food.Portions = append(food.Portions, Portion{Name: CatalogServingPortion, Amount: amount})
	}
	return food
}

// Basis is the unit the product's macros and serving are given in.
func (p CatalogProduct) Basis() Basis {
	return p.Food().Basis
}

func (p CatalogProduct) displayName() string {
	name, brand := strings.TrimSpace(p.Name), strings.TrimSpace(p.Brand)
	if brand == "" || strings.Contains(foldForSearch(name), foldForSearch(brand)) {
		return name
	}
	return name + " (" + brand + ")"
}

var servingAmount = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(kg|g|ml|l)\b`)

// parseServing reads the last amount in g, kg, ml or l from a serving size,
// as sources put the weight last: "2 ciastka (25 g)".
func parseServing(text string) (float64, Basis, bool) {
	matches := servingAmount.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return 0, "", false
	}
	last := matches[len(matches)-1]
	amount, err := strconv.ParseFloat(strings.ReplaceAll(last[1], ",", "."), 64)
	if err != nil || amount <= 0 {
		return 0, "", false
	}
	switch strings.ToLower(last[2]) {
	case "kg":
		return amount * 1000, BasisGrams, true
	case "g":
		return amount, BasisGrams, true
	case "l":
		return amount * 1000, BasisMillilitres, true
	default:
		return amount, BasisMillilitres, true
	}
}
