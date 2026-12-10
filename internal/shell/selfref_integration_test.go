package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// waitUntil frames the window until check holds or the timeout expires. Unlike
// waitDocument it reports rather than fails, so one surface's failure does not
// hide the others in a characterization test.
func waitUntil(tt *ui.Tester, timeout time.Duration, check func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
}

// TestSelfReferenceDeletesLikeAnyOtherText pins the reported bug: a note that
// links to itself keeps that reference when the user selects it the way any
// other text is selected — a pointer press on the visible label, dragged
// across it, then Backspace. The reference must leave the editor, the file on
// disk, and the vault's index, exactly as the keyboard path already does.
//
// The wiki-link pointer path consumes the press as navigation before any
// selection starts (input_production.go:press). When the target is the note
// itself, that navigation resolves to the same document at offset 0, so the
// click is a silent no-op that parks the caret at the top: no selection is
// made, Backspace deletes nothing, and typing inserts elsewhere while the
// reference stays. The subtest with the keyboard selection shows the editor
// can delete the reference once a selection exists; the pointer is the broken
// part.
func TestSelfReferenceDeletesLikeAnyOtherText(t *testing.T) {
	const selfBody = "This note points at [[Self]] and at [[Self|itself]].\n"

	newVault := func(t *testing.T, notes map[string]string, open string) (*App, *ui.Tester, string) {
		t.Helper()
		notes["Self.md"] = selfBody
		a, tt, path := runtimeFixtureWithNotes(t, notes)
		doc := filepath.Join(filepath.Dir(path), filepath.FromSlash(open))
		openTestDocument(t, a, doc)
		waitDocument(t, tt, func() bool {
			return a.documentPath() == doc && a.workspace.vault != nil && len(a.workspace.vault.Outgoing("Self.md")) > 0
		})
		tt.Frame()
		a.noteEditor().FocusCommands().Focus()
		tt.Frame()
		return a, tt, doc
	}

	// dragLink presses on the link's first source offset, drags past its end
	// and releases: the selection gesture a reader uses on a link's label.
	dragLink := func(t *testing.T, a *App, tt *ui.Tester, start, end int) {
		t.Helper()
		x1, y, ok := a.noteEditor().NavigationCommands().WindowPoint(start)
		if !ok {
			t.Fatalf("no window point for link start %d", start)
		}
		x2, _, ok := a.noteEditor().NavigationCommands().WindowPoint(end)
		if !ok {
			t.Fatalf("no window point for link end %d", end)
		}
		tt.Press(x1+0.5, y)
		tt.Frame()
		tt.Move(x2+2, y)
		tt.Frame()
		tt.Release(x2+2, y)
		tt.Frame()
	}

	// assertDeleted checks the three surfaces the report names: the editor
	// source, the saved file, and the link index. Typing after the attempt is
	// part of the report: the reference must not stay or come back because the
	// caret never entered it.
	assertDeleted := func(t *testing.T, a *App, tt *ui.Tester, doc, reference string) {
		t.Helper()
		if source := a.noteEditor().Source(); strings.Contains(source, reference) {
			selection := a.noteEditor().NavigationCommands().SelectionRange()
			t.Errorf("the self-reference %q survived Backspace: source=%q caret=%d selection=%+v",
				reference, source, a.noteEditor().NavigationCommands().Caret(), selection)
		}
		tt.Type("x")
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, reference) {
			t.Errorf("the self-reference %q came back after typing: source=%q", reference, source)
		}
		waitUntil(tt, 4*time.Second, func() bool {
			saved, err := os.ReadFile(doc)
			return err == nil && !strings.Contains(string(saved), reference)
		})
		saved, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(saved), reference) {
			t.Errorf("the saved file still contains %q: %q", reference, saved)
		}
		waitUntil(tt, 4*time.Second, func() bool {
			for _, link := range a.workspace.vault.Outgoing("Self.md") {
				if link.Kind == "wiki" && link.Target == "Self" && link.Label == "" {
					return false
				}
			}
			return true
		})
		for _, link := range a.workspace.vault.Outgoing("Self.md") {
			if link.Kind == "wiki" && link.Target == "Self" && link.Label == "" {
				t.Errorf("the link index still has the deleted self-reference: %+v", link)
			}
		}
	}

	t.Run("pointer drag deletes the reference", func(t *testing.T) {
		a, tt, doc := newVault(t, map[string]string{}, "Self.md")
		source := a.noteEditor().Source()
		start := strings.Index(source, "[[Self]]")
		if start < 0 {
			t.Fatalf("fixture has no self-reference: %q", source)
		}
		dragLink(t, a, tt, start, start+len("[[Self]]"))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		assertDeleted(t, a, tt, doc, "[[Self]]")
	})

	t.Run("keyboard selection deletes the reference", func(t *testing.T) {
		a, tt, doc := newVault(t, map[string]string{}, "Self.md")
		source := a.noteEditor().Source()
		start := strings.Index(source, "[[Self]]")
		a.noteEditor().NavigationCommands().Select(start, start+len("[[Self]]"))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		assertDeleted(t, a, tt, doc, "[[Self]]")
	})

	t.Run("pointer drag deletes a self embed", func(t *testing.T) {
		a, tt, _ := newVault(t, map[string]string{}, "Self.md")
		body := "This note embeds ![[Self]] here.\n"
		if err := a.noteEditor().ReplaceUser(body); err != nil {
			t.Fatal(err)
		}
		waitDocument(t, tt, func() bool { return a.noteEditor().Source() == body })
		start := strings.Index(body, "![[Self]]")
		dragLink(t, a, tt, start, start+len("![[Self]]"))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, "![[Self]]") {
			t.Errorf("the self embed survived Backspace: %q", source)
		}
	})

	t.Run("pointer drag deletes a Markdown link to the note", func(t *testing.T) {
		a, tt, _ := newVault(t, map[string]string{}, "Self.md")
		body := "This note points at [itself](Self.md) here.\n"
		if err := a.noteEditor().ReplaceUser(body); err != nil {
			t.Fatal(err)
		}
		waitDocument(t, tt, func() bool { return a.noteEditor().Source() == body })
		start := strings.Index(body, "[itself](Self.md)")
		dragLink(t, a, tt, start, start+len("[itself](Self.md)"))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, "[itself](Self.md)") {
			t.Errorf("the Markdown self link survived Backspace: %q", source)
		}
	})

	t.Run("control link to another note deletes", func(t *testing.T) {
		a, tt, doc := newVault(t, map[string]string{"Other.md": "# Other\n\nbody\n"}, "Self.md")
		body := "This note points at [[Other]] and at [[Other|other]].\n"
		if err := a.noteEditor().ReplaceUser(body); err != nil {
			t.Fatal(err)
		}
		waitDocument(t, tt, func() bool { return a.noteEditor().Source() == body })
		start := strings.Index(body, "[[Other]]")
		a.noteEditor().NavigationCommands().Select(start, start+len("[[Other]]"))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if source := a.noteEditor().Source(); strings.Contains(source, "[[Other]]") {
			t.Errorf("the control reference survived Backspace: %q", source)
		}
		waitDocument(t, tt, func() bool { return !a.noteEditor().Snapshot().Dirty })
		saved, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(saved), "[[Other]]") {
			t.Errorf("the saved control note still contains the deleted link: %q", saved)
		}
		waitUntil(tt, 4*time.Second, func() bool {
			for _, link := range a.workspace.vault.Outgoing("Self.md") {
				if link.Kind == "wiki" && link.Target == "Other" && link.Label == "" {
					return false
				}
			}
			return true
		})
	})
}

// TestSelfReferenceIsListedInTheLinksSheetButDoesNotBlockDeletion records the
// dialog surface: a self-referencing note is listed as its own incoming link
// (the note is the source of that link), the sheet closes back onto the same
// document, and the editor still deletes the reference afterwards.
func TestSelfReferenceIsListedInTheLinksSheetButDoesNotBlockDeletion(t *testing.T) {
	body := "This note points at [[Self]] and at [[Self|itself]].\n"
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"Self.md": body})
	self := filepath.Join(filepath.Dir(path), "Self.md")
	openTestDocument(t, a, self)
	waitDocument(t, tt, func() bool { return a.documentPath() == self && len(a.workspace.vault.Backlinks("Self.md")) == 2 })
	tt.Frame()

	a.openLinks()
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.LinksBusy && len(a.workspace.vaultSnapshot.Incoming) > 0
	})
	incoming := a.workspace.vault.BacklinkSources("Self.md")
	if len(incoming) != 1 || incoming[0].Source != "Self.md" || incoming[0].Count != 2 {
		t.Fatalf("self-reference incoming rows = %+v, want one Self.md row with both links", incoming)
	}
	if !tt.HasText("Self.md") {
		t.Fatalf("the sheet did not list the note itself: %q", tt.Texts())
	}
	// The row's open action is a same-note navigation; closing the sheet must
	// not disturb the buffer or the tab.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	waitDocument(t, tt, func() bool { return !a.workspace.vaultSnapshot.LinksOpen })
	if a.documentPath() != self {
		t.Fatalf("closing the links sheet changed the document to %q", a.documentPath())
	}

	source := a.noteEditor().Source()
	start := strings.Index(source, "[[Self]]")
	a.noteEditor().FocusCommands().Focus()
	a.noteEditor().NavigationCommands().Select(start, start+len("[[Self]]"))
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if source := a.noteEditor().Source(); strings.Contains(source, "[[Self]]") {
		t.Fatalf("the links sheet cycle blocked deleting the self-reference: %q", source)
	}
	waitDocument(t, tt, func() bool { return len(a.workspace.vault.Backlinks("Self.md")) == 1 })
	if got := len(a.workspace.vault.Backlinks("Self.md")); got != 1 {
		t.Fatalf("backlinks after deleting one of two self links = %d, want the labeled one", got)
	}
}

// TestSelfReferenceLinkNavigationPolicy pins the seam the editor consults on a
// wiki-link press: a bare self-reference and an unresolved target must not
// consume the press (so the caret and a drag selection work), while an
// anchored self link and a link to another note keep following it. The press
// assertions check the same policy end to end through the real editor.
func TestSelfReferenceLinkNavigationPolicy(t *testing.T) {
	body := "Intro [[Self]] and [[Self#Section]] and [[Other]] and [[Missing]].\n\n# Section\n\nbody\n"
	a, tt, path := runtimeFixtureWithNotes(t, map[string]string{
		"Self.md":  body,
		"Other.md": "# Other\n\nbody\n",
	})
	self := filepath.Join(filepath.Dir(path), "Self.md")
	openTestDocument(t, a, self)
	waitDocument(t, tt, func() bool {
		if a.workspace.vault == nil || len(a.workspace.vault.Outgoing("Self.md")) != 4 {
			return false
		}
		_, ok := a.workspace.vault.ResolveLink("Self.md", "Self#Section")
		return ok
	})
	tt.Frame()
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()

	for _, tc := range []struct {
		href string
		want bool
		why  string
	}{
		{"wiki:Self", false, "a bare self-reference would only move the caret inside the note"},
		{"wiki:Self#Section", true, "an anchored self link still navigates to the heading"},
		{"wiki:Other", true, "a link to another note still opens it"},
		{"wiki:Missing", false, "an unresolved target has nowhere to navigate to"},
		{"wiki:Self#Nope", false, "an unresolved heading has nowhere to navigate to"},
	} {
		if got := a.linkNavigates(tc.href); got != tc.want {
			t.Errorf("linkNavigates(%q) = %v, want %v: %s", tc.href, got, tc.want, tc.why)
		}
	}

	clickLink := func(t *testing.T, a *App, tt *ui.Tester, start int) {
		t.Helper()
		x, y, ok := a.noteEditor().NavigationCommands().WindowPoint(start + 2)
		if !ok {
			t.Fatalf("no window point for link at %d", start)
		}
		tt.ClickAt(x, y)
		tt.Frame()
	}

	// A bare self-reference: the click must place the caret, not jump to the
	// top (which is what following the same note at offset 0 used to do).
	a.noteEditor().NavigationCommands().Select(0, 0)
	tt.Frame()
	clickLink(t, a, tt, strings.Index(body, "[[Self]]"))
	if a.documentPath() != self {
		t.Fatalf("a bare self-reference click changed the document to %q", a.documentPath())
	}
	if caret := a.noteEditor().NavigationCommands().Caret(); caret == 0 {
		t.Errorf("a bare self-reference click did not place the caret (caret=%d)", caret)
	}

	// An unresolved target: same, the press must not be swallowed.
	a.noteEditor().NavigationCommands().Select(0, 0)
	tt.Frame()
	clickLink(t, a, tt, strings.Index(body, "[[Missing]]"))
	if a.documentPath() != self {
		t.Fatalf("an unresolved link click changed the document to %q", a.documentPath())
	}
	if caret := a.noteEditor().NavigationCommands().Caret(); caret == 0 {
		t.Errorf("an unresolved link click did not place the caret (caret=%d)", caret)
	}

	// An anchored self link still navigates to its heading.
	a.noteEditor().NavigationCommands().Select(0, 0)
	tt.Frame()
	clickLink(t, a, tt, strings.Index(body, "[[Self#Section]]"))
	if a.documentPath() != self {
		t.Fatalf("an anchored self link changed the document to %q", a.documentPath())
	}
	// The same-note navigation lands on the heading's source offset (the
	// marker itself), unlike opening another note, which settles on the
	// heading text. Either way it must leave the clicked link for the heading
	// line, not stay where the press landed.
	heading := strings.Index(body, "# Section")
	if caret := a.noteEditor().NavigationCommands().Caret(); caret < heading {
		t.Errorf("anchored self link caret = %d, want the heading line at %d or later", caret, heading)
	}

	// A link to another note still opens it.
	clickLink(t, a, tt, strings.Index(body, "[[Other]]"))
	waitDocument(t, tt, func() bool { return filepath.Base(a.documentPath()) == "Other.md" })
}
