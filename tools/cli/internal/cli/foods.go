package cli

import "context"

var searchFoods = Operation{"search-foods", "GET", "/food-search"}

var foodCommands = []Command{
	{
		Name:     "foods search",
		Summary:  "Search the food library and the Catalog by name.",
		Args:     []Param{{Name: "query", Help: "Starts of words in the name, in any order"}},
		Examples: []string{`ziva-cli foods search "rolled oats"`},
		Uses:     []Use{{searchFoods, []string{"q"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, searchFoods, map[string]string{"q": call.Text("query")}, nil)
		},
	},
}
