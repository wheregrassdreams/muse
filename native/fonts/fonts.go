//go:build !nofonts

// Package fonts carries the document face Muse ships, so every platform draws
// the same type without asking the user to install anything.
//
// OPPO Sans is bundled under the family name "OPPO Sans": three weights cover
// the heading scale (regular body, medium for H3–H6, bold for H1/H2 and
// strong emphasis). See README.md in this directory for the licence note.
package fonts

import (
	_ "embed"
	"log"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed OPPOSans-Regular.ttf
var regular []byte

//go:embed OPPOSans-Medium.ttf
var medium []byte

//go:embed OPPOSans-Bold.ttf
var bold []byte

// Family is the name the registered faces are offered under.
const Family = "OPPO Sans"

var registerOnce sync.Once

// Register adds the bundled faces to the text engine. It must run before the
// first window is created; later calls do nothing.
func Register() {
	registerOnce.Do(func() {
		for _, face := range [][]byte{regular, medium, bold} {
			if err := ui.RegisterFont(face, Family); err != nil {
				log.Printf("fonts: cannot register %s: %v", Family, err)
			}
		}
	})
}
