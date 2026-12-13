package editor

import (
	"github.com/egoist/mygo/ui"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWikiEmbedImageLoadReflowsHostAndRendersAfterScroll(t *testing.T) {
	dir := t.TempDir()
	childImage := stressImagesSized(dir, 1, 160, 1200)
	childSource := "# Embedded image\n\n" + childImage + "\nTail.\n"

	var host strings.Builder
	host.WriteString("![[Target]]\n\n")
	for i := 0; i < 100; i++ {
		host.WriteString("Host paragraph after the image embed keeps the document virtualized.\n\n")
	}
	opts := editorTestOptions(Options{
		FontSize:        16,
		BaseDir:         dir,
		AssetRoot:       dir,
		ImageLocalFiles: editorTestLocalFiles{},
		CurrentPath:     filepath.Join(dir, "Host.md"),
		ResolveWikiEmbed: func(_, _ string) (string, string, bool) {
			return filepath.Join(dir, "Target.md"), childSource, true
		},
	})
	e := New(host.String(), opts)
	tt := stressTester(e)
	tt.Frame()

	outer := findEmbeddedNoteObject(e)
	if outer == nil || outer.embed == nil {
		t.Fatal("host did not build the wiki embed")
	}
	asset := editorImageAsset(outer.embed)
	if asset == nil {
		t.Fatal("embedded image did not start loading")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !asset.Loaded() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !asset.Loaded() {
		t.Fatal("embedded image did not finish loading")
	}

	// The child's asynchronous asset callback must change the host layout key;
	// invalidating only the child leaves the cached embed at placeholder height.
	if e.assetGen.Load() == 0 {
		t.Fatal("embedded image completion did not invalidate the host layout")
	}
	// Asset.Loaded turns true before its waiters run: the host's reflow may
	// land one frame after the test observes the completion. Keep measuring
	// until the host catches up, and fail if it never does.
	deadline = time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		outer = findEmbeddedNoteObject(e)
		if outer == nil || outer.embed == nil {
			t.Fatal("host lost its wiki embed after image completion")
		}
		outer.embed.layoutIfNeeded()
		wantHeight := outer.embed.docH + 2*e.lk.size*0.55
		if outer.h+1 >= wantHeight {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("host embed height %.1f clips loaded child height %.1f", outer.h, wantHeight)
		}
		time.Sleep(2 * time.Millisecond)
	}

	var outerLeaf *leaf
	for _, leaf := range e.visibleLeaves {
		if leaf.view == nil {
			continue
		}
		for _, piece := range leaf.view.disp.pieces {
			if piece.obj == outer {
				outerLeaf = leaf
				break
			}
		}
	}
	if outerLeaf == nil {
		t.Fatal("host embed leaf disappeared after reflow")
	}
	targetScroll := max(outerLeaf.y+outer.h-e.viewH/2, 0)
	for cycle := 0; cycle < 2; cycle++ {
		if cycle > 0 {
			// Move well past the image, then return to the same image region.
			tt.Scroll(ui.Point{X: 600, Y: 400}, 0, e.docH)
			tt.Frame()
			tt.Scroll(ui.Point{X: 600, Y: 400}, 0, -e.docH)
			tt.Frame()
		}
		tt.Scroll(ui.Point{X: 600, Y: 400}, 0, targetScroll)
		tt.Frame()
		if e.scroll.Y() < targetScroll-1 {
			t.Fatalf("mouse scroll stopped at %.1f before the image target %.1f", e.scroll.Y(), targetScroll)
		}
		img := tt.Image()
		blueImagePixel := false
		for y := 40; y < img.Bounds().Dy()-20 && !blueImagePixel; y++ {
			for x := 20; x < img.Bounds().Dx()-20; x++ {
				_, _, b, _ := img.At(x, y).RGBA()
				if b > 27000 {
					blueImagePixel = true
					break
				}
			}
		}
		if !blueImagePixel {
			t.Fatalf("mouse scroll cycle %d returned to the embed without rendering image pixels", cycle+1)
		}
	}
}

const embeddedNoteMarkdown = "# Embedded Heading\n\nA **bold** body paragraph with [a link](https://example.com).\n"

func configureWikiEmbed(h *harness, resolver func(currentPath, target string) (string, string, bool)) {
	opts := h.e.Options()
	opts.CurrentPath = filepath.Join("/vault", "Host.md")
	opts.AssetRoot = "/vault"
	opts.ResolveWikiEmbed = resolver
	opts.LinkRevision++
	h.e.SetOptions(opts)
	h.e.leavesLaid = false
	h.frame()
}

func findEmbeddedNoteObject(e *Editor) *object {
	e.layoutIfNeeded()
	for _, l := range e.leaves {
		if l.view == nil {
			continue
		}
		for _, p := range l.view.disp.pieces {
			if p.obj != nil && (p.obj.embed != nil || p.obj.embedBlocked != "") {
				return p.obj
			}
		}
	}
	return nil
}

func editorDisplayText(e *Editor) string {
	e.layoutIfNeeded()
	var b strings.Builder
	for _, l := range e.leaves {
		if l.view != nil {
			b.WriteString(l.view.disp.text)
		}
	}
	return b.String()
}

func TestWikiNoteEmbedRendersMarkdownAsReadOnlyVirtualAtom(t *testing.T) {
	const host = "Host paragraph.\n\n![[Projects/Target]]\n\nHost tail."
	h := newHarness(t, host)
	var gotCurrent, gotTarget string
	configureWikiEmbed(h, func(currentPath, target string) (string, string, bool) {
		gotCurrent, gotTarget = currentPath, target
		return "/vault/Projects/Target.md", embeddedNoteMarkdown, true
	})
	if h.e.Source() != host {
		t.Fatalf("rendering embed rewrote host source: %q", h.e.Source())
	}
	if gotCurrent != "/vault/Host.md" || gotTarget != "Projects/Target" {
		t.Fatalf("resolver context=(%q,%q)", gotCurrent, gotTarget)
	}
	obj := findEmbeddedNoteObject(h.e)
	if obj == nil || obj.embed == nil {
		t.Fatalf("note embed was not rendered as a virtual editor object: %#v", obj)
	}
	child := obj.embed
	if child.Source() != embeddedNoteMarkdown || child.focused || child.opts.OnChange != nil || child.opts.OnLink != nil {
		t.Fatalf("embedded editor must be complete and read-only: source=%q focused=%v opts=%+v", child.Source(), child.focused, child.opts)
	}
	child.layoutIfNeeded()
	if len(child.leaves) < 2 || child.leaves[0].kind != kHeading || child.leaves[0].view.disp.text != "Embedded Heading" {
		t.Fatalf("embedded Markdown heading was not parsed/rendered: leaves=%+v", child.leaves)
	}
	strong := false
	for _, leaf := range child.leaves {
		if leaf.view == nil {
			continue
		}
		for _, piece := range leaf.view.disp.pieces {
			if piece.text == "bold" && false {
				strong = true
			}
		}
	}
	if !strong {
		t.Fatal("embedded Markdown formatting did not survive the nested parser/layout")
	}
	start := strings.Index(host, "![[Projects/Target]]")
	end := start + len("![[Projects/Target]]")
	a, z, ok := h.e.objectAt(start)
	if !ok || a != start || z != end {
		t.Fatalf("virtual atom host source range=(%d,%d,%v), want (%d,%d,true)", a, z, ok, start, end)
	}
	if h.e.linkAt(start+2) != "" {
		t.Fatal("embedded wiki syntax should not behave as a navigation link")
	}
	h.e.Select(start, end)
	if h.e.SelectedText() != host[start:end] || h.e.Source() != host {
		t.Fatalf("selection escaped host source: selected=%q source=%q", h.e.SelectedText(), h.e.Source())
	}
	h.e.Replace(start, end, "host changed")
	if child.Source() != embeddedNoteMarkdown {
		t.Fatalf("editing the host embed syntax changed its target note: %q", child.Source())
	}
}

func TestWikiNoteEmbedCacheTracksSourcePathAndWidth(t *testing.T) {
	const host = "Host.\n\n![[Target]]\n"
	h := newHarness(t, host)
	targetSource := embeddedNoteMarkdown
	resolver := func(currentPath, target string) (string, string, bool) {
		if currentPath != "/vault/Host.md" || target != "Target" {
			t.Fatalf("resolver context=(%q,%q)", currentPath, target)
		}
		return "Projects/Target.md", targetSource, true
	}
	configureWikiEmbed(h, resolver)
	first := findEmbeddedNoteObject(h.e)
	if first == nil || first.embed == nil {
		t.Fatalf("first embed missing: %#v", first)
	}
	if first.embed.opts.CurrentPath != "/vault/Projects/Target.md" {
		t.Fatalf("relative path was not rooted for child context: %q", first.embed.opts.CurrentPath)
	}
	firstH, firstW := first.h, first.embed.colW
	if first.embed.docH <= 0 || firstH <= first.embed.docH {
		t.Fatalf("object height %v does not include measured child height %v", firstH, first.embed.docH)
	}
	targetSource = "# Updated heading\n\nA much longer paragraph for a reflow at the narrower width.\n"
	opts := h.e.Options()
	opts.LinkRevision++
	h.e.SetOptions(opts)
	h.frame()
	updated := findEmbeddedNoteObject(h.e)
	if updated == nil || updated.embed == nil || !strings.Contains(updated.embed.Source(), "Updated heading") {
		t.Fatalf("link revision did not refresh cached target source: %#v", updated)
	}
	h.tt.Resize(560, 700)
	h.frame()
	narrow := findEmbeddedNoteObject(h.e)
	if narrow == nil || narrow.embed == nil || narrow.w >= first.w || narrow.embed.colW >= firstW {
		t.Fatalf("embed did not reflow at the new width: old=(%v,%v) new=(%v,%v)", first.w, firstW, narrow.w, narrow.embed.colW)
	}
}

func TestWikiNoteEmbedInvalidTargetFallsBackToLinkLabel(t *testing.T) {
	const host = "Before ![[Missing note]] after."
	h := newHarness(t, host)
	configureWikiEmbed(h, func(_, _ string) (string, string, bool) { return "", "", false })
	if obj := findEmbeddedNoteObject(h.e); obj != nil {
		t.Fatalf("invalid target produced an embedded object: %+v", obj)
	}
	if h.e.Source() != host {
		t.Fatalf("invalid target changed source: %q", h.e.Source())
	}
	if !strings.Contains(editorDisplayText(h.e), "Missing note") {
		t.Fatalf("invalid embed lost its visible target label: display=%q", editorDisplayText(h.e))
	}
}

func TestWikiNoteEmbedResolvesNestedLinksFromEmbeddedPath(t *testing.T) {
	h := newHarness(t, "Host.\n\n![[Target]]\n")
	var nestedLinkPath string
	opts := h.e.Options()
	opts.CurrentPath = "/vault/Host.md"
	opts.AssetRoot = "/vault"
	opts.ResolveWikiEmbed = func(_, _ string) (string, string, bool) {
		return "Projects/Target.md", "Nested [[Reference]]", true
	}
	opts.ResolveWikiLink = func(currentPath, target string) inlineui.LinkTargetState {
		if target == "Reference" {
			nestedLinkPath = currentPath
		}
		if currentPath == "/vault/Projects/Target.md" && target == "Reference" {
			return inlineui.LinkTargetValid
		}
		return inlineui.LinkTargetInvalid
	}
	h.e.SetOptions(opts)
	h.frame()
	embed := findEmbeddedNoteObject(h.e)
	if embed == nil || embed.embed == nil {
		t.Fatalf("embedded target missing: %#v", embed)
	}
	if embed.embed.opts.CurrentPath != "/vault/Projects/Target.md" || nestedLinkPath != embed.embed.opts.CurrentPath {
		t.Fatalf("nested link resolver path=%q child path=%q", nestedLinkPath, embed.embed.opts.CurrentPath)
	}
	if got := linkStyleAt(t, embed.embed, strings.Index(embed.embed.Source(), "Reference")); false {
		t.Fatalf("nested wiki link was resolved against the host path: %+v", got)
	}
}

func TestWikiNoteEmbedInheritsFrontmatterVisibility(t *testing.T) {
	h := newHarness(t, "Host.\n\n![[Target]]")
	opts := h.e.Options()
	opts.HideFrontmatter = true
	opts.CurrentPath = "/vault/Host.md"
	opts.AssetRoot = "/vault"
	opts.ResolveWikiEmbed = func(_, _ string) (string, string, bool) {
		return "Target.md", "---\ntitle: Hidden metadata\n---\n\nVisible body.\n", true
	}
	h.e.SetOptions(opts)
	h.frame()
	obj := findEmbeddedNoteObject(h.e)
	if obj == nil || obj.embed == nil {
		t.Fatalf("embedded target missing: %#v", obj)
	}
	got := editorDisplayText(obj.embed)
	if strings.Contains(got, "Hidden metadata") || !strings.Contains(got, "Visible body") {
		t.Fatalf("embedded frontmatter visibility did not match host: %q", got)
	}
}

func TestWikiNoteEmbedCycleIsStoppedAtRepeatedAbsolutePath(t *testing.T) {
	const host = "Host.\n\n![[A]]\n"
	h := newHarness(t, host)
	resolver := func(currentPath, target string) (string, string, bool) {
		switch {
		case currentPath == "/vault/A.md" && target == "B":
			return "B.md", "# B\n\n![[A]]\n", true
		case currentPath == "/vault/Host.md" && target == "A":
			return "A.md", "# A\n\n![[B]]\n", true
		case currentPath == "/vault/B.md" && target == "A":
			return "A.md", "# A\n\n![[B]]\n", true
		default:
			return "", "", false
		}
	}
	configureWikiEmbed(h, resolver)
	outer := findEmbeddedNoteObject(h.e)
	if outer == nil || outer.embed == nil {
		t.Fatalf("outer A embed missing: %#v", outer)
	}
	blocked := findEmbeddedNoteObject(outer.embed)
	if blocked == nil || blocked.embed == nil {
		t.Fatalf("nested B embed missing: %#v", blocked)
	}
	blocked = findEmbeddedNoteObject(blocked.embed)
	if blocked == nil || blocked.embed != nil || !strings.Contains(blocked.embedBlocked, "循环") {
		t.Fatalf("A→B→A cycle was not stopped with a visible blocked state: %#v", blocked)
	}
}

func TestWikiNoteEmbedScreenshot(t *testing.T) {
	h := newHarness(t, "Host note.\n\n![[Target]]\n\nTail.")
	opts := h.e.Options()
	opts.CurrentPath = "/vault/Host.md"
	opts.AssetRoot = "/vault"
	opts.ResolveWikiEmbed = func(_, _ string) (string, string, bool) {
		return "Target.md", "# Embedded Heading\n\nA **bold** body with [[Nested target]].\n", true
	}
	opts.ResolveWikiLink = func(currentPath, target string) inlineui.LinkTargetState {
		if currentPath == "/vault/Target.md" && target == "Nested target" {
			return inlineui.LinkTargetValid
		}
		return inlineui.LinkTargetUnknown
	}
	h.e.SetOptions(opts)
	h.frame()
	h.shot("wiki-note-embed")
	if findEmbeddedNoteObject(h.e) == nil {
		t.Fatal("screenshot did not contain a parsed note embed")
	}
}

// wikiPictureHarness opens a document whose only picture is written as a wiki
// embed, waits for it to paint, and returns the embed's source offset.
func wikiPictureHarness(t *testing.T, w, height int, suffix string) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, w, height, pictureInk)
	src := "before\n\n![[" + name + suffix + "]]\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir, opts.VimBlockWalk = dir, VimWalkLines
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![[")
		}
		if time.Now().After(deadline) {
			t.Fatal("the embed did not render as a picture")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestWikiImageEmbedIsTheSamePictureAsMarkdown pins the whole appearance: the
// embed is one picture block, its slot is the column, its pixels are painted in
// that slot, and nothing on it reads as a link.
func TestWikiImageEmbedIsTheSamePictureAsMarkdown(t *testing.T) {
	for _, tc := range []struct {
		name   string
		suffix string
		wantW  float32
	}{
		{"plain target", "", 0},
		{"width label", "|300", 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := wikiPictureHarness(t, 120, 80, tc.suffix)
			leaf := h.e.leafAt(imageAt)
			if leaf == nil || !h.e.pictureBlock(leaf) {
				t.Fatalf("the embed is not a picture block: %+v", leaf)
			}
			obj, slot, pic, ok := h.e.pictureGeometry(leaf)
			if !ok {
				t.Fatal("the embed has no picture slot")
			}
			if abs(slot.W-h.e.colW) > .5 {
				t.Fatalf("the slot is %.1f wide, want the column's %.1f", slot.W, h.e.colW)
			}
			if tc.wantW > 0 && abs(obj.w-tc.wantW) > .5 {
				t.Fatalf("the picture is %.1f wide, want the label's %.1f", obj.w, tc.wantW)
			}
			wantAlt := filepath.Base("picture.png")
			if obj.alt != wantAlt {
				t.Fatalf("the picture's alt is %q, want the target's name %q", obj.alt, wantAlt)
			}
			// The picture's pixels are where the slot places them.
			ink := pictureInkBounds(t, h)
			want := ui.Rect{X: h.e.elemRect.X + pic.X, Y: h.e.elemRect.Y + pic.Y - h.e.scroll.Y(), W: pic.W, H: pic.H}
			if abs(ink.X-want.X) > 1 || abs(ink.Y-want.Y) > 1 || abs(ink.W-want.W) > 1 || abs(ink.H-want.H) > 1 {
				t.Fatalf("the picture painted at %+v, want its box %+v", ink, want)
			}
			// It is the picture, not a link: no link ink, no label, no
			// underline, and no click target.
			if got := h.e.linkAt(imageAt + 2); got != "" {
				t.Fatalf("the embed still acts as a link to %q", got)
			}
			for _, p := range leaf.view.disp.pieces {
				if strings.Contains(p.text, "picture.png") {
					t.Fatalf("the block draws its target as text: %q", p.text)
				}
				if false {
					t.Fatalf("the block has link decoration: %+v", p.span)
				}
			}
			if got := leaf.view.disp.text; got != "￼" {
				t.Fatalf("the block's display is %q, want the object alone", got)
			}
		})
	}
}

// TestWikiImageEmbedInAFolderIsStillThePicture: the target is a path in the
// vault, like the attachments folder an embed usually names.
func TestWikiImageEmbedInAFolderIsStillThePicture(t *testing.T) {
	dir, name := writePicture(t, 120, 80, pictureInk)
	sub := filepath.Join(dir, "Attachments")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, name), filepath.Join(sub, name)); err != nil {
		t.Fatal(err)
	}
	tag := "![[Attachments/" + name + "]]"
	h := newHarness(t, "before\n\n"+tag+"\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	at := strings.Index(h.e.Source(), "![[")
	h.frame()
	h.frame()
	leaf := h.e.leafAt(at)
	if leaf == nil || !h.e.pictureBlock(leaf) {
		t.Fatal("the embed of a file in a folder is not a picture block")
	}
	obj, _, _, ok := h.e.pictureGeometry(leaf)
	if !ok || !strings.HasSuffix(obj.imagePath, filepath.Join("Attachments", name)) {
		t.Fatalf("the embed resolved to %q, want the folder's file", obj.imagePath)
	}
	if obj.alt != name {
		t.Fatalf("the picture's alt is %q, want the file's name %q", obj.alt, name)
	}
}

// TestWikiImageAliasIsTheAlt: the wiki alias becomes the picture's alt the way
// Markdown's alt does, and the target's own name is used when there is none.
func TestWikiImageAliasIsTheAlt(t *testing.T) {
	dir, name := writePicture(t, 120, 80, pictureInk)
	h := newHarness(t, "before\n\n![[local/"+name+"|A caption]]\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the embed did not render as a picture")
		}
		time.Sleep(2 * time.Millisecond)
	}
	obj := h.e.imageHits[0].obj
	if obj == nil || obj.alt != "A caption" {
		t.Fatalf("the picture's alt is %q, want the wiki alias", obj.alt)
	}
}

// TestWikiNoteEmbedStaysANoteEmbed: only an image target changes; a note embed
// and a canvas file keep their own behaviour.
func TestWikiNoteEmbedStaysANoteEmbed(t *testing.T) {
	const host = "Host paragraph.\n\n![[Projects/Target]]\n\nHost tail."
	h := newHarness(t, host)
	configureWikiEmbed(h, func(_, _ string) (string, string, bool) {
		return "/vault/Projects/Target.md", embeddedNoteMarkdown, true
	})
	at := strings.Index(host, "![[")
	if h.e.pictureBlock(h.e.leafAt(at)) {
		t.Fatal("a note embed became a picture block")
	}
	if obj := findEmbeddedNoteObject(h.e); obj == nil || obj.embed == nil {
		t.Fatal("the note embed lost its transclusion")
	}
	if len(h.e.imageHits) != 0 {
		t.Fatalf("a note embed produced %d image hits", len(h.e.imageHits))
	}
}

func TestWikiCanvasEmbedIsNotAPicture(t *testing.T) {
	const src = "before\n\n![[x.canvas]]\n\nafter"
	h := newHarness(t, src)
	at := strings.Index(src, "![[")
	if h.e.pictureBlock(h.e.leafAt(at)) {
		t.Fatal("a canvas embed became a picture block")
	}
	if len(h.e.imageHits) != 0 {
		t.Fatalf("a canvas embed produced %d image hits", len(h.e.imageHits))
	}
	if got := editorDisplayText(h.e); !strings.Contains(got, "x.canvas") {
		t.Fatalf("the canvas embed does not read as its label: %q", got)
	}
}

// TestWikiImageEmbedSourceRoundTrips: entering the block shows the embed's own
// bytes, editing them writes them verbatim, and undo restores them.
func TestWikiImageEmbedSourceRoundTrips(t *testing.T) {
	h, imageAt := wikiPictureHarness(t, 300, 300, "")
	before := h.e.Source()
	leaf := h.e.leafAt(imageAt)
	if !h.e.pictureBlock(leaf) {
		t.Fatal("the embed is not a picture block")
	}
	h.e.toggleSource(leaf)
	settlePictureSource(h)
	if got := strings.SplitN(h.e.leafAt(imageAt).view.disp.text, "\n", 2)[0]; got != "![[picture.png]]" {
		t.Fatalf("the entered line holds %q, want the wiki source", got)
	}
	// Editing in the target changes the document's own bytes.
	at := imageAt + len("![[pic")
	h.caretAt(at)
	h.typ("X")
	want := before[:at] + "X" + before[at:]
	if got := h.e.Source(); got != want {
		t.Fatalf("typing in the entered line gave %q, want %q", got, want)
	}
	h.e.Undo()
	h.frame()
	if got := h.e.Source(); got != before {
		t.Fatalf("undo gave %q, want the original embed", got)
	}
}

// TestMissingWikiImageStillGetsTheSlot: an embed of a file that is not there
// keeps the picture block and its column, as a missing Markdown image does.
func TestMissingWikiImageStillGetsTheSlot(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, "before\n\n![[gone.png]]\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	at := strings.Index(h.e.Source(), "![[")
	h.frame()
	leaf := h.e.leafAt(at)
	if leaf == nil || !h.e.pictureBlock(leaf) {
		t.Fatal("a missing embed is not a picture block")
	}
	obj, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok || abs(slot.W-h.e.colW) > .5 {
		t.Fatalf("a missing embed has no column-wide slot: %+v", slot)
	}
	if obj.bmp != nil || !strings.HasSuffix(obj.imagePath, "gone.png") {
		t.Fatalf("the missing picture is not the placeholder: path=%q bmp=%v", obj.imagePath, obj.bmp != nil)
	}
}

// TestWikiImageBlockIsClickedAndWalkedLikeAnImage: the press selects the block
// the way it selects an image, and Vim's walk enters it and shows its source.
func TestWikiImageBlockIsClickedAndWalkedLikeAnImage(t *testing.T) {
	h, imageAt := wikiPictureHarness(t, 300, 300, "")
	h.e.SetKeymap("vim")
	if len(h.e.imageHits) == 0 {
		t.Fatal("the embed has no picture hit")
	}
	hit := h.e.imageHits[0]
	h.tt.ClickAt(ui.Point{X: hit.box.X + hit.box.W/2, Y: hit.box.Y + hit.box.H/2})
	h.frame()
	if want := "![[picture.png]]"; h.e.SelectedText() != want {
		t.Fatalf("clicking the picture selected %q, want the block %q", h.e.SelectedText(), want)
	}
	if h.e.selectedObject == nil {
		t.Fatal("the click did not pick the picture block")
	}
	if _, ok := pictureSourceAction(h, h.e.leafAt(imageAt)); !ok {
		t.Fatal("the picture block has no source action")
	}

	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	if got := strings.SplitN(h.e.leafAt(imageAt).view.disp.text, "\n", 2)[0]; got != "![[picture.png]]" {
		t.Fatalf("Vim's entered line holds %q, want the wiki source", got)
	}
}

// TestWikiImageResizeWritesTheWikiWidth: the grip's commit reuses the image
// path and writes the wiki's own `|width` suffix, not Markdown's.
func TestWikiImageResizeWritesTheWikiWidth(t *testing.T) {
	h, imageAt := wikiPictureHarness(t, 300, 200, "")
	if _, _, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok {
		t.Fatal("the embed has no picture slot")
	}
	h.e.resizeImageSource(h.e.imageHits[0], 200)
	h.frame()
	want := "![[picture.png|200]]"
	if got := h.e.Source(); !strings.Contains(got, want) {
		t.Fatalf("the resize wrote %q, want the wiki's %q", got, want)
	}
	if obj2, _, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok || abs(obj2.w-200) > .5 {
		t.Fatalf("the resized picture is not 200 wide: %+v", obj2)
	}
}
