package blockcaps

// The stable IDs a menu consumer acts on. The generator decides which items
// exist; the caller maps the ID to its own command and label, so the framework
// never imports the editor or the locale catalogue.
const (
	MenuItemOpen         = "open"
	MenuItemCopy         = "copy"
	MenuItemToggleExpand = "toggle-expand"
)

// MenuItem is one entry derived from a block's capabilities. Label is filled
// from MenuLabels; Checked is the state of a toggle, not a second item.
type MenuItem struct {
	ID      string
	Label   string
	Enabled bool
	Checked bool
}

// MenuLabels is the menu's words, supplied by the caller. Localization stays
// outside the framework; the generator only chooses which words are used.
type MenuLabels struct {
	Open     string
	Copy     string
	Expand   string
	Collapse string
}

// MenuItems derives a block's menu from what it can do, in a fixed order:
// open, copy, expand. A block with no capability gets no block items, which
// leaves the caller's generic menu untouched — the same fallback rule as a
// click with no opinion.
func MenuItems(caps Capabilities, click ClickContext, labels MenuLabels) []MenuItem {
	var items []MenuItem
	if caps.ClickAction(click) == ClickOpen {
		items = append(items, MenuItem{ID: MenuItemOpen, Label: labels.Open, Enabled: true})
	}
	if _, ok := caps.CopySource(); ok {
		items = append(items, MenuItem{ID: MenuItemCopy, Label: labels.Copy, Enabled: true})
	}
	if x, ok := caps.Expandable(); ok && x.ExpandPolicy() != ExpandNever {
		expanded := x.ExpandState() == ExpandExpanded
		label := labels.Expand
		if expanded {
			label = labels.Collapse
		}
		items = append(items, MenuItem{ID: MenuItemToggleExpand, Label: label, Enabled: true, Checked: expanded})
	}
	return items
}
