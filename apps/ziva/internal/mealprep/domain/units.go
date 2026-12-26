package domain

// toBaseUnit applies the only unit conversions there are: kg to g, and L or l
// to ml. Any other unit comes back unchanged.
func toBaseUnit(amount float64, unit string) (float64, string) {
	switch unit {
	case "kg":
		return amount * 1000, "g"
	case "L", "l":
		return amount * 1000, "ml"
	default:
		return amount, unit
	}
}
