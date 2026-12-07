// Package stylelab is a development-only style harness. It keeps the two
// choices the running app can switch between: the icon set, and whether a tab
// carries a resident close slot or shows its close only under the pointer.
//
// This file is built only with -tags stylelab: a normal build takes stub.go
// instead, so the panel never enters a shipped binary and every call site
// compiles unchanged.
//go:build stylelab

package stylelab

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The values the panel offers. They are strings rather than enums so the JSON
// file stays readable and an unknown value from an older file is easy to spot.
const (
	// Lucide is the catalog the app ships: the default, and the only set a
	// production build has.
	Lucide = "lucide"
	// Solar is the linear set the lab compares against it. Only the ids the
	// icons package maps change; everything else keeps its Lucide mark.
	Solar = "solar"

	// Solid is the shipped active tab: an opaque paper pill. Glass is the
	// Dia-style chosen tab: a translucent wash with a hairline and a soft lift.
	Solid = "solid"
	Glass = "glass"
	// Joined is the browser-tab look: the chosen tab takes the page's own
	// surface and reaches its top edge, so the tab reads as an extension of the
	// page rather than a chip on the bar.
	Joined = "joined"
	// Tinted marks the chosen tab with the window accent instead of ink.
	Tinted = "tinted"

	// Resident keeps the close slot in the tab's flow. It is the default, so
	// the lab starts on the layout the app ships.
	Resident = "resident"
	// Hover takes the close out of the flow and overlays it on the title's
	// dissolved trailing end.
	Hover = "hover"

	// Guides draws the spacing grid over the main window: four-DIP lines, a
	// sixteen-DIP major line, and the chrome band's own two edges.
	GuideOff = "off"
	GuideOn  = "on"
)

// Enabled reports whether this build carries the style lab.
func Enabled() bool { return true }

// Section is one group another development harness contributes to the panel.
// It is registered rather than imported: the icons package already imports
// this one, and a font harness that imports icons would close the cycle.
type Section struct {
	Label  string
	Height int
	Render func(c *ui.Context, changed func())
}

var sections []Section

// RegisterSection adds a group to the panel and grows the window by its
// height. Harnesses call it from init, before any window is opened.
func RegisterSection(section Section) {
	if section.Render == nil {
		return
	}
	sections = append(sections, section)
	WindowHeight += section.Height
}

// lab is read while windows draw, so a choice is one short critical section;
// writes are the rare path and may save to disk while holding it.
var lab struct {
	mu       sync.RWMutex
	iconSet  string
	tabClose string
	guides   bool
	tabStyle string
	grid     bool
	// groups are the overlay layers the panel has switched on, by name.
	groups map[string]bool
	// canvas and paper are the two background moves in percent, -20 to 20:
	// the window's base and the page the editor draws on.
	canvas, paper int
}

// savedState is the on-disk shape. Unknown or missing fields fall back to the
// defaults, so a file written by an older lab still opens.
type savedState struct {
	IconSet  string `json:"iconSet"`
	TabClose string `json:"tabClose"`
	TabStyle string `json:"tabStyle"`
	Guides   bool   `json:"guides"`
	Grid     bool   `json:"grid"`
	Canvas   int    `json:"canvas"`
	Paper    int    `json:"paper"`
}

func init() {
	lab.iconSet, lab.tabClose, lab.guides = Lucide, Resident, true
	lab.tabStyle = Solid
	lab.groups = map[string]bool{GroupChrome: true, GroupPage: true}
	loaded, err := readState()
	switch {
	case errors.Is(err, os.ErrNotExist):
		// First run: the defaults are already in place.
	case err != nil:
		log.Printf("stylelab: using defaults: %v", err)
	default:
		if loaded.IconSet == Solar {
			lab.iconSet = Solar
		}
		if loaded.TabClose == Hover {
			lab.tabClose = Hover
		}
		if loaded.TabStyle == Glass || loaded.TabStyle == Tinted || loaded.TabStyle == Joined {
			lab.tabStyle = loaded.TabStyle
		}
		lab.guides = loaded.Guides
		lab.grid = loaded.Grid
		if loaded.Canvas >= -20 && loaded.Canvas <= 20 {
			lab.canvas = loaded.Canvas
		}
		if loaded.Paper >= -20 && loaded.Paper <= 20 {
			lab.paper = loaded.Paper
		}
	}
}

// CanvasMove is the window base's move in percent, -20 to 20.
func CanvasMove() int {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.canvas
}

// SetCanvasMove moves the window's base and saves the choice.
func SetCanvasMove(percent int) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.canvas == clampPercent(percent) {
		return
	}
	lab.canvas = clampPercent(percent)
	saveLocked()
}

// PaperMove is the page's move in percent, -20 to 20.
func PaperMove() int {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.paper
}

// SetPaperMove moves the page the editor draws on and saves the choice.
func SetPaperMove(percent int) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.paper == clampPercent(percent) {
		return
	}
	lab.paper = clampPercent(percent)
	saveLocked()
}

func clampPercent(v int) int {
	if v < -20 {
		return -20
	}
	if v > 20 {
		return 20
	}
	return v
}

// IconSet is the icon set the app should draw with.
func IconSet() string {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.iconSet
}

// TabStyle is how the active tab is painted.
func TabStyle() string {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.tabStyle
}

// SetTabStyle chooses the active tab's paint and saves the choice.
func SetTabStyle(style string) {
	if style != Glass && style != Tinted && style != Joined {
		style = Solid
	}
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.tabStyle == style {
		return
	}
	lab.tabStyle = style
	saveLocked()
}

// Guides reports whether the spacing grid is drawn over the main window.
func Guides() bool {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.guides
}

// GroupOn reports whether one overlay group is drawn.
func GroupOn(group string) bool {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.groups[group]
}

// SetGroup turns one overlay group on or off and saves the choice.
func SetGroup(group string, on bool) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.groups == nil {
		lab.groups = map[string]bool{}
	}
	if lab.groups[group] == on {
		return
	}
	lab.groups[group] = on
	saveLocked()
}

// Grid reports whether the fine four-DIP mesh is drawn as well. It is off by
// default: at 2x it is dense enough to hide the edges it is meant to judge.
func Grid() bool {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.grid
}

// SetGrid turns the fine mesh on or off and saves the choice.
func SetGrid(on bool) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.grid == on {
		return
	}
	lab.grid = on
	saveLocked()
}

// SetGuides turns the spacing grid on or off and saves the choice.
func SetGuides(on bool) {
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.guides == on {
		return
	}
	lab.guides = on
	saveLocked()
}

// TabClose is how a tab offers its close control.
func TabClose() string {
	lab.mu.RLock()
	defer lab.mu.RUnlock()
	return lab.tabClose
}

// SetIconSet chooses the icon set. An unknown value falls back to Lucide, so
// the app can always draw something.
func SetIconSet(set string) {
	if set != Solar {
		set = Lucide
	}
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.iconSet == set {
		return
	}
	lab.iconSet = set
	saveLocked()
}

// SetTabClose chooses how tabs offer their close control. An unknown value
// falls back to the shipped resident layout.
func SetTabClose(mode string) {
	if mode != Hover {
		mode = Resident
	}
	lab.mu.Lock()
	defer lab.mu.Unlock()
	if lab.tabClose == mode {
		return
	}
	lab.tabClose = mode
	saveLocked()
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

func configPath() string { return filepath.Join(configDir(), "stylelab.json") }

func readState() (savedState, error) {
	data, err := os.ReadFile(configPath())
	if err != nil {
		return savedState{}, err
	}
	var file savedState
	if err := json.Unmarshal(data, &file); err != nil {
		return savedState{}, err
	}
	return file, nil
}

// saveLocked writes the choices for the next launch. The caller holds lab.mu.
// The lab is a development tool, so a failed write is a log line rather than a
// dialog in the middle of a comparison.
func saveLocked() {
	data, err := json.MarshalIndent(savedState{
		IconSet:  lab.iconSet,
		TabClose: lab.tabClose,
		TabStyle: lab.tabStyle,
		Guides:   lab.guides,
		Canvas:   lab.canvas,
		Paper:    lab.paper,
	}, "", "  ")
	if err != nil {
		log.Printf("stylelab: cannot encode choices: %v", err)
		return
	}
	dir := configDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("stylelab: cannot create %s: %v", dir, err)
		return
	}
	if err := os.WriteFile(configPath(), append(data, '\n'), 0o600); err != nil {
		log.Printf("stylelab: cannot save choices: %v", err)
	}
}
