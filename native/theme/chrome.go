package theme

import "github.com/egoist/mygo/ui"

// Chrome surfaces for the redesigned shell. Feature packages use these
// semantic colors instead of hard-coded hex values so light and dark mode
// stay in step. The neutral greys deliberately avoid the warm/beige cast the
// first pass picked up from the prototype's wallpaper.
func Canvas(dark bool) ui.Color {
	if dark {
		return ui.Hex("#181818")
	}
	return ui.Hex("#e5e5e5")
}

// Page is the surface a content pane paints behind its cards. It sits a
// step lighter than Canvas, near the cards themselves, so a frosted header
// over them changes tone as little as Craft's does; the sidebar keeps the
// window's own canvas.
func Page(dark bool) ui.Color {
	if dark {
		return ui.Hex("#1d1d1d")
	}
	return ui.Hex("#f2f2f2")
}

// Chrome is the separate tab-strip surface used above a flush editor. It is
// deliberately distinct from Canvas so the strip reads as a bar, not as the
// window's base background left exposed.
func Chrome(dark bool) ui.Color {
	if dark {
		return ui.Hex("#141414")
	}
	return ui.Hex("#d9d9d9")
}

func Paper(dark bool) ui.Color {
	if dark {
		return ui.Hex("#202020")
	}
	return ui.Hex("#fbfbfb")
}

func PaperBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09)
	}
	return ui.RGBA(0, 0, 0, 0.07)
}

func SidebarSelected(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.075)
}

func SidebarIcon(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.60)
	}
	return ui.RGBA(0, 0, 0, 0.42)
}

func SidebarText(dark bool) ui.Color {
	if dark {
		return ui.Hex("#ededed")
	}
	return ui.Hex("#262626")
}

func Eyebrow(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.50)
	}
	return ui.RGBA(0, 0, 0, 0.42)
}

func Divider(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09)
	}
	return ui.RGBA(0, 0, 0, 0.09)
}
