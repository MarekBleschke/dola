package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

type catalogProduct struct {
	Key         string    `json:"key" doc:"Names the product across Catalog rebuilds; a recipe ingredient or intake entry names it as catalogKey"`
	Name        string    `json:"name"`
	FoodName    string    `json:"foodName" doc:"The name a food copied from the product gets: its name, with its brand unless the name says it"`
	Brand       string    `json:"brand,omitempty"`
	Basis       string    `json:"basis" enum:"g,ml" doc:"Macros are per 100 g or per 100 ml"`
	Macros      macros    `json:"macros" doc:"Per 100 of the basis unit"`
	Barcode     string    `json:"barcode,omitempty" doc:"GTIN-14; left out for generic foods"`
	ServingSize string    `json:"servingSize,omitempty" doc:"The package's serving as the source wrote it, such as 1 plaster (20 g)"`
	Incomplete  bool      `json:"incomplete,omitempty" doc:"True when the Catalog lacks some macros, which then read 0; only a barcode lookup finds such products"`
	Basic       bool      `json:"basic,omitempty" doc:"True for a basic food: an unbranded everyday food with a Polish name; left out otherwise"`
	Portions    []portion `json:"portions" nullable:"false" doc:"The portions a food copied from the product gets: a basic food's own, else its serving size, when it is given in g or ml"`
}

type foodBarcode struct {
	Barcode string          `json:"barcode" doc:"The scanned code as a GTIN-14, what a new food would store"`
	Source  string          `json:"source" enum:"food,catalog,none" doc:"food: one of the user's foods has this barcode; catalog: the Catalog has it; none: neither"`
	Food    *food           `json:"food,omitempty" doc:"Set when source is food"`
	Product *catalogProduct `json:"product,omitempty" doc:"Set when source is catalog"`
}

type foodBarcodeOutput struct {
	Body foodBarcode
}

type foodSearchResult struct {
	Source  string          `json:"source" enum:"food,catalog" doc:"food: one of the user's foods; catalog: a Catalog product, which saving a recipe or intake entry that uses it copies into a food"`
	Food    *food           `json:"food,omitempty" doc:"Set when source is food"`
	Product *catalogProduct `json:"product,omitempty" doc:"Set when source is catalog"`
}

type foodSearch struct {
	CatalogInstalled bool               `json:"catalogInstalled" doc:"False when there is no Catalog, so only the user's foods were searched"`
	Results          []foodSearchResult `json:"results" nullable:"false" doc:"The user's foods first, sorted by name, then Catalog products not yet copied: basic foods, those sold in Poland, the rest"`
}

type foodSearchOutput struct {
	Body foodSearch
}

func toCatalogProduct(p domain.CatalogProduct) *catalogProduct {
	copied := p.Food()
	return &catalogProduct{
		Key:         p.Key,
		Name:        p.Name,
		FoodName:    copied.Name,
		Brand:       p.Brand,
		Basis:       string(copied.Basis),
		Portions:    toPortions(copied.Portions),
		Macros:      toMacros(p.Macros),
		Barcode:     p.Barcode,
		ServingSize: p.ServingSize,
		Incomplete:  !p.Complete,
		Basic:       p.Basic != nil,
	}
}

func registerFoodSearch(api huma.API, foods *app.Foods) {
	huma.Register(api, huma.Operation{
		OperationID: "search-foods", Method: http.MethodGet, Path: "/food-search",
		Summary: "Search the user's foods, then the Catalog", Tags: []string{tag},
	}, func(ctx context.Context, input *struct {
		Query string `query:"q" doc:"Every word must start a word of the name, ignoring case and diacritics; basic foods are found by their other names too. The Catalog is searched for two letters or more."`
	}) (*foodSearchOutput, error) {
		found, err := foods.Find(ctx, input.Query)
		if err != nil {
			return nil, err
		}
		results := make([]foodSearchResult, 0, len(found.Foods)+len(found.Catalog))
		for _, f := range found.Foods {
			mine := toFood(f)
			results = append(results, foodSearchResult{Source: "food", Food: &mine})
		}
		for _, p := range found.Catalog {
			results = append(results, foodSearchResult{Source: "catalog", Product: toCatalogProduct(p)})
		}
		return &foodSearchOutput{Body: foodSearch{CatalogInstalled: found.CatalogInstalled, Results: results}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "find-food-by-barcode", Method: http.MethodGet, Path: "/food-barcodes/{code}",
		Summary:     "Find what a scanned barcode leads to: the user's food, else the Catalog's product",
		Description: "The code may be any spelling of the barcode (EAN-8, EAN-13, UPC-A, UPC-E or GTIN-14). Nothing is copied: saving a recipe or intake entry that uses a Catalog product makes it a food.",
		Tags:        []string{tag}, Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, input *struct {
		Code string `path:"code" doc:"8 to 14 digits"`
	}) (*foodBarcodeOutput, error) {
		scanned, err := foods.ByBarcode(ctx, input.Code)
		if errors.Is(err, domain.ErrNotABarcode) {
			return nil, huma.Error422UnprocessableEntity("A barcode has 8 to 14 digits.")
		}
		if err != nil {
			return nil, err
		}
		body := foodBarcode{Barcode: scanned.Barcode, Source: "none"}
		switch {
		case scanned.Food != nil:
			mine := toFood(*scanned.Food)
			body.Source, body.Food = "food", &mine
		case scanned.Product != nil:
			body.Source, body.Product = "catalog", toCatalogProduct(*scanned.Product)
		}
		return &foodBarcodeOutput{Body: body}, nil
	})
}
