// Command stylelab is the development harness for the app's type choices. It
// embeds a folder of downloaded faces (see fonts/fetch.sh), registers them in
// its own window, and writes what the picker lands on as the app's font
// preference — the same settings.json section the product reads on its next
// launch.
//
// The switches the panel once offered for icons, tab paints and spacing
// guides went away with the choices they changed: the product builds carry one
// shipped answer each now, so there is nothing left to compare.
package main

import (
	"embed"
	"log"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/platform"
)

// Every candidate face is built in so the lab can compare them without a
// second copy beside the executable. The placeholders keep both patterns
// matching when the folder holds no downloaded face at all; see faces.go.
//
//go:embed fonts/*.ttf fonts/*.otf
var faceFiles embed.FS

// weightCycle is the weights the weight chip offers, the same steps the
// heading derivation in the app expects (the chosen heading weight is what
// H3 to H6 take, and H1 and H2 one step above).
var weightCycle = [...]int{300, 400, 500, 600, 700, 800}

// lab is the harness's state: the font preference it edits, the families the
// embedded faces registered, and the one window that shows them.
var lab struct {
	mu    sync.Mutex
	store *platform.ConfigStore
	font  config.Font
	// fontSignal is what the retained panel follows: the view is made once, so
	// a family or weight change has to arrive as a signal, not as a new frame.
	fontSignal *ui.Signal[config.Font]
	families   []string
	window     *mygo.Window
}

func main() {
	registerFaces()
	lab.store = platform.NewConfigStore()
	prefs, err := lab.store.LoadPreferences()
	if err != nil {
		log.Printf("stylelab: cannot read settings: %v", err)
	}
	lab.font = prefs.Font
	lab.fontSignal = ui.NewSignal(lab.font)

	mygo.App.SetName("Style Lab")
	mygo.App.WhenReady(openLab)
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// registerFaces adds the candidate faces to the text engine before the first
// window asks it for text metrics.
func registerFaces() {
	families := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	// A family often ships several files for the styles it offers; the panel
	// offers the family, so one face per style is enough.
	seenStyle := make(map[faceStyle]bool, 8)
	for _, face := range embeddedFaces() {
		style := faceStyle{family: face.family, weight: face.weight}
		if seenStyle[style] {
			continue
		}
		seenStyle[style] = true
		if err := ui.RegisterFont(face.data, face.family); err != nil {
			log.Printf("stylelab: cannot register %s: %v", face.family, err)
			continue
		}
		if !seen[face.family] {
			seen[face.family] = true
			families = append(families, face.family)
		}
	}
	lab.families = families
}

// saveFont applies one edit to the font preference and persists it. A failed
// write is a log line rather than a dialog in the middle of a comparison; the
// product reads the file again on its next launch.
func saveFont(mutate func(*config.Font)) {
	lab.mu.Lock()
	mutate(&lab.font)
	font := lab.font
	lab.mu.Unlock()
	prefs, err := lab.store.LoadPreferences()
	if err != nil {
		log.Printf("stylelab: cannot read settings: %v", err)
	}
	prefs.Font = config.NormalizeFont(font)
	if err := lab.store.SavePreferences(prefs); err != nil {
		log.Printf("stylelab: cannot save settings: %v", err)
	}
	// The panel's chips and labels follow the signal; the window repaint is
	// only what shows the new face.
	if lab.fontSignal != nil {
		lab.fontSignal.Set(font)
	}
}

// cycleFamily advances one slot to the next family, wrapping from the last
// back to the system default. An empty choice keeps that slot's platform
// chain, so "System" leads the list.
func cycleFamily(f *config.FontChoice) {
	candidates := append([]string{""}, lab.families...)
	next := candidates[0]
	for i, family := range candidates {
		if family == f.Family {
			next = candidates[(i+1)%len(candidates)]
			break
		}
	}
	f.Family = next
}

// cycleWeight advances one slot through the weights the panel offers. A
// weight that is not in the cycle starts again at regular. The heading slot's
// choice is what H3 to H6 take in the product, with H1 and H2 one step above
// — the app applies that derivation when it reads the preference back.
func cycleWeight(f *config.FontChoice) {
	next := 400
	for i, weight := range weightCycle {
		if weight == f.Weight {
			next = weightCycle[(i+1)%len(weightCycle)]
			break
		}
	}
	f.Weight = next
}
