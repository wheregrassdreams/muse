//go:build !stylelab

package icons

import "github.com/egoist/mygo/ui"

// The Solar table is built only with -tags stylelab. A shipped binary takes
// this file, so neither the SVGs nor a parse cache for them exist here; the
// lookups keep their signatures so the catalog path compiles unchanged.
func solarIcon(id string) (*ui.SVG, bool)     { return nil, false }
func solarFineIcon(id string) (*ui.SVG, bool) { return nil, false }
