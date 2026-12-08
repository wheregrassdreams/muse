package settings

import (
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// LocalizedAccentName projects the display label for an accent preset.
func LocalizedAccentName(id string) string {
	switch id {
	case "orange":
		return i18n.AccentOrange()
	case "yellow":
		return i18n.AccentYellow()
	case "green":
		return i18n.AccentGreen()
	case "blue":
		return i18n.AccentBlue()
	case "purple":
		return i18n.AccentPurple()
	case "pink":
		return i18n.AccentPink()
	default:
		return i18n.AccentRed()
	}
}
