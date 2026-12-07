//go:build !stylelab

package stylelab

import "github.com/egoist/mygo/ui"

// Box and its registry exist in a normal build only so the call sites compile:
// nothing registers, nothing draws.
type Box struct {
	Group     string
	Name      string
	Rect      ui.Rect
	Container bool
}

const (
	GroupChrome  = "chrome"
	GroupTabs    = "tabs"
	GroupSidebar = "sidebar"
	GroupPage    = "page"
	GroupContent = "content"
)

func RegisterBox(Box)                {}
func ResetBoxes()                    {}
func Boxes() []Box                   { return nil }
func EnabledGroups() map[string]bool { return nil }
func GroupOn(string) bool            { return false }
