package models

import "strings"

// CategoryOptions are the option sets a category can offer on its products.
//
// Built-in categories have defaults in code so an existing store keeps working
// untouched. The admin can override those defaults, and must set them for
// categories they invent, because there is no code to fall back on. Stored rows
// therefore only need the flags an admin can tick; RequiresSizes and
// AccessorySizing are derived from the category itself.
type CategoryOptions struct {
	Sizes   bool // sizes with their own price and stock (M/L/XL, 1 bag, 3 mm)
	Colors  bool // colour choices such as Red, Blue, Black
	Weights bool // bag / weight options priced per kg (1 kg, 7.5 kg, 15 kg)
	Cans    bool // multi-unit packs with their own price (6-can or 10-piece pack)
	Flavors bool // flavour choices such as Chicken, Beef, Tuna
	Volume  bool // bottle sizes in ml, each with its own price and stock
	// Extras are named choice lists the admin added (Material, Scent).
	Extras []string

	// Derived, never stored: Cages and bedding need at least one size, while
	// accessories and custom categories treat sizes as optional.
	RequiresSizes bool
	// AccessorySizing only changes the wording of the size section.
	AccessorySizing bool
}

// DefaultOptions is what a built-in category offers when no admin override is
// stored. Custom categories start with everything off.
func (c PetCategory) DefaultOptions() CategoryOptions {
	if !c.IsBuiltin() {
		return CategoryOptions{}
	}
	return CategoryOptions{
		Sizes:           c.SupportsSizes(),
		Colors:          c.AccessorySizing(),
		Weights:         c.SupportsWeights(),
		Cans:            c.SupportsCans(),
		Flavors:         c.SupportsFlavors(),
		Volume:          c.SupportsVolume(),
		RequiresSizes:   c.RequiresSizes(),
		AccessorySizing: c.AccessorySizing(),
	}
}

// Stored drops the derived fields so two options can be compared with the
// values that actually live in the database.
func (o CategoryOptions) Stored() CategoryOptions {
	o.RequiresSizes = false
	o.AccessorySizing = false
	if o.Extras == nil {
		o.Extras = []string{}
	}
	return o
}

// SameStored reports whether two option sets match what would be written to
// category_options. Slices cannot be compared with ==.
func SameStored(a, b CategoryOptions) bool {
	a, b = a.Stored(), b.Stored()
	if a.Sizes != b.Sizes || a.Colors != b.Colors || a.Weights != b.Weights || a.Cans != b.Cans || a.Flavors != b.Flavors || a.Volume != b.Volume {
		return false
	}
	if len(a.Extras) != len(b.Extras) {
		return false
	}
	for i := range a.Extras {
		if a.Extras[i] != b.Extras[i] {
			return false
		}
	}
	return true
}

// ExtrasAttr is the category dropdown dataset for custom option names.
func (o CategoryOptions) ExtrasAttr() string {
	return strings.Join(o.Extras, "||")
}

// Labels lists the option sets turned on for a category, for admin summaries.
func (o CategoryOptions) Labels() []string {
	var out []string
	if o.Sizes {
		out = append(out, "Sizes")
	}
	if o.Colors {
		out = append(out, "Colours")
	}
	if o.Flavors {
		out = append(out, "Flavours")
	}
	if o.Volume {
		out = append(out, "Volume")
	}
	if o.Weights {
		out = append(out, "Bags / kg")
	}
	if o.Cans {
		out = append(out, "Pieces & packs")
	}
	out = append(out, o.Extras...)
	return out
}

// ResolveCategoryOptions merges the admin's stored flags over the built-in
// defaults. Anything not overridden keeps the old behaviour.
func ResolveCategoryOptions(c PetCategory, stored map[string]CategoryOptions) CategoryOptions {
	opts := c.DefaultOptions()
	if row, ok := stored[string(c)]; ok {
		opts.Sizes = row.Sizes
		opts.Colors = row.Colors
		opts.Weights = row.Weights
		opts.Cans = row.Cans
		opts.Flavors = row.Flavors
		opts.Volume = row.Volume
		opts.Extras = append([]string(nil), row.Extras...)
	}
	opts.RequiresSizes = opts.Sizes && c.RequiresSizes()
	opts.AccessorySizing = opts.Sizes && (c.AccessorySizing() || !c.IsBuiltin())
	return opts
}

func (o CategoryOptions) SizeLegend() string {
	if o.AccessorySizing {
		return "Sizes (optional)"
	}
	return "Product sizes"
}

func (o CategoryOptions) SizeHint() string {
	if o.AccessorySizing {
		return "Add options only when this item comes in more than one size. Use millimetres for chains (3 mm, 4 mm), clothing sizes (M, L, XL), pack names (1 bag, half bag) or weights in kg (2.5 kg). Each option has its own price and stock. Leave this empty for one-size items."
	}
	return "Add each size with its own price and stock. Customers choose a size before adding to cart."
}

func (o CategoryOptions) SizePlaceholder() string {
	if o.AccessorySizing {
		return "e.g. 3 mm, XL, 1 bag or 2.5 kg"
	}
	return "e.g. Medium · 90 × 60 cm"
}
