// Package fontlab is a development-only font comparison harness. It embeds a
// folder of downloaded faces, registers them beside the shipped document face,
// and remembers which family and weight the document, headings, code and
// window chrome are drawn in.
//
// Nothing here runs unless MUSE_FONT_LAB=1: the embed still makes the candidate
// fonts part of a dev build, but a normal launch never pays for parsing them or
// for the panel drawn in the window's overlay.
package fontlab

import (
	"embed"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"

	"muse/typography"
)

// Every candidate face is built in so the lab can compare them without a
// second copy beside the executable. The placeholders keep both patterns
// matching when the folder holds no downloaded face at all; see faces.go.
//
//go:embed fonts/*.ttf fonts/*.otf
var faceFiles embed.FS

// Enabled reports whether this launch asked for the lab. Reading the variable
// on every call keeps the wiring in nativeui honest: with it unset, none of the
// overrides below return a family.
func Enabled() bool { return os.Getenv("MUSE_FONT_LAB") == "1" }

// target is one slot in the panel. The order is also the order the panel draws.
type target int

const (
	document target = iota
	heading
	code
	chrome
	targetCount
)

var targetLabels = [targetCount]string{"正文", "标题", "代码", "界面"}

// choice is what one target is drawn in. Chrome's weight is kept only so the
// row has something to cycle; the chrome theme has one family, not weights.
type choice struct {
	Family string `json:"family"`
	Weight int    `json:"weight"`
}

type savedChoices struct {
	Document choice `json:"document"`
	Heading  choice `json:"heading"`
	Code     choice `json:"code"`
	Chrome   choice `json:"chrome"`
}

var lab struct {
	mu       sync.RWMutex
	choices  [targetCount]choice
	families []string
}

var registerOnce sync.Once

// Register adds the candidate faces to the text engine and restores the last
// choices. It must run before the first window asks for text metrics, beside
// fonts.Register, or the editor shapes its first frame with a face the engine
// does not have yet.
func Register() {
	if !Enabled() {
		return
	}
	registerOnce.Do(func() {
		families := make([]string, 0, 8)
		seen := make(map[string]bool, 8)
		// A family often ships several files for the styles it offers; the
		// panel offers the family, so one face per style is enough.
		seenStyle := make(map[faceStyle]bool, 8)
		for _, face := range embeddedFaces() {
			style := faceStyle{family: face.family, weight: face.weight}
			if seenStyle[style] {
				continue
			}
			seenStyle[style] = true
			if err := ui.RegisterFont(face.data, face.family); err != nil {
				log.Printf("fontlab: cannot register %s: %v", face.family, err)
				continue
			}
			if !seen[face.family] {
				seen[face.family] = true
				families = append(families, face.family)
			}
		}

		lab.mu.Lock()
		defer lab.mu.Unlock()
		lab.families = families
		defaults := defaultChoices(families)
		loaded, err := readChoices()
		switch {
		case errors.Is(err, os.ErrNotExist):
			// The first launch settles the defaults on disk, so the next one
			// starts from the same faces even if a download has disappeared.
			lab.choices = defaults
			saveLocked()
		case err != nil:
			log.Printf("fontlab: using defaults: %v", err)
			lab.choices = defaults
		default:
			lab.choices = withDefaults(loaded, defaults)
		}
		applyHeadingWeightsLocked()
	})
}

// DocumentFamily is the family the note body is set in, or "" to leave the
// platform chain alone.
func DocumentFamily() string { return selectedFamily(document) }

// HeadingFamily is the family the heading scale is set in, or "".
func HeadingFamily() string { return selectedFamily(heading) }

// DocumentWeight is the weight the note body is drawn at.
func DocumentWeight() int { return selectedWeight(document) }

// CodeWeight is the weight code and inline code are drawn at.
func CodeWeight() int { return selectedWeight(code) }

// HeadingWeights is the two weights the heading scale should take: the chosen
// one for H3 to H6, and a step above it for H1 and H2, which is what keeps the
// shipped 700 and 600 apart when the default 600 is selected.
func HeadingWeights() (h12, h36 int) {
	w := selectedWeight(heading)
	if w <= 0 {
		w = 600
	}
	return min(w+100, 900), w
}

// CodeFamily is the family code and inline code are set in, or "" to keep the
// platform's monospaced face.
func CodeFamily() string { return selectedFamily(code) }

// ChromeFamily is the family the window's widgets are set in, or "" to keep the
// system's.
func ChromeFamily() string { return selectedFamily(chrome) }

func selectedFamily(t target) string {
	if !Enabled() {
		return ""
	}
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.choices[t].Family
}

func selectedWeight(t target) int {
	if !Enabled() {
		return 0
	}
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.choices[t].Weight
}

func defaultChoices(families []string) [targetCount]choice {
	first := ""
	if len(families) > 0 {
		first = families[0]
	}
	var defaults [targetCount]choice
	defaults[document] = choice{Family: first, Weight: 400}
	defaults[heading] = choice{Family: first, Weight: 600}
	defaults[code] = choice{Weight: 400}
	defaults[chrome] = choice{Weight: 400}
	return defaults
}

// withDefaults repairs a file that predates a field or was edited by hand,
// without discarding the choices it did make.
func withDefaults(loaded, defaults [targetCount]choice) [targetCount]choice {
	if loaded[document].Family == "" {
		loaded[document].Family = defaults[document].Family
	}
	if loaded[document].Weight <= 0 {
		loaded[document].Weight = defaults[document].Weight
	}
	if loaded[heading].Family == "" {
		loaded[heading].Family = loaded[document].Family
	}
	if loaded[heading].Weight <= 0 {
		loaded[heading].Weight = defaults[heading].Weight
	}
	if loaded[code].Weight <= 0 {
		loaded[code].Weight = defaults[code].Weight
	}
	if loaded[chrome].Weight <= 0 {
		loaded[chrome].Weight = defaults[chrome].Weight
	}
	return loaded
}

// cycleFamily advances one target to the next registered family. An empty
// choice, the system default, enters the list at its first face.
func cycleFamily(t target) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if len(lab.families) == 0 {
		return
	}
	next := lab.families[0]
	for i, family := range lab.families {
		if family == lab.choices[t].Family {
			next = lab.families[(i+1)%len(lab.families)]
			break
		}
	}
	lab.choices[t].Family = next
	saveLocked()
}

var weightCycle = [...]int{300, 400, 500, 600, 700, 800}

// cycleWeight advances one target through the weights the panel offers. A
// weight that is not in the cycle starts again at regular.
func cycleWeight(t target) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	next := 400
	for i, weight := range weightCycle {
		if weight == lab.choices[t].Weight {
			next = weightCycle[(i+1)%len(weightCycle)]
			break
		}
	}
	lab.choices[t].Weight = next
	if t == heading {
		applyHeadingWeightsLocked()
	}
	saveLocked()
}

// applyHeadingWeightsLocked keeps the heading scale a step apart: the selected
// weight is what H3 to H6 take, and H1 and H2 one step above it, matching the
// 700 and 600 the scale shipped with when the default 600 is selected.
func applyHeadingWeightsLocked() {
	weight := lab.choices[heading].Weight
	if weight <= 0 {
		weight = 600
	}
	typography.SetHeadingWeights(min(weight+100, 900), weight)
}

func configDir() string {
	if dir := os.Getenv("MUSE_CONFIG_DIR"); dir != "" {
		return dir
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "Muse")
}

func configPath() string { return filepath.Join(configDir(), "fontlab.json") }

func readChoices() ([targetCount]choice, error) {
	data, err := os.ReadFile(configPath())
	if err != nil {
		return [targetCount]choice{}, err
	}
	var file savedChoices
	if err := json.Unmarshal(data, &file); err != nil {
		return [targetCount]choice{}, err
	}
	var choices [targetCount]choice
	choices[document] = file.Document
	choices[heading] = file.Heading
	choices[code] = file.Code
	choices[chrome] = file.Chrome
	return choices, nil
}

// saveLocked writes the choices for the next launch. The caller holds lab.mu.
// The lab is a development tool, so a failed write is a log line rather than a
// dialog in the middle of a comparison.
func saveLocked() {
	data, err := json.MarshalIndent(savedChoices{
		Document: lab.choices[document],
		Heading:  lab.choices[heading],
		Code:     lab.choices[code],
		Chrome:   lab.choices[chrome],
	}, "", "  ")
	if err != nil {
		log.Printf("fontlab: cannot encode choices: %v", err)
		return
	}
	dir := configDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("fontlab: cannot create %s: %v", dir, err)
		return
	}
	if err := os.WriteFile(configPath(), append(data, '\n'), 0o600); err != nil {
		log.Printf("fontlab: cannot save choices: %v", err)
	}
}
