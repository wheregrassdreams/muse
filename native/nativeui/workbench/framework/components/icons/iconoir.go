package icons

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// Iconoir (MIT, © 2021 Luca Burgio, https://iconoir.com) is a third source,
// used outside the catalog on purpose: the sidebar's vault mark and its two
// actions were chosen from this set one by one, so the Icon set switch does
// not drag them along with it. The contract is the catalog's own: 24 viewBox,
// a 1.5 stroke and currentColor, which is the weight a 16-DIP button wants.
var iconoir = map[string]string{
	"search":      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M17 17L21 21"/><path d="M3 11C3 15.4183 6.58172 19 11 19C13.213 19 15.2161 18.1015 16.6644 16.6493C18.1077 15.2022 19 13.2053 19 11C19 6.58172 15.4183 3 11 3C6.58172 3 3 6.58172 3 11Z"/></svg>`,
	"edit":        `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 21L12 21H21"/><path d="M12.2218 5.82839L15.0503 2.99996L20 7.94971L17.1716 10.7781M12.2218 5.82839L6.61522 11.435C6.42769 11.6225 6.32233 11.8769 6.32233 12.1421L6.32233 16.6776L10.8579 16.6776C11.1231 16.6776 11.3774 16.5723 11.565 16.3847L17.1716 10.7781M12.2218 5.82839L17.1716 10.7781"/></svg>`,
	"edit-pencil": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M14.3632 5.65156L15.8431 4.17157C16.6242 3.39052 17.8905 3.39052 18.6716 4.17157L20.0858 5.58579C20.8668 6.36683 20.8668 7.63316 20.0858 8.41421L18.6058 9.8942M14.3632 5.65156L4.74749 15.2672C4.41542 15.5993 4.21079 16.0376 4.16947 16.5054L3.92738 19.2459C3.87261 19.8659 4.39148 20.3848 5.0115 20.33L7.75191 20.0879C8.21972 20.0466 8.65806 19.8419 8.99013 19.5099L18.6058 9.8942M14.3632 5.65156L18.6058 9.8942"/></svg>`,
	"repository":  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M4 19V5C4 3.89543 4.89543 3 6 3H19.4C19.7314 3 20 3.26863 20 3.6V16.7143"/><path d="M15 17V22L17.5 20.4L20 22V17"/><path d="M6 17L20 17"/><path d="M6 17C4.89543 17 4 17.8954 4 19C4 20.1046 4.89543 21 6 21H11.5"/></svg>`,
}

var iconoirParsed sync.Map

func iconoirIcon(name string) *ui.SVG {
	if cached, ok := iconoirParsed.Load(name); ok {
		return cached.(*ui.SVG)
	}
	source, ok := iconoir[name]
	if !ok {
		panic("nativeui/icons: missing Iconoir icon " + name)
	}
	icon := ui.MustParseSVG([]byte(source))
	actual, _ := iconoirParsed.LoadOrStore(name, icon)
	return actual.(*ui.SVG)
}

// IconoirSearch is the sidebar's search mark.
func IconoirSearch() *ui.SVG { return iconoirIcon("search") }

// IconoirEdit is the "new" mark: a sheet with a pencil.
func IconoirEdit() *ui.SVG { return iconoirIcon("edit") }

// IconoirEditPencil is the bare pencil, the other candidate for "new".
func IconoirEditPencil() *ui.SVG { return iconoirIcon("edit-pencil") }

// IconoirRepository is the vault's mark: a shelf with a bookmark tab.
func IconoirRepository() *ui.SVG { return iconoirIcon("repository") }
