package tabs_test

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	tabsui "github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// parityGoldenDir is relative to this package's directory, which is where the
// go test binary runs.
const parityGoldenDir = "testdata/parity"

// SceneMode names the host layout a scene is drawn for. The strings match the
// shipped shell's vocabulary so the reference driver can map them without the
// spec importing product code.
type SceneMode string

const (
	ModeCard  SceneMode = "card"
	ModeFlat  SceneMode = "flat"
	ModeStrip SceneMode = "strip"
)

// SceneStyle names the pill surface treatment.
type SceneStyle string

const (
	StyleInline   SceneStyle = "inline"
	StyleFloating SceneStyle = "floating"
	StyleChrome   SceneStyle = "chrome"
)

// SurfaceKind is the colour behind the strip, which the overflow fades
// dissolve into. Auto follows the style the way the shell does: canvas for the
// floating card, paper for the inline surfaces, chrome for the browser strip.
type SurfaceKind string

const (
	SurfaceAuto   SurfaceKind = "auto"
	SurfaceCanvas SurfaceKind = "canvas"
	SurfacePaper  SurfaceKind = "paper"
	SurfaceChrome SurfaceKind = "chrome"
)

// ThumbnailKind selects a deterministic bitmap the reference driver builds.
// The spec names the bitmap instead of holding pixels, so this file stays
// free of UI dependencies.
type ThumbnailKind string

const (
	ThumbnailNone    ThumbnailKind = ""
	ThumbnailChecker ThumbnailKind = "checker"
)

// TabEdge selects a point on a tab's box for a scripted interaction.
type TabEdge string

const (
	EdgeCenter TabEdge = "center"
	EdgeLeft   TabEdge = "left"
	EdgeRight  TabEdge = "right"
)

// StepKind is one scripted action. The reference driver executes steps in
// order; a checkpoint step captures the tester's image under a stable name.
type StepKind string

const (
	StepFrame        StepKind = "frame"
	StepAdvance      StepKind = "advance"
	StepCheckpoint   StepKind = "checkpoint"
	StepHoverTab     StepKind = "hover-tab"
	StepHoverPoint   StepKind = "hover-point"
	StepPressTab     StepKind = "press-tab"
	StepPressPoint   StepKind = "press-point"
	StepMoveToTab    StepKind = "move-to-tab"
	StepMoveToPoint  StepKind = "move-to-point"
	StepDragToTab    StepKind = "drag-to-tab"
	StepDragToPoint  StepKind = "drag-to-point"
	StepRelease      StepKind = "release"
	StepReleaseAtTab StepKind = "release-at-tab"
	StepWheelTab     StepKind = "wheel-tab"
	StepWheelPoint   StepKind = "wheel-point"
	StepScrollRatio  StepKind = "scroll-ratio"
	StepActivateTab  StepKind = "activate-tab"
	StepClickMore    StepKind = "click-more"
)

// SceneTab is one tab's state in a scene.
type SceneTab struct {
	ID        string
	Title     string
	Path      string
	Type      string
	Active    bool
	Dirty     bool
	Image     bool
	Thumbnail ThumbnailKind
}

// SceneMenuItem is one entry of the flat bar's more menu.
type SceneMenuItem struct {
	ID      string
	Label   string
	Enabled bool
}

// PressSpec is the host-computed press feedback: the named tab is squeezed
// horizontally by ScaleX (1 at rest, below 1 while held).
type PressSpec struct {
	Tab    int
	ScaleX float32
}

// SceneStep is one scripted interaction. Tab-relative steps use Tab as an
// index into Scene.Tabs and Edge/DX/DY to place the pointer on its box.
// Point steps use X/Y in window DIPs. The zero Tab is index 0; kinds that do
// not use a field ignore it.
type SceneStep struct {
	Kind       StepKind
	Tab        int
	Edge       TabEdge
	DX, DY     float32
	X, Y       float32
	Ratio      float32
	DurationMS int
	Precise    bool
	Checkpoint string
}

// Scene is one frozen frame of the shipped strip: the presentation state,
// the window, and the scripted interactions whose checkpoints are captured.
type Scene struct {
	Name string
	// Width and Height are DIPs. Scale is the pixel density: 1 is the default,
	// 2 captures the retina path at twice the pixels.
	Width, Height int
	Scale         int
	Dark          bool
	ReduceMotion  bool

	Mode  SceneMode
	Style SceneStyle
	// Surface is the colour behind the strip. Auto selects the shell's own
	// surface for Mode/Style.
	Surface SurfaceKind

	Tabs []SceneTab

	ShowHome   bool
	HomeActive bool

	ShowHistory bool
	CanBack     bool
	CanForward  bool

	ShowInfo  bool
	ShowMore  bool
	MoreItems []SceneMenuItem

	RightInset  float32
	HideTooltip bool
	// Join asks the view to fill its join model. The shipped renderer in this
	// revision draws no tongue, but the state is part of the frozen contract.
	Join  bool
	Press *PressSpec

	Steps []SceneStep
}

// PixelWidth is the golden image width at the scene's scale.
func (s Scene) PixelWidth() int {
	return s.Width * s.scale()
}

// PixelHeight is the golden image height at the scene's scale.
func (s Scene) PixelHeight() int {
	return s.Height * s.scale()
}

func (s Scene) scale() int {
	if s.Scale <= 0 {
		return 1
	}
	return s.Scale
}

// Checkpoints returns the scene's checkpoint names in script order.
func (s Scene) Checkpoints() []string {
	var out []string
	for _, step := range s.Steps {
		if step.Kind == StepCheckpoint {
			out = append(out, step.Checkpoint)
		}
	}
	return out
}

// Clone makes an independent copy, so the negative-control test can mutate a
// scene without touching the declared matrix.
func (s Scene) Clone() Scene {
	out := s
	out.Tabs = append([]SceneTab(nil), s.Tabs...)
	out.MoreItems = append([]SceneMenuItem(nil), s.MoreItems...)
	out.Steps = append([]SceneStep(nil), s.Steps...)
	if s.Press != nil {
		press := *s.Press
		out.Press = &press
	}
	return out
}

// Validate checks the invariants the rest of the rig relies on.
func (s Scene) Validate() error {
	if s.Name == "" {
		return fmt.Errorf("scene has an empty name")
	}
	if err := validateName("scene", s.Name); err != nil {
		return err
	}
	if s.Width < 200 || s.Height < 44 {
		return fmt.Errorf("scene %q: window %dx%d is too small for the %d-DIP bar", s.Name, s.Width, s.Height, 44)
	}
	if s.scale() != 1 && s.scale() != 2 {
		return fmt.Errorf("scene %q: scale %d, want 1 or 2", s.Name, s.scale())
	}
	switch s.Mode {
	case ModeCard, ModeFlat, ModeStrip:
	default:
		return fmt.Errorf("scene %q: unknown mode %q", s.Name, s.Mode)
	}
	switch s.Style {
	case StyleInline, StyleFloating, StyleChrome:
	default:
		return fmt.Errorf("scene %q: unknown style %q", s.Name, s.Style)
	}
	switch s.Surface {
	case "", SurfaceAuto, SurfaceCanvas, SurfacePaper, SurfaceChrome:
	default:
		return fmt.Errorf("scene %q: unknown surface %q", s.Name, s.Surface)
	}
	ids := map[string]bool{}
	active := 0
	for i, tab := range s.Tabs {
		if tab.ID == "" {
			return fmt.Errorf("scene %q: tab %d has no id", s.Name, i)
		}
		if ids[tab.ID] {
			return fmt.Errorf("scene %q: duplicate tab id %q", s.Name, tab.ID)
		}
		ids[tab.ID] = true
		if tab.Active {
			active++
		}
		switch tab.Thumbnail {
		case ThumbnailNone, ThumbnailChecker:
		default:
			return fmt.Errorf("scene %q: tab %q has unknown thumbnail %q", s.Name, tab.ID, tab.Thumbnail)
		}
	}
	if active > 1 {
		return fmt.Errorf("scene %q: %d active tabs, want at most one", s.Name, active)
	}
	if s.Press != nil && (s.Press.Tab < 0 || s.Press.Tab >= len(s.Tabs)) {
		return fmt.Errorf("scene %q: press tab %d is out of range", s.Name, s.Press.Tab)
	}
	if s.Press != nil && !(s.Press.ScaleX > 0 && s.Press.ScaleX < 1) {
		return fmt.Errorf("scene %q: press scale %v does not squeeze the pill", s.Name, s.Press.ScaleX)
	}
	if len(s.MoreItems) > 0 && !s.ShowMore {
		return fmt.Errorf("scene %q: more items are populated while the more button is hidden", s.Name)
	}
	if len(s.Steps) == 0 {
		return fmt.Errorf("scene %q: no scripted steps", s.Name)
	}
	seen := map[string]bool{}
	for i, step := range s.Steps {
		switch step.Kind {
		case StepFrame, StepAdvance, StepCheckpoint, StepHoverTab, StepHoverPoint,
			StepPressTab, StepPressPoint, StepMoveToTab, StepMoveToPoint,
			StepDragToTab, StepDragToPoint, StepRelease, StepReleaseAtTab,
			StepWheelTab, StepWheelPoint, StepScrollRatio, StepActivateTab, StepClickMore:
		default:
			return fmt.Errorf("scene %q: step %d has unknown kind %q", s.Name, i, step.Kind)
		}
		if tabStep(step.Kind) {
			if step.Tab < 0 || step.Tab >= len(s.Tabs) {
				return fmt.Errorf("scene %q: step %d (%s) tab %d is out of range", s.Name, i, step.Kind, step.Tab)
			}
			if s.Tabs[step.Tab].Title == "" {
				return fmt.Errorf("scene %q: step %d addresses an untitled tab; interactions need a unique title to find", s.Name, i)
			}
		}
		switch step.Edge {
		case "", EdgeCenter, EdgeLeft, EdgeRight:
		default:
			return fmt.Errorf("scene %q: step %d has unknown edge %q", s.Name, i, step.Edge)
		}
		if step.Kind == StepAdvance && step.DurationMS <= 0 {
			return fmt.Errorf("scene %q: step %d advances by %d ms", s.Name, i, step.DurationMS)
		}
		if step.Kind == StepCheckpoint {
			if err := validateName("checkpoint", step.Checkpoint); err != nil {
				return fmt.Errorf("scene %q: %w", s.Name, err)
			}
			if seen[step.Checkpoint] {
				return fmt.Errorf("scene %q: duplicate checkpoint %q", s.Name, step.Checkpoint)
			}
			seen[step.Checkpoint] = true
		}
	}
	if len(seen) == 0 {
		return fmt.Errorf("scene %q: no checkpoints", s.Name)
	}
	return nil
}

func tabStep(kind StepKind) bool {
	switch kind {
	case StepHoverTab, StepPressTab, StepMoveToTab, StepDragToTab, StepReleaseAtTab,
		StepWheelTab, StepActivateTab:
		return true
	}
	return false
}

func validateName(kind, name string) error {
	if name == "" {
		return fmt.Errorf("%s has an empty name", kind)
	}
	if strings.Contains(name, "--") {
		return fmt.Errorf("%s %q contains \"--\", which the golden file name uses as its separator", kind, name)
	}
	for _, r := range name {
		if unicode.IsLower(r) || unicode.IsDigit(r) || r == '-' {
			continue
		}
		return fmt.Errorf("%s %q contains %q; use lower-case letters, digits and single hyphens", kind, name, r)
	}
	return nil
}

// goldenPath is the on-disk location of one checkpoint's golden. It is
// relative to the package directory (go test's working directory).
func goldenPath(scene string, checkpoint string) string {
	return filepath.Join(parityGoldenDir, scene+"--"+checkpoint+".png")
}

func loadGolden(scene string, checkpoint string) (*image.RGBA, error) {
	path := goldenPath(scene, checkpoint)
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open golden %s: %w", path, err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("decode golden %s: %w", path, err)
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		b := img.Bounds()
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				rgba.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	}
	return rgba, nil
}

// ImageDiff reports an exact comparison: the first differing pixel and how
// many pixels differ.
type ImageDiff struct {
	Scene      string
	Checkpoint string
	WantW      int
	WantH      int
	GotW       int
	GotH       int
	Total      int
	Different  int
	FirstX     int
	FirstY     int
}

// Error makes a failed assertion readable: scene, checkpoint, both sizes,
// the first differing pixel and the differing pixel count.
func (d ImageDiff) Error() string {
	if d.WantW != d.GotW || d.WantH != d.GotH {
		return fmt.Sprintf("%s/%s: size %dx%d, want %dx%d", d.Scene, d.Checkpoint, d.GotW, d.GotH, d.WantW, d.WantH)
	}
	if d.Different == 0 {
		return ""
	}
	first := "none"
	if d.FirstX >= 0 {
		first = fmt.Sprintf("(%d,%d)", d.FirstX, d.FirstY)
	}
	return fmt.Sprintf("%s/%s: %d of %d pixels differ (%.2f%%), first at %s",
		d.Scene, d.Checkpoint, d.Different, d.Total, 100*float64(d.Different)/float64(max(d.Total, 1)), first)
}

// DiffImages compares two frames exactly, including alpha. It never
// tolerates a near match: parity is byte equality.
func DiffImages(want, got *image.RGBA, scene, checkpoint string) ImageDiff {
	diff := ImageDiff{Scene: scene, Checkpoint: checkpoint, FirstX: -1, FirstY: -1}
	if want == nil || got == nil {
		diff.WantW, diff.WantH = imageSize(want)
		diff.GotW, diff.GotH = imageSize(got)
		return diff
	}
	wb, gb := want.Bounds(), got.Bounds()
	diff.WantW, diff.WantH = wb.Dx(), wb.Dy()
	diff.GotW, diff.GotH = gb.Dx(), gb.Dy()
	diff.Total = diff.WantW * diff.WantH
	if diff.WantW != diff.GotW || diff.WantH != diff.GotH {
		return diff
	}
	for y := 0; y < diff.WantH; y++ {
		for x := 0; x < diff.WantW; x++ {
			wc := want.RGBAAt(wb.Min.X+x, wb.Min.Y+y)
			gc := got.RGBAAt(gb.Min.X+x, gb.Min.Y+y)
			if wc == gc {
				continue
			}
			if diff.Different == 0 {
				diff.FirstX, diff.FirstY = x, y
			}
			diff.Different++
		}
	}
	return diff
}

func imageSize(img *image.RGBA) (int, int) {
	if img == nil {
		return 0, 0
	}
	return img.Bounds().Dx(), img.Bounds().Dy()
}

// compareGolden is the single assertion the future clean-room renderer will
// use: exact RGBA equality against the frozen shipped frame.
func compareGolden(scene, checkpoint string, want, got *image.RGBA) error {
	diff := DiffImages(want, got, scene, checkpoint)
	if diff.WantW != diff.GotW || diff.WantH != diff.GotH || diff.Different > 0 {
		return diff
	}
	return nil
}

// ImageStats counts the distinct opaque-and-transparent colours in a frame.
// A flat frame (one colour) or an empty frame means the golden proves nothing.
func ImageStats(img *image.RGBA) (colors int, pixels int) {
	if img == nil {
		return 0, 0
	}
	b := img.Bounds()
	pixels = b.Dx() * b.Dy()
	seen := make(map[uint32]struct{})
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			seen[uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A)] = struct{}{}
			if len(seen) > 2 {
				return len(seen), pixels
			}
		}
	}
	return len(seen), pixels
}

// assertSubstantial is the anti-vacuous check every golden must pass: it has
// the scene's size, and it is neither empty nor a single flat colour.
func assertSubstantial(t *testing.T, scene Scene, checkpoint string, img *image.RGBA) {
	t.Helper()
	wantW, wantH := scene.PixelWidth(), scene.PixelHeight()
	if img == nil {
		t.Fatalf("%s/%s: no image captured", scene.Name, checkpoint)
	}
	b := img.Bounds()
	if b.Dx() != wantW || b.Dy() != wantH {
		t.Fatalf("%s/%s: image %dx%d, want %dx%d", scene.Name, checkpoint, b.Dx(), b.Dy(), wantW, wantH)
	}
	colors, pixels := ImageStats(img)
	if colors < 2 {
		t.Fatalf("%s/%s: image is a single flat colour (%d colors over %d pixels)", scene.Name, checkpoint, colors, pixels)
	}
	if pixels == 0 {
		t.Fatalf("%s/%s: image is empty", scene.Name, checkpoint)
	}
}

// numberedTabs is the strip's ordinary content: unique ids and titles that a
// scripted step can find by name.
func numberedTabs(n int) []SceneTab {
	tabs := make([]SceneTab, n)
	for i := range tabs {
		tabs[i] = SceneTab{
			ID:    fmt.Sprintf("t%02d", i),
			Title: fmt.Sprintf("Document %02d", i+1),
			Path:  fmt.Sprintf("Notes/Document %02d.md", i+1),
			Type:  "markdown",
		}
	}
	return tabs
}

func activateAt(tabs []SceneTab, index int) []SceneTab {
	for i := range tabs {
		tabs[i].Active = i == index
	}
	return tabs
}

func dirtyAt(tabs []SceneTab, index int) []SceneTab {
	if index >= 0 && index < len(tabs) {
		tabs[index].Dirty = true
	}
	return tabs
}

func restSteps() []SceneStep {
	return []SceneStep{
		{Kind: StepFrame},
		{Kind: StepCheckpoint, Checkpoint: "rest"},
	}
}

func checkpoint(name string) SceneStep {
	return SceneStep{Kind: StepCheckpoint, Checkpoint: name}
}

func hoverTab(index int) SceneStep {
	return SceneStep{Kind: StepHoverTab, Tab: index}
}

func pressTab(index int) SceneStep {
	return SceneStep{Kind: StepPressTab, Tab: index}
}

func moveToTab(index int, edge TabEdge, dx, dy float32) SceneStep {
	return SceneStep{Kind: StepMoveToTab, Tab: index, Edge: edge, DX: dx, DY: dy}
}

func dragToTab(index int, edge TabEdge, dx, dy float32) SceneStep {
	return SceneStep{Kind: StepDragToTab, Tab: index, Edge: edge, DX: dx, DY: dy}
}

func advance(ms int) SceneStep {
	return SceneStep{Kind: StepAdvance, DurationMS: ms}
}

func wheelAt(x, y, dx, dy float32) SceneStep {
	return SceneStep{Kind: StepWheelPoint, X: x, Y: y, DX: dx, DY: dy, Precise: true}
}

func scrollRatio(ratio float32) SceneStep {
	return SceneStep{Kind: StepScrollRatio, Ratio: ratio}
}

func activateTab(index int) SceneStep {
	return SceneStep{Kind: StepActivateTab, Tab: index}
}

// parityScenes is the frozen matrix. Each scene captures the shipped legacy
// renderer over the surface the shell paints behind it, with the production
// theme and font. Scripted scenes capture named checkpoints mid-interaction.
func parityScenes() []Scene {
	flatChrome := []SceneMenuItem{
		{ID: "collection-home", Label: "Collection home", Enabled: true},
		{ID: "archive", Label: "Archive", Enabled: true},
		{ID: "trash", Label: "Trash", Enabled: false},
	}

	cardThree := func(name string, dark bool) Scene {
		return Scene{
			Name: name, Width: 900, Height: 72, Dark: dark,
			Mode: ModeCard, Style: StyleFloating, Surface: SurfaceAuto,
			Tabs:  activateAt(numberedTabs(3), 1),
			Steps: restSteps(),
		}
	}

	return []Scene{
		// The four mode/style treatments the shell actually uses, in both
		// appearances.
		cardThree("style-card-floating-light", false),
		cardThree("style-card-floating-dark", true),
		{
			Name: "style-card-inline-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleInline, Tabs: activateAt(numberedTabs(3), 1),
			Steps: restSteps(),
		},
		{
			Name: "style-card-inline-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleInline, Tabs: activateAt(numberedTabs(3), 1),
			Steps: restSteps(),
		},
		{
			Name: "style-flat-inline-light", Width: 900, Height: 72,
			Mode: ModeFlat, Style: StyleInline, ShowHistory: true, CanBack: true, CanForward: true,
			ShowInfo: true, ShowMore: true, MoreItems: flatChrome,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "style-flat-inline-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeFlat, Style: StyleInline, ShowHistory: true, CanBack: true, CanForward: true,
			ShowInfo: true, ShowMore: true, MoreItems: flatChrome,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "style-strip-chrome-light", Width: 900, Height: 72,
			Mode: ModeStrip, Style: StyleChrome, Tabs: activateAt(numberedTabs(3), 1),
			Steps: restSteps(),
		},
		{
			Name: "style-strip-chrome-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeStrip, Style: StyleChrome, Tabs: activateAt(numberedTabs(3), 1),
			Steps: restSteps(),
		},
		// A retina capture, so the rig is not blind to the scale path.
		{
			Name: "style-card-floating-retina-light", Width: 450, Height: 72, Scale: 2,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 1),
			Steps: restSteps(),
		},

		// Strip counts and the active place.
		{
			Name: "counts-one-active-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(1), 0),
			Steps: restSteps(),
		},
		{
			Name: "counts-three-active-first-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 0),
			Steps: restSteps(),
		},
		{
			Name: "counts-three-active-last-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 2),
			Steps: restSteps(),
		},
		{
			Name: "counts-three-all-inactive-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: numberedTabs(3),
			Steps: restSteps(),
		},
		{
			Name: "counts-twelve-overflow-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(12), 5),
			Steps: restSteps(),
		},
		{
			Name: "counts-forty-overflow-dark", Width: 1400, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(40), 20),
			Steps: restSteps(),
		},
		{
			Name: "counts-empty-strip-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, ShowHome: true,
			Steps: restSteps(),
		},
		{
			Name: "counts-empty-strip-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeStrip, Style: StyleChrome,
			Steps: restSteps(),
		},

		// Titles the shell sees in the wild.
		{
			Name: "title-long-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: activateAt([]SceneTab{{
				ID: "long", Title: "A quarterly research brief with an unusually long descriptive title that no tab could ever hope to fit in one pill",
				Path: "Notes/Brief.md", Type: "markdown",
			}}, 0),
			Steps: restSteps(),
		},
		{
			Name: "title-cjk-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: activateAt([]SceneTab{
				{ID: "cjk-a", Title: "会议记录与决策", Path: "笔记/会议.md", Type: "markdown"},
				{ID: "cjk-b", Title: "项目计划书草案", Path: "笔记/计划.md", Type: "markdown"},
				{ID: "cjk-c", Title: "日本語のタイトル", Path: "ノート/日本語.md", Type: "markdown"},
			}, 1),
			Steps: restSteps(),
		},
		{
			Name: "title-empty-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: activateAt([]SceneTab{
				{ID: "empty", Title: "", Path: "Notes/Untitled.md", Type: "markdown"},
				{ID: "named", Title: "Named", Path: "Notes/Named.md", Type: "markdown"},
			}, 0),
			Steps: restSteps(),
		},

		// Unsaved markers: the dot, the dot to close swap, and an inactive
		// dirty tab revealed by hover.
		{
			Name: "dirty-active-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating,
			Tabs:  dirtyAt(activateAt(numberedTabs(3), 1), 1),
			Steps: restSteps(),
		},
		{
			Name: "dirty-active-hover-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: dirtyAt(activateAt(numberedTabs(3), 1), 1),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				hoverTab(1),
				checkpoint("hovered"),
			},
		},
		{
			Name: "dirty-inactive-hover-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: dirtyAt(activateAt(numberedTabs(3), 0), 1),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				hoverTab(1),
				checkpoint("hovered"),
			},
		},

		// Home, history, info/more.
		{
			Name: "home-shown-card-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, ShowHome: true,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "home-active-card-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, ShowHome: true, HomeActive: true,
			Tabs: numberedTabs(3), Steps: restSteps(),
		},
		{
			Name: "history-back-flat-light", Width: 900, Height: 72,
			Mode: ModeFlat, Style: StyleInline, ShowHistory: true, CanBack: true,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "history-forward-flat-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeFlat, Style: StyleInline, ShowHistory: true, CanForward: true,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "history-disabled-flat-light", Width: 900, Height: 72,
			Mode: ModeFlat, Style: StyleInline, ShowHistory: true,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "info-more-flat-light", Width: 900, Height: 72,
			Mode: ModeFlat, Style: StyleInline, ShowInfo: true, ShowMore: true,
			MoreItems: flatChrome, Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "more-menu-open-flat-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeFlat, Style: StyleInline, ShowInfo: true, ShowMore: true,
			MoreItems: flatChrome, Tabs: activateAt(numberedTabs(3), 1),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("closed"),
				{Kind: StepClickMore},
				{Kind: StepFrame},
				checkpoint("menu-open"),
			},
		},
		{
			Name: "inset-72-flat-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeFlat, Style: StyleInline, ShowHistory: true, CanBack: true,
			ShowInfo: true, ShowMore: true, MoreItems: flatChrome, RightInset: 72,
			Tabs: activateAt(numberedTabs(6), 3), Steps: restSteps(),
		},

		// Scrolling: fixed positions and the wheel over a narrow strip.
		{
			Name: "scroll-positions-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(12), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("start"),
				scrollRatio(0.5),
				{Kind: StepFrame},
				checkpoint("middle"),
				scrollRatio(1),
				{Kind: StepFrame},
				checkpoint("end"),
			},
		},
		{
			Name: "scroll-custom-surface-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Surface: SurfacePaper,
			Tabs: activateAt(numberedTabs(12), 5), Steps: restSteps(),
		},
		{
			Name: "scroll-wheel-narrow-dark", Width: 420, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(12), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("start"),
				wheelAt(210, 22, 0, 160),
				checkpoint("wheeled"),
				wheelAt(210, 22, 0, 400),
				checkpoint("end"),
			},
		},

		// Image tabs: a ready thumbnail and the media fallback glyph.
		{
			Name: "thumbnail-present-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: activateAt([]SceneTab{
				{ID: "photo", Title: "Sunset over the harbour", Path: "Media/sunset.png", Type: "media", Image: true, Thumbnail: ThumbnailChecker},
				{ID: "note", Title: "Trip notes", Path: "Notes/Trip.md", Type: "markdown"},
			}, 0),
			Steps: restSteps(),
		},
		{
			Name: "thumbnail-image-fallback-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating,
			Tabs: activateAt([]SceneTab{
				{ID: "photo", Title: "Harbour at dusk", Path: "Media/harbour.png", Type: "media", Image: true},
				{ID: "note", Title: "Trip notes", Path: "Notes/Trip.md", Type: "markdown"},
			}, 1),
			Steps: restSteps(),
		},

		// Host-computed press feedback.
		{
			Name: "press-active-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 1),
			Press: &PressSpec{Tab: 1, ScaleX: 0.97}, Steps: restSteps(),
		},
		{
			Name: "press-active-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 1),
			Press: &PressSpec{Tab: 1, ScaleX: 0.97}, Steps: restSteps(),
		},

		// Join state in both card and chrome treatments.
		{
			Name: "join-card-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Join: true,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},
		{
			Name: "join-chrome-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeStrip, Style: StyleChrome, Join: true,
			Tabs: activateAt(numberedTabs(3), 1), Steps: restSteps(),
		},

		// Reduced motion jumps at once. The ordinary spring tween is not
		// frozen (see reveal-restored-narrow-light); this scene keeps the
		// activation's observable endpoint.
		{
			Name: "reduced-motion-static-light", Width: 900, Height: 72, ReduceMotion: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(12), 5),
			Steps: restSteps(),
		},
		{
			Name: "reduced-motion-activate-dark", Width: 420, Height: 72, Dark: true, ReduceMotion: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(12), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				activateTab(9),
				checkpoint("activated"),
				{Kind: StepFrame},
				checkpoint("settled"),
			},
		},
		{
			// The reveal endpoint, frozen statically. The shipped renderer is
			// a retained view whose scroll tween only advances when the host
			// rebuilds it (Tester.Advance alone cannot re-enter the view), and
			// the legacy motion tests at HEAD fail for the same reason. This
			// scene freezes the restore-at-startup reveal at once; the
			// reduced-motion scene freezes the activation jump. Intermediate
			// tween frames are deliberately not claimed.
			Name: "reveal-restored-narrow-light", Width: 420, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(12), 9),
			Steps: restSteps(),
		},

		// Scripted pointer interactions: hover, hold, drag, release.
		{
			Name: "script-hover-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				hoverTab(1),
				checkpoint("hovered"),
				{Kind: StepHoverPoint, X: 880, Y: 60},
				checkpoint("hover-left"),
			},
		},
		{
			Name: "script-press-hold-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(3), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				pressTab(1),
				checkpoint("held"),
				{Kind: StepRelease},
				checkpoint("released"),
			},
		},
		{
			Name: "tooltip-hidden-hover-light", Width: 900, Height: 72,
			Mode: ModeCard, Style: StyleFloating, HideTooltip: true, Tabs: activateAt(numberedTabs(3), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				hoverTab(1),
				advance(600),
				checkpoint("hovered"),
			},
		},
		{
			Name: "script-drag-gaps-light", Width: 1200, Height: 72,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(5), 2),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				pressTab(2),
				moveToTab(2, EdgeCenter, 8, 0),
				dragToTab(2, EdgeCenter, 12, 0),
				advance(300),
				checkpoint("gap-own"),
				dragToTab(3, EdgeLeft, 8, 0),
				advance(300),
				checkpoint("gap-3"),
				dragToTab(4, EdgeRight, 40, 0),
				advance(300),
				checkpoint("gap-end"),
				dragToTab(0, EdgeLeft, 2, 0),
				advance(300),
				checkpoint("gap-0"),
				{Kind: StepRelease},
				{Kind: StepFrame},
				checkpoint("dropped"),
			},
		},
		{
			Name: "script-drag-lifted-dark", Width: 900, Height: 72, Dark: true,
			Mode: ModeCard, Style: StyleFloating, Tabs: activateAt(numberedTabs(4), 0),
			Steps: []SceneStep{
				{Kind: StepFrame},
				checkpoint("rest"),
				pressTab(1),
				{Kind: StepDragToPoint, X: 800, Y: 22},
				advance(300),
				checkpoint("lifted"),
				{Kind: StepRelease},
				{Kind: StepFrame},
				// The release is an animation: freeze its settled endpoint rather
				// than a mid-flight frame, which only the removed manual
				// integrator could match pixel for pixel.
				advance(400),
				checkpoint("released"),
			},
		},
	}
}

// TestSceneMatrix checks the declared matrix is coherent and broad enough to
// be the reference the rewrite is judged against.
func TestSceneMatrix(t *testing.T) {
	scenes := parityScenes()
	if len(scenes) < 40 {
		t.Fatalf("matrix has %d scenes, want at least 40", len(scenes))
	}
	names := map[string]bool{}
	combos := map[string]bool{}
	var (
		checkpoints int
		hasDark     bool
		hasLight    bool
		hasCard     bool
		hasFlat     bool
		hasStrip    bool
		hasInline   bool
		hasFloating bool
		hasChrome   bool
		tabCounts   = map[int]bool{}
		activeFirst bool
		activeLast  bool
		allInactive bool
		hasDirty    bool
		hasLong     bool
		hasCJK      bool
		hasEmpty    bool
		hasHome     bool
		hasHomeOn   bool
		hasBack     bool
		hasForward  bool
		hasNoNav    bool
		hasInfoMore bool
		hasInset    bool
		hasJoin     bool
		hasPress    bool
		hasThumb    bool
		hasFallback bool
		hasReduced  bool
		hasScale2   bool
		hasCustom   bool
	)
	stepKinds := map[StepKind]bool{}

	for _, scene := range scenes {
		if err := scene.Validate(); err != nil {
			t.Errorf("invalid scene: %v", err)
			continue
		}
		if names[scene.Name] {
			t.Errorf("duplicate scene name %q", scene.Name)
		}
		names[scene.Name] = true
		combos[string(scene.Mode)+"/"+string(scene.Style)] = true
		switch scene.Mode {
		case ModeCard:
			hasCard = true
		case ModeFlat:
			hasFlat = true
		case ModeStrip:
			hasStrip = true
		}
		switch scene.Style {
		case StyleInline:
			hasInline = true
		case StyleFloating:
			hasFloating = true
		case StyleChrome:
			hasChrome = true
		}
		if scene.Dark {
			hasDark = true
		} else {
			hasLight = true
		}
		checkpoints += len(scene.Checkpoints())
		tabCounts[len(scene.Tabs)] = true
		if scene.Scale == 2 {
			hasScale2 = true
		}
		if scene.Surface != SurfaceAuto {
			hasCustom = true
		}
		if scene.ShowHome {
			hasHome = true
			if scene.HomeActive {
				hasHomeOn = true
			}
		}
		if scene.ShowHistory {
			if scene.CanBack {
				hasBack = true
			}
			if scene.CanForward {
				hasForward = true
			}
			if !scene.CanBack && !scene.CanForward {
				hasNoNav = true
			}
		}
		if scene.ShowInfo && scene.ShowMore && len(scene.MoreItems) > 0 {
			hasInfoMore = true
		}
		if scene.RightInset > 0 {
			hasInset = true
		}
		if scene.Join {
			hasJoin = true
		}
		if scene.Press != nil {
			hasPress = true
		}
		if scene.ReduceMotion {
			hasReduced = true
		}
		active := -1
		for i, tab := range scene.Tabs {
			if tab.Active {
				active = i
			}
			if tab.Dirty {
				hasDirty = true
			}
			if tab.Thumbnail != ThumbnailNone {
				hasThumb = true
			}
			if tab.Image && tab.Thumbnail == ThumbnailNone {
				hasFallback = true
			}
			if len(tab.Title) > 40 {
				hasLong = true
			}
			if strings.IndexFunc(tab.Title, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
				hasCJK = true
			}
			if tab.Title == "" {
				hasEmpty = true
			}
		}
		if active == 0 {
			activeFirst = true
		}
		if active == len(scene.Tabs)-1 && active >= 0 {
			activeLast = true
		}
		if active == -1 {
			allInactive = true
		}
		for _, step := range scene.Steps {
			stepKinds[step.Kind] = true
		}
	}
	if checkpoints < 60 {
		t.Errorf("matrix declares %d checkpoints, want at least 60", checkpoints)
	}
	for _, combo := range []string{"card/floating", "card/inline", "flat/inline", "strip/chrome"} {
		if !combos[combo] {
			t.Errorf("matrix misses the shipped mode/style combination %s", combo)
		}
	}
	for _, n := range []int{0, 1, 3, 12, 40} {
		if !tabCounts[n] {
			t.Errorf("matrix has no scene with %d tabs", n)
		}
	}
	for name, ok := range map[string]bool{
		"light appearance": hasLight, "dark appearance": hasDark,
		"card mode": hasCard, "flat mode": hasFlat, "strip mode": hasStrip,
		"inline style": hasInline, "floating style": hasFloating, "chrome style": hasChrome,
		"active first": activeFirst, "active last": activeLast, "all inactive": allInactive,
		"dirty tab": hasDirty, "long title": hasLong, "CJK title": hasCJK, "empty title": hasEmpty,
		"home shown": hasHome, "home active": hasHomeOn,
		"back enabled": hasBack, "forward enabled": hasForward, "history disabled": hasNoNav,
		"info and more": hasInfoMore, "right inset": hasInset, "join": hasJoin,
		"press": hasPress, "thumbnail": hasThumb, "image fallback": hasFallback,
		"reduced motion": hasReduced, "2x scale": hasScale2, "custom surface": hasCustom,
	} {
		if !ok {
			t.Errorf("matrix lacks %s", name)
		}
	}
	for _, kind := range []StepKind{StepFrame, StepAdvance, StepHoverTab, StepPressTab,
		StepMoveToTab, StepDragToTab, StepRelease, StepWheelPoint, StepScrollRatio,
		StepActivateTab, StepClickMore} {
		if !stepKinds[kind] {
			t.Errorf("matrix has no scripted step of kind %q", kind)
		}
	}
}

// TestGoldenInventory proves the file set and the declaration are the same
// set: no orphan PNG, no missing checkpoint, no duplicate declaration.
func TestGoldenInventory(t *testing.T) {
	scenes := parityScenes()
	declared := map[string]bool{}
	duplicateScene := map[string]bool{}
	for _, scene := range scenes {
		if duplicateScene[scene.Name] {
			t.Errorf("scene %q is declared twice", scene.Name)
		}
		duplicateScene[scene.Name] = true
		for _, cp := range scene.Checkpoints() {
			key := scene.Name + "--" + cp
			if declared[key] {
				t.Errorf("golden %q is declared twice", key)
			}
			declared[key] = true
		}
	}

	entries, err := os.ReadDir(parityGoldenDir)
	if err != nil {
		t.Fatalf("read golden directory %s: %v (run with -tags=tabstrip_parity_ref -update to create the goldens)", parityGoldenDir, err)
	}
	found := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".png") {
			continue
		}
		base := strings.TrimSuffix(entry.Name(), ".png")
		if !declared[base] {
			t.Errorf("orphan golden %q: no declared scene/checkpoint", entry.Name())
			continue
		}
		found[base] = true
	}
	for key := range declared {
		if !found[key] {
			t.Errorf("missing golden %q.png: declared but not on disk", key)
		}
	}

	// Stable order for the log, so a failure report reads the same each run.
	keys := make([]string, 0, len(declared))
	for key := range declared {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	t.Logf("%d scenes, %d declared goldens", len(scenes), len(keys))
}

// TestGoldenImagesAreSubstantial decodes every golden, checks its size, and
// rejects empty or single-colour frames. The reference rig's negative control
// adds the other half: a mutated render must differ by a meaningful count.
func TestGoldenImagesAreSubstantial(t *testing.T) {
	for _, scene := range parityScenes() {
		scene := scene
		for _, cp := range scene.Checkpoints() {
			cp := cp
			t.Run(scene.Name+"/"+cp, func(t *testing.T) {
				img, err := loadGolden(scene.Name, cp)
				if err != nil {
					t.Fatal(err)
				}
				assertSubstantial(t, scene, cp, img)
			})
		}
	}
}

// TestComparatorSeesExactDifferences pins the comparator's semantics: one
// changed pixel is a failure, alpha counts, and the report names the first
// differing pixel. There is no tolerance.
func TestComparatorSeesExactDifferences(t *testing.T) {
	fill := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 4, 3))
		for y := 0; y < 3; y++ {
			for x := 0; x < 4; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}
	base := fill(color.RGBA{R: 10, G: 20, B: 30, A: 255})
	same := fill(color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if err := compareGolden("scene", "checkpoint", base, same); err != nil {
		t.Fatalf("identical frames compared unequal: %v", err)
	}
	changed := fill(color.RGBA{R: 10, G: 20, B: 30, A: 255})
	changed.SetRGBA(2, 1, color.RGBA{R: 10, G: 20, B: 32, A: 255})
	diff := DiffImages(base, changed, "scene", "checkpoint")
	if diff.Different != 1 || diff.FirstX != 2 || diff.FirstY != 1 || diff.Total != 12 {
		t.Fatalf("diff = %+v, want one pixel at (2,1) of 12", diff)
	}
	if err := compareGolden("scene", "checkpoint", base, changed); err == nil {
		t.Fatal("a one-level change passed the exact comparator")
	} else if msg := err.Error(); !strings.Contains(msg, "1 of 12") || !strings.Contains(msg, "(2,1)") {
		t.Fatalf("diff report %q does not name the pixel and count", msg)
	}
	alphaOnly := fill(color.RGBA{R: 10, G: 20, B: 30, A: 254})
	if diff := DiffImages(base, alphaOnly, "scene", "checkpoint"); diff.Different != 12 {
		t.Fatalf("alpha-only change diff = %+v, want all 12 pixels", diff)
	}
	small := image.NewRGBA(image.Rect(0, 0, 3, 3))
	if err := compareGolden("scene", "checkpoint", base, small); err == nil {
		t.Fatal("a size mismatch passed the comparator")
	} else if !strings.Contains(err.Error(), "size 3x3, want 4x3") {
		t.Fatalf("size mismatch report %q", err)
	}
}

// tsParityNow is this driver's fixed clock. It must equal the reference
// driver's parityNow (2026-01-01T09:00Z), or time-reading drawing would differ
// from the frozen frames.
var tsParityNow = time.Date(2026, time.January, 1, 9, 0, 0, 0, time.UTC)

// tsParityRun is one fresh Tester's view of a scene plus the strip it drives.
type tsParityRun struct {
	scene  Scene
	strip  *tabsui.Strip
	scroll *ui.ScrollState
	tabs   []tabsui.StripTab
	bg     s.Color
	dark   bool

	actions   []tabsui.StripAction
	point     ui.Point
	havePoint bool
	// rects are the tabs' places before a drag takes one out of the flow. A
	// held pill's title is clipped to its source at the strip's start, so the
	// script must steer by the place the hand picked it up from.
	rects map[string]ui.Rect
}

func tsParityMode(mode SceneMode) tabsui.Mode {
	switch mode {
	case ModeFlat:
		return tabsui.ModeFlat
	case ModeStrip:
		return tabsui.ModeStrip
	default:
		return tabsui.ModeCard
	}
}

func tsParityStyle(style SceneStyle) tabsui.Style {
	switch style {
	case StyleInline:
		return tabsui.StyleInline
	case StyleChrome:
		return tabsui.StyleChrome
	default:
		return tabsui.StyleFloating
	}
}

func tsParitySurface(scene Scene) s.Color {
	if scene.Surface != "" && scene.Surface != SurfaceAuto {
		switch scene.Surface {
		case SurfaceCanvas:
			return theme.Canvas(scene.Dark)
		case SurfacePaper:
			return theme.Paper(scene.Dark)
		case SurfaceChrome:
			return theme.Chrome(scene.Dark)
		}
	}
	return tsParityAutoSurface(scene)
}

func tsParityAutoSurface(scene Scene) s.Color {
	switch scene.Style {
	case StyleInline:
		return theme.Paper(scene.Dark)
	case StyleChrome:
		return theme.Chrome(scene.Dark)
	default:
		return theme.Canvas(scene.Dark)
	}
}

// tsParityCheckerBitmap is the spec's named deterministic thumbnail.
func tsParityCheckerBitmap() *ui.Bitmap {
	const size = 48
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := color.RGBA{R: 232, G: 48, B: 32, A: 255}
			if (x/8+y/8)%2 == 0 {
				c = color.RGBA{R: 32, G: 96, B: 232, A: 255}
			}
			if x+y >= size-4 && x+y <= size+4 {
				c = color.RGBA{R: 248, G: 216, B: 64, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(img)
}

func tsParityTabs(scene Scene) []tabsui.StripTab {
	tabs := make([]tabsui.StripTab, len(scene.Tabs))
	for i, tab := range scene.Tabs {
		var thumbnail *ui.Bitmap
		if tab.Thumbnail == ThumbnailChecker {
			thumbnail = tsParityCheckerBitmap()
		}
		tabs[i] = tabsui.StripTab{
			ID:        tab.ID,
			Title:     tab.Title,
			Active:    tab.Active,
			Dirty:     tab.Dirty,
			Path:      tab.Path,
			Type:      tab.Type,
			Image:     tab.Image,
			Thumbnail: thumbnail,
		}
	}
	return tabs
}

func tsParityMenu(items []SceneMenuItem) []tabsui.MenuItem {
	out := make([]tabsui.MenuItem, len(items))
	for i, item := range items {
		out[i] = tabsui.MenuItem{ID: item.ID, Label: item.Label, Enabled: item.Enabled}
	}
	return out
}

func tsParityNewRun(scene Scene) *tsParityRun {
	return &tsParityRun{
		scene:  scene,
		scroll: ui.NewScrollState(),
		bg:     tsParitySurface(scene),
		dark:   scene.Dark,
		tabs:   tsParityTabs(scene),
	}
}

// ensure makes the strip on the first view that runs, while the window is
// current, and pushes the scene's data into it.
func (r *tsParityRun) ensure() {
	if r.strip != nil {
		return
	}
	r.strip = tabsui.NewStrip(tabsui.StripOptions{
		Mode:     tsParityMode(r.scene.Mode),
		Style:    tsParityStyle(r.scene.Style),
		Scroll:   r.scroll,
		Dispatch: func(action tabsui.StripAction) { r.actions = append(r.actions, action) },
	})
	r.push()
}

func (r *tsParityRun) push() {
	r.strip.SetChrome(tabsui.Chrome{
		HomeActive:  r.scene.HomeActive,
		ShowHome:    r.scene.ShowHome,
		ShowHistory: r.scene.ShowHistory,
		CanBack:     r.scene.CanBack,
		CanForward:  r.scene.CanForward,
		ShowInfo:    r.scene.ShowInfo,
		ShowMore:    r.scene.ShowMore,
	})
	r.strip.SetMenu(tsParityMenu(r.scene.MoreItems))
	r.strip.SetSurface(r.bg)
	r.strip.SetRightInset(r.scene.RightInset)
	r.strip.SetHideTooltip(r.scene.HideTooltip)
	r.strip.SetTabs(r.tabs)
}

// tsParityRenderScene builds a fresh Tester, runs the scene's script, and
// returns every checkpoint's image.
func tsParityRenderScene(t *testing.T, scene Scene) (map[string]*image.RGBA, []tabsui.StripAction) {
	t.Helper()
	if err := scene.Validate(); err != nil {
		t.Fatalf("invalid scene: %v", err)
	}
	run := tsParityNewRun(scene)
	view := func() {
		ui.Column().
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(run.bg)).
			Children(func() {
				run.ensure()
				run.strip.View()
			})
	}
	tester := ui.NewTesterWith(view, float32(scene.Width), float32(scene.Height), ui.TesterOptions{
		Dark:         scene.Dark,
		ReduceMotion: scene.ReduceMotion,
		Now:          tsParityNow,
	})
	if scene.scale() > 1 {
		tester.SetScale(float32(scene.scale()))
	}
	// Settle: the first frame draws, the next measures the scroll viewport and
	// puts a restored active tab in view, and the rest let any entrance land.
	tester.Frame()
	tester.Advance(400 * time.Millisecond)

	// A scene that freezes a held pill drives the real press and lets the
	// squeeze settle at the shared press depth.
	if scene.Press != nil {
		point := tsParityTabPoint(t, tester, scene, scene.Press.Tab, EdgeCenter, 0, 0)
		run.setPoint(point)
		tester.Press(point, 0)
		tester.Advance(200 * time.Millisecond)
	}

	// Remember where each tab stood before any drag, for the pointer targets a
	// script asks for while holding one.
	run.rects = map[string]ui.Rect{}
	for _, tab := range scene.Tabs {
		if tab.Title == "" {
			continue
		}
		if rect, ok := tester.Find(tab.Title); ok {
			run.rects[tab.Title] = rect
		}
	}

	images := map[string]*image.RGBA{}
	for _, step := range scene.Steps {
		switch step.Kind {
		case StepFrame:
			tester.Frame()
		case StepAdvance:
			tester.Advance(time.Duration(step.DurationMS) * time.Millisecond)
		case StepCheckpoint:
			images[step.Checkpoint] = tsParityCopyRGBA(tester.Image())
		case StepHoverTab:
			run.setPoint(tsParityTabPoint(t, tester, scene, step.Tab, step.Edge, step.DX, step.DY))
			tester.MoveTo(run.point)
		case StepHoverPoint:
			run.setPoint(ui.Point{X: step.X, Y: step.Y})
			tester.MoveTo(run.point)
		case StepPressTab:
			run.setPoint(tsParityTabPoint(t, tester, scene, step.Tab, step.Edge, step.DX, step.DY))
			tester.Press(run.point, 0)
		case StepPressPoint:
			run.setPoint(ui.Point{X: step.X, Y: step.Y})
			tester.Press(run.point, 0)
		case StepMoveToTab:
			run.setPoint(tsParityTabPoint(t, tester, scene, step.Tab, step.Edge, step.DX, step.DY))
			tester.MoveTo(run.point)
		case StepMoveToPoint:
			run.setPoint(ui.Point{X: step.X, Y: step.Y})
			tester.MoveTo(run.point)
		case StepDragToTab:
			target := run.tabPoint(t, tester, scene, step.Tab, step.Edge, step.DX, step.DY)
			run.dragTo(tester, target)
		case StepDragToPoint:
			run.dragTo(tester, ui.Point{X: step.X, Y: step.Y})
		case StepRelease:
			if !run.havePoint {
				t.Fatalf("scene %q releases without a pointer position", scene.Name)
			}
			tester.Release(run.point)
		case StepReleaseAtTab:
			run.setPoint(tsParityTabPoint(t, tester, scene, step.Tab, step.Edge, step.DX, step.DY))
			tester.Release(run.point)
		case StepWheelTab:
			run.setPoint(tsParityTabPoint(t, tester, scene, step.Tab, step.Edge, step.DX, step.DY))
			tester.MoveTo(run.point)
			tester.Wheel(run.point, step.DX, step.DY, step.Precise, 0)
		case StepWheelPoint:
			run.setPoint(ui.Point{X: step.X, Y: step.Y})
			tester.MoveTo(run.point)
			tester.Wheel(run.point, step.DX, step.DY, step.Precise, 0)
		case StepScrollRatio:
			run.scrollToRatio(tester, step.Ratio)
		case StepActivateTab:
			for i := range run.tabs {
				run.tabs[i].Active = i == step.Tab
			}
			run.strip.SetTabs(run.tabs)
			tester.Frame()
			tester.Advance(250 * time.Millisecond)
		case StepClickMore:
			if err := tester.Click(i18n.DocumentMore()); err != nil {
				t.Fatalf("scene %q: click the more button: %v", scene.Name, err)
			}
		default:
			t.Fatalf("scene %q: unknown step %q", scene.Name, step.Kind)
		}
	}
	tester.Close()

	for _, cp := range scene.Checkpoints() {
		if _, ok := images[cp]; !ok {
			t.Fatalf("scene %q: checkpoint %q was declared but never captured", scene.Name, cp)
		}
	}
	return images, run.actions
}

func (r *tsParityRun) setPoint(p ui.Point) {
	r.point = p
	r.havePoint = true
}

func (r *tsParityRun) dragTo(tester *ui.Tester, target ui.Point) {
	from := r.point
	if !r.havePoint {
		from = ui.Point{X: target.X - 8, Y: target.Y}
	}
	dx, dy := target.X-from.X, target.Y-from.Y
	distance := math.Hypot(float64(dx), float64(dy))
	steps := int(distance/40) + 1
	if steps < 4 {
		steps = 4
	}
	if steps > 16 {
		steps = 16
	}
	for i := 1; i <= steps; i++ {
		f := float32(i) / float32(steps)
		tester.MoveTo(ui.Point{X: from.X + dx*f, Y: from.Y + dy*f})
	}
	r.setPoint(target)
}

func (r *tsParityRun) scrollToRatio(tester *ui.Tester, ratio float32) {
	target := r.scroll.MaxX() * ratio
	if ratio >= 1 {
		target = math.MaxFloat32
	}
	r.scroll.ScrollTo(target, r.scroll.Y())
	tester.Frame()
	tester.Frame()
}

// tabPoint is tsParityTabPoint, steering by where a held tab was picked up:
// its source is out of flow and clipped, so a live lookup would find the
// strip's start rather than the hand's place.
func (r *tsParityRun) tabPoint(t *testing.T, tester *ui.Tester, scene Scene, index int, edge TabEdge, dx, dy float32) ui.Point {
	t.Helper()
	if r.strip != nil && r.strip.Dragging() && index >= 0 && index < len(scene.Tabs) {
		if rect, ok := r.rects[scene.Tabs[index].Title]; ok {
			x := rect.X + rect.W/2
			switch edge {
			case EdgeLeft:
				x = rect.X
			case EdgeRight:
				x = rect.X + rect.W
			}
			return ui.Point{X: x + dx, Y: rect.Y + rect.H/2 + dy}
		}
	}
	return tsParityTabPoint(t, tester, scene, index, edge, dx, dy)
}

func tsParityTabPoint(t *testing.T, tester *ui.Tester, scene Scene, index int, edge TabEdge, dx, dy float32) ui.Point {
	t.Helper()
	if index < 0 || index >= len(scene.Tabs) {
		t.Fatalf("scene %q: tab %d is out of range", scene.Name, index)
	}
	title := scene.Tabs[index].Title
	if title == "" {
		t.Fatalf("scene %q: tab %d has no title to locate", scene.Name, index)
	}
	rect, ok := tester.Find(title)
	if !ok {
		t.Fatalf("scene %q: tab %q is not on screen; texts=%q", scene.Name, title, tester.Texts())
	}
	x := rect.X + rect.W/2
	switch edge {
	case EdgeLeft:
		x = rect.X
	case EdgeRight:
		x = rect.X + rect.W
	}
	return ui.Point{X: x + dx, Y: rect.Y + rect.H/2 + dy}
}

func tsParityCopyRGBA(img *image.RGBA) *image.RGBA {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+4*b.Dx()], img.Pix[(b.Min.Y+y)*img.Stride+b.Min.X*4:(b.Min.Y+y)*img.Stride+b.Min.X*4+4*b.Dx()])
	}
	return out
}

// TestTabstripPixelParity is the permanent new-side gate. For every frozen
// scene it renders the retained package twice from fresh state, requires the
// two runs to be byte-identical, then requires every checkpoint to match its
// golden exactly.
func TestTabstripPixelParity(t *testing.T) {
	scenes := parityScenes()
	var checkpoints, compared int
	for _, scene := range scenes {
		scene := scene
		t.Run(scene.Name, func(t *testing.T) {
			checkpoints += len(scene.Checkpoints())
			compared += len(scene.Checkpoints())
			first, _ := tsParityRenderScene(t, scene)
			second, _ := tsParityRenderScene(t, scene)
			for _, cp := range scene.Checkpoints() {
				firstImg, secondImg := first[cp], second[cp]
				if firstImg == nil || secondImg == nil {
					t.Fatalf("%s: checkpoint was not captured", cp)
				}
				if diff := DiffImages(firstImg, secondImg, scene.Name, cp); diff.Different > 0 ||
					diff.WantW != diff.GotW || diff.WantH != diff.GotH {
					t.Fatalf("determinism: two fresh testers disagree: %v", diff)
				}
				assertSubstantial(t, scene, cp, firstImg)
				want, err := loadGolden(scene.Name, cp)
				if err != nil {
					t.Fatalf("golden missing: %v", err)
				}
				if err := compareGolden(scene.Name, cp, want, firstImg); err != nil {
					t.Fatalf("golden mismatch: %v", err)
				}
			}
		})
	}
	if compared != checkpoints || compared == 0 {
		t.Fatalf("compared %d of %d checkpoints", compared, checkpoints)
	}
	t.Logf("tabstrip pixel parity: %d checkpoints across %d scenes, 0 differing pixels", compared, len(scenes))
}

// tsParityMutation is one deliberately wrong scene the negative control
// renders.
type tsParityMutation struct {
	name  string
	apply func(*Scene)
}

func tsParityToggleActive(s *Scene) {
	if len(s.Tabs) == 0 {
		return
	}
	for i := range s.Tabs {
		if s.Tabs[i].Active {
			s.Tabs[i].Active = false
			return
		}
	}
	s.Tabs[0].Active = true
}

func tsParityMutations(scene Scene) []tsParityMutation {
	return []tsParityMutation{
		{"active-tab", tsParityToggleActive},
		{"appearance", func(s *Scene) { s.Dark = !s.Dark }},
		{"dirty", func(s *Scene) {
			if len(s.Tabs) > 0 {
				s.Tabs[0].Dirty = !s.Tabs[0].Dirty
			}
		}},
		{"right-inset", func(s *Scene) { s.RightInset += 24 }},
		{"surface", func(s *Scene) {
			if s.Surface == SurfaceAuto || s.Surface == "" {
				s.Surface = SurfacePaper
			} else {
				s.Surface = SurfaceAuto
			}
		}},
	}
}

func tsParityMinMeaningfulDiff(scene Scene) int {
	total := scene.PixelWidth() * scene.PixelHeight()
	return max(64, total/2000)
}

// TestTabstripParityNegativeControl proves the comparison cannot pass
// vacuously: a deliberately mutated model must move at least a meaningful
// number of pixels away from the frozen frame.
func TestTabstripParityNegativeControl(t *testing.T) {
	for _, scene := range parityScenes() {
		scene := scene
		t.Run(scene.Name, func(t *testing.T) {
			base, _ := tsParityRenderScene(t, scene)
			firstCP := scene.Checkpoints()[0]
			baseImg := base[firstCP]
			assertSubstantial(t, scene, firstCP, baseImg)
			golden, err := loadGolden(scene.Name, firstCP)
			if err != nil {
				t.Fatalf("load golden: %v", err)
			}
			if err := compareGolden(scene.Name, firstCP, golden, baseImg); err != nil {
				t.Fatalf("in-memory frame differs from the golden: %v", err)
			}

			threshold := tsParityMinMeaningfulDiff(scene)
			var tried []string
			for _, m := range tsParityMutations(scene) {
				mutated := scene.Clone()
				m.apply(&mutated)
				if err := mutated.Validate(); err != nil {
					tried = append(tried, m.name+": invalid")
					continue
				}
				result, _ := tsParityRenderScene(t, mutated)
				diff := DiffImages(golden, result[firstCP], scene.Name, firstCP)
				tried = append(tried, m.name+": "+diff.Error())
				if diff.Different >= threshold {
					t.Logf("negative control: %-13s differs by %d pixels (threshold %d)",
						m.name, diff.Different, threshold)
					return
				}
			}
			t.Fatalf("every deliberate mutation stayed within the %d-pixel threshold; the comparator or scene is vacuous: %v",
				threshold, tried)
		})
	}
}
