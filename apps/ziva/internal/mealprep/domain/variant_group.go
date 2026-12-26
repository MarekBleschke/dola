package domain

// VariantGroupID identifies a variant group. A group keeps it when renamed.
type VariantGroupID int64

// VariantGroup is a named set of recipes that are versions of the same dish,
// its variants. It exists on its own, with any number of recipes, none
// included; each recipe names the group it belongs to, if any. Its name is
// unique ignoring case and changes no recipe name.
type VariantGroup struct {
	ID   VariantGroupID
	Name string
}
