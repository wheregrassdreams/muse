package blockcaps

// The stable IDs a menu consumer acts on. The generator decides which items
// exist; the caller maps the ID to its own command and label, so the framework
// never imports the editor or the locale catalogue.
const (
	MenuItemOpen          = "open"
	MenuItemCopy          = "copy"
	MenuItemCopyMarkdown  = "copy-as-markdown"
	MenuItemCopyPlainText = "copy-as-plain-text"
	MenuItemToggleExpand  = "toggle-expand"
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
	Open          string
	Copy          string
	CopyMarkdown  string
	CopyPlainText string
	Expand        string
	Collapse      string
}

// MenuItems derives a block's menu from what it can do, in a fixed order:
// open, copy, the named copy flavours, expand. A block with no capability gets
// no block items, which leaves the caller's generic menu untouched — the same
// fallback rule as a click with no opinion.
func MenuItems(caps Capabilities, click ClickContext, labels MenuLabels) []MenuItem {
	var items []MenuItem
	if caps.ClickAction(click) == ClickOpen {
		items = append(items, MenuItem{ID: MenuItemOpen, Label: labels.Open, Enabled: true})
	}
	items = appendCopyItems(items, caps, labels)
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

// appendCopyItems adds the copy group: one unqualified copy of the richest
// flavour the block offers, plus the two text flavours by name when the
// unqualified copy is not already them. A block whose CopySource offers no
// flavour gets no copy item, so the row never promises data the clipboard
// would not receive.
func appendCopyItems(items []MenuItem, caps Capabilities, labels MenuLabels) []MenuItem {
	source, ok := caps.CopySource()
	if !ok {
		return items
	}
	flavours := source.Flavours()
	best := bestFlavour(flavours)
	if best == "" {
		return items
	}
	items = append(items, MenuItem{ID: MenuItemCopy, Label: labels.Copy, Enabled: true})
	if best != MIMEMarkdown && offersFlavour(flavours, MIMEMarkdown) {
		items = append(items, MenuItem{ID: MenuItemCopyMarkdown, Label: labels.CopyMarkdown, Enabled: true})
	}
	if best != MIMEText && offersFlavour(flavours, MIMEText) {
		items = append(items, MenuItem{ID: MenuItemCopyPlainText, Label: labels.CopyPlainText, Enabled: true})
	}
	return items
}

// bestFlavour is what an unqualified copy means: the richest representation a
// target could paste, so HTML before Markdown before plain text.
func bestFlavour(flavours []Flavour) string {
	switch {
	case offersFlavour(flavours, MIMEHTML):
		return MIMEHTML
	case offersFlavour(flavours, MIMEMarkdown):
		return MIMEMarkdown
	case offersFlavour(flavours, MIMEText):
		return MIMEText
	}
	return ""
}

// offersFlavour reports whether the block can really produce this format: an
// empty payload is not an offering, so a menu never promises an empty copy.
func offersFlavour(flavours []Flavour, mime string) bool {
	for _, f := range flavours {
		if f.MIME == mime && len(f.Data) > 0 {
			return true
		}
	}
	return false
}

// CopyFlavour is what a copy item puts on the clipboard: the richest flavour
// for MenuItemCopy, or the named MIME for the two explicit items. The mapping
// from item to format stays here, so the caller never learns a MIME.
func CopyFlavour(caps Capabilities, item string) (Flavour, bool) {
	source, ok := caps.CopySource()
	if !ok {
		return Flavour{}, false
	}
	flavours := source.Flavours()
	var mime string
	switch item {
	case MenuItemCopy:
		mime = bestFlavour(flavours)
	case MenuItemCopyMarkdown:
		mime = MIMEMarkdown
	case MenuItemCopyPlainText:
		mime = MIMEText
	default:
		return Flavour{}, false
	}
	for _, f := range flavours {
		if f.MIME == mime && len(f.Data) > 0 {
			return f, true
		}
	}
	return Flavour{}, false
}
