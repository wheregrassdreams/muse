package vim

import (
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

type testClipboard struct{ value string }

func (c *testClipboard) ReadText() string   { return c.value }
func (c *testClipboard) WriteText(s string) { c.value = s }

type fixedSearch struct{ at text.Offset }

func (s fixedSearch) Find(_ text.View, _ string, _ text.Offset, _ int, _ bool) (text.Range, bool) {
	return text.Range{From: s.at, To: s.at + 1}, true
}

func TestCountedDocumentLineMotionsAndHostPrefixIntents(t *testing.T) {
	s := text.MustSession("one\ntwo\nthree")
	v := New()
	commands := text.NewCommands()
	if err := RegisterCommands(commands); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"3", "g", "g"} {
		if _, err := text.Dispatch(v, commands, s, text.KeyEvent{Text: key}); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Snapshot().Selection().Head; got != 8 {
		t.Fatalf("3gg caret=%d, want start of third line at 8", got)
	}
	if err := s.SetSelection(text.Cursor(0)); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"2", "G"} {
		if _, err := text.Dispatch(v, commands, s, text.KeyEvent{Text: key}); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Snapshot().Selection().Head; got != 4 {
		t.Fatalf("2G caret=%d, want first nonblank of second line at 4", got)
	}

	if _, err := text.Dispatch(v, commands, s, text.KeyEvent{Text: "z"}); err != nil {
		t.Fatal(err)
	}
	intent, handled := v.HandleAt(text.KeyEvent{Text: "z"}, s.Snapshot(), time.Now())
	if !handled || intent.Name != IntentScrollLineCenter || intent.Count != 1 {
		t.Fatalf("zz host intent=(%+v,%v)", intent, handled)
	}
	if _, err := text.Dispatch(v, commands, s, text.KeyEvent{Text: "z"}); err != nil {
		t.Fatal(err)
	}
	intent, handled = v.HandleAt(text.KeyEvent{Text: "c"}, s.Snapshot(), time.Now())
	if !handled || intent.Name != IntentFoldClose {
		t.Fatalf("zc host intent=(%+v,%v)", intent, handled)
	}
}

func TestVimGenericLinewiseOperatorSemantics(t *testing.T) {
	cases := []struct {
		name string
		src  string
		pos  text.Offset
		op   string
		want text.Range
	}{
		{"delete final line consumes previous separator", "first\nsecond", 8, "d", text.Range{From: 5, To: 12}},
		{"change line keeps separators", "first\nsecond", 2, "c", text.Range{From: 0, To: 5}},
		{"yank line includes trailing separator", "first\nsecond", 2, "y", text.Range{From: 0, To: 6}},
		{"empty final line", "first\n", 6, "d", text.Range{From: 6, To: 6}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := LinewiseOperatorRange(text.MustBuffer(tc.src).View(), tc.pos, 1, tc.op)
			if got != tc.want {
				t.Fatalf("range=%+v want %+v", got, tc.want)
			}
		})
	}
	if got := LinewiseRegisterPayload("one\ntwo\n", 2); got != "one\ntwo\none\ntwo" {
		t.Fatalf("linewise payload=%q", got)
	}
	if got := FirstGrapheme("👩‍💻é"); got != "👩‍💻" {
		t.Fatalf("first grapheme=%q", got)
	}
	if got := TrimLastGrapheme("éx"); got != "é" {
		t.Fatalf("trimmed query=%q", got)
	}
}

func TestOperatorFindMotionsProduceOperatorRanges(t *testing.T) {
	cases := []struct {
		name string
		op   string
		move string
		want text.Range
	}{
		{"delete through", "d", "f", text.Range{From: 0, To: 4}},
		{"delete till", "d", "t", text.Range{From: 0, To: 3}},
		{"change through", "c", "f", text.Range{From: 0, To: 4}},
		{"yank till", "y", "t", text.Range{From: 0, To: 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := text.MustSession("abcXdefX")
			v := New()
			for _, key := range []string{tc.op, tc.move} {
				intent, handled := v.HandleAt(text.KeyEvent{Text: key}, session.Snapshot(), time.Now())
				if !handled || intent.Name != "" {
					t.Fatalf("prefix %q = %+v, %v; want handled pending prefix", key, intent, handled)
				}
			}
			intent, handled := v.HandleAt(text.KeyEvent{Text: "X"}, session.Snapshot(), time.Now())
			if !handled {
				t.Fatal("find character was not handled")
			}
			if tc.op == "y" {
				if intent.Name != "vim.collapse-selection" || v.View().Register != "abc" {
					t.Fatalf("yank intent/register = %+v/%q", intent, v.View().Register)
				}
				return
			}
			wantName := "vim.delete-range"
			if tc.op == "c" {
				wantName = "vim.change-range"
			}
			if intent.Name != wantName || intent.Range != tc.want || !intent.HasRange {
				t.Fatalf("operator find intent = %+v, want %s %+v", intent, wantName, tc.want)
			}
		})
	}
}

func TestOperatorFindCountDirectionAndFailedStateCleanup(t *testing.T) {
	session := text.MustSession("abcXdefX")
	v := New()
	for _, key := range []string{"2", "d", "f"} {
		if intent, handled := v.HandleAt(text.KeyEvent{Text: key}, session.Snapshot(), time.Now()); !handled || intent.Name != "" {
			t.Fatalf("prefix %q = %+v, %v", key, intent, handled)
		}
	}
	intent, handled := v.HandleAt(text.KeyEvent{Text: "X"}, session.Snapshot(), time.Now())
	if !handled || intent.Name != "vim.delete-range" || intent.Range != (text.Range{From: 0, To: 8}) {
		t.Fatalf("counted operator find = %+v, %v", intent, handled)
	}

	if err := session.SetSelection(text.Cursor(7)); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"d", "F"} {
		v.HandleAt(text.KeyEvent{Text: key}, session.Snapshot(), time.Now())
	}
	intent, _ = v.HandleAt(text.KeyEvent{Text: "X"}, session.Snapshot(), time.Now())
	if intent.Name != "vim.delete-range" || intent.Range != (text.Range{From: 3, To: 8}) {
		t.Fatalf("backward operator find = %+v", intent)
	}
	if v.View().FindCharacter != "X" {
		t.Fatalf("successful operator find did not update repeat character: %+v", v.View())
	}

	v = New()
	for _, key := range []string{"y", "T"} {
		v.HandleAt(text.KeyEvent{Text: key}, session.Snapshot(), time.Now())
	}
	intent, _ = v.HandleAt(text.KeyEvent{Text: "X"}, session.Snapshot(), time.Now())
	if intent.Name != "vim.collapse-selection" || v.View().Register != "defX" {
		t.Fatalf("backward yank-till = %+v register=%q", intent, v.View().Register)
	}

	for _, key := range []string{"d", "f"} {
		v.HandleAt(text.KeyEvent{Text: key}, session.Snapshot(), time.Now())
	}
	if intent, handled = v.HandleAt(text.KeyEvent{Text: "Z"}, session.Snapshot(), time.Now()); !handled || intent.Name != "" {
		t.Fatalf("failed find = %+v, %v", intent, handled)
	}
	if got := v.Sequence().Pending; got != "" || v.View().AwaitingCharacter != 0 {
		t.Fatalf("failed find left pending state: sequence=%+v view=%+v", v.Sequence(), v.View())
	}
	intent, handled = v.HandleAt(text.KeyEvent{Text: "x"}, session.Snapshot(), time.Now())
	if !handled || intent.Name != "vim.delete-range" {
		t.Fatalf("next command after failed find = %+v, %v", intent, handled)
	}
	for _, key := range []string{"c", "f", "Escape"} {
		v.HandleAt(text.KeyEvent{Text: key}, session.Snapshot(), time.Now())
	}
	if got := v.Sequence().Pending; got != "" || v.View().AwaitingCharacter != 0 || v.Sequence().OperatorCount != 0 {
		t.Fatalf("Escape left operator-find state: sequence=%+v view=%+v", v.Sequence(), v.View())
	}
}

func TestDoubledLinewiseDeleteAndChangeAtDocumentEnd(t *testing.T) {
	t.Run("delete consumes separator, not previous character", func(t *testing.T) {
		s, v, commands := setup(t, "first\nsecond", 8)
		key(t, s, v, commands, "d")
		key(t, s, v, commands, "d")
		if got := s.Snapshot().Text(); got != "first" {
			t.Fatalf("dd left %q, want first line only", got)
		}
	})
	t.Run("change retains line separator", func(t *testing.T) {
		s, v, commands := setup(t, "first\nsecond", 2)
		key(t, s, v, commands, "c")
		key(t, s, v, commands, "c")
		if got := s.Snapshot().Text(); got != "\nsecond" {
			t.Fatalf("cc removed separator: %q", got)
		}
	})
}

func TestZPrefixExpiresAndFallsThrough(t *testing.T) {
	s := text.MustSession("abc")
	v := New()
	start := time.Unix(10, 0)
	if intent, handled := v.HandleAt(text.KeyEvent{Text: "z"}, s.Snapshot(), start); !handled || intent.Name != "" {
		t.Fatalf("z prefix=(%+v,%v)", intent, handled)
	}
	if intent, handled := v.HandleAt(text.KeyEvent{Text: "x"}, s.Snapshot(), start.Add(time.Second)); !handled || intent.Name != "vim.delete-range" {
		t.Fatalf("expired prefix key did not become ordinary x=(%+v,%v)", intent, handled)
	}
}

func TestDetachedVimStateAndHostRegisterIntents(t *testing.T) {
	v := New()
	v.SetMode(Visual)
	v.SetPending("z", time.Unix(20, 0))
	v.SetCount(4)
	v.SetOperatorCount(2)
	v.SetLinewise(true)
	view := v.View()
	if view.Mode != Visual || view.Pending != "z" || view.Count != 4 || view.OperatorCount != 2 || !view.Linewise || view.ModeLabel() != "vim Visual 2z4" {
		t.Fatalf("view=%+v label=%q", view, view.ModeLabel())
	}
	v.SetHostRegister(RegisterTable)
	if !v.HasRegister() || v.View().RegisterKind != RegisterTable {
		t.Fatal("host table register state was not exposed")
	}
	v.SetMode(Normal)
	s := text.MustSession("abc")
	intent, handled := v.Handle(text.KeyEvent{Text: "P"}, s.Snapshot())
	if !handled || intent.Name != IntentPasteTableBefore || intent.Count != 4 {
		t.Fatalf("host table paste intent=(%+v,%v)", intent, handled)
	}
	v.SetTextRegister("line", true)
	state := v.View()
	if state.RegisterKind != RegisterText || !state.RegisterValid || !state.RegisterLine || state.Register != "line" {
		t.Fatalf("text register view=%+v", state)
	}
}

func TestSearchAndAwaitingInputStateAreHostObservable(t *testing.T) {
	v := New()
	v.SetSearching(-1, "partial", 12, 8, true, false)
	v.UpdateSearchQuery("query")
	v.SetLastSearch("last", 1)
	view := v.View()
	if !view.Searching || view.SearchDirection != -1 || view.SearchQuery != "query" || view.SearchStartCaret != 12 || view.SearchStartAnchor != 8 || !view.SearchStartInclusive || view.LastSearch != "last" || view.LastSearchDirection != 1 {
		t.Fatalf("search state=%+v", view)
	}
	v.SetAwaitingCharacter(-1, true, 3)
	view = v.View()
	if view.Searching || view.AwaitingCharacter != -1 || !view.AwaitingTill || view.CharacterCount != 3 {
		t.Fatalf("awaiting state=%+v", view)
	}
	v.ClearAwaitingCharacter()
	v.SetAwaitingReplacement(2)
	if state := v.View(); !state.AwaitingReplacement || state.CharacterCount != 2 {
		t.Fatalf("replacement state=%+v", state)
	}
	v.EndSearch()
	if state := v.View(); state.Searching || state.SearchQuery != "" {
		t.Fatalf("EndSearch retained prompt: %+v", state)
	}
}

func setup(t *testing.T, source string, at text.Offset) (*text.Session, *Keymap, *text.Commands) {
	t.Helper()
	s := text.MustSession(source)
	if err := s.SetSelection(text.Cursor(at)); err != nil {
		t.Fatal(err)
	}
	v := New()
	commands := text.NewCommands()
	if err := RegisterCommands(commands); err != nil {
		t.Fatal(err)
	}
	return s, v, commands
}

func key(t *testing.T, s *text.Session, v *Keymap, commands *text.Commands, value string) {
	t.Helper()
	handled, err := text.Dispatch(v, commands, s, text.KeyEvent{Text: value})
	if err != nil || !handled {
		t.Fatalf("key %q: handled=%v err=%v", value, handled, err)
	}
}

func keyNamed(t *testing.T, s *text.Session, v *Keymap, commands *text.Commands, name string) {
	t.Helper()
	handled, err := text.Dispatch(v, commands, s, text.KeyEvent{Key: name})
	if err != nil || !handled {
		t.Fatalf("key %q: handled=%v err=%v", name, handled, err)
	}
}

func TestDotReplaysInsertBackspaceAndDelete(t *testing.T) {
	t.Run("backspace sequence", func(t *testing.T) {
		s, v, c := setup(t, "abcd", 1)
		key(t, s, v, c, "i")
		key(t, s, v, c, "X")
		keyNamed(t, s, v, c, "Backspace")
		key(t, s, v, c, "Y")
		key(t, s, v, c, "Escape")
		if got := s.Snapshot().Text(); got != "aYbcd" {
			t.Fatalf("initial text=%q", got)
		}
		key(t, s, v, c, ".")
		if got := s.Snapshot().Text(); got != "aYYbcd" {
			t.Fatalf("repeated text=%q", got)
		}
	})
	t.Run("delete sequence", func(t *testing.T) {
		s, v, c := setup(t, "abcd", 1)
		key(t, s, v, c, "i")
		key(t, s, v, c, "X")
		keyNamed(t, s, v, c, "Delete")
		key(t, s, v, c, "Y")
		key(t, s, v, c, "Escape")
		if got := s.Snapshot().Text(); got != "aXYcd" {
			t.Fatalf("initial text=%q", got)
		}
		key(t, s, v, c, ".")
		if got := s.Snapshot().Text(); got != "aXXYcd" {
			t.Fatalf("repeated text=%q", got)
		}
	})
}

func TestDeleteWordAndLineOperators(t *testing.T) {
	t.Run("dw", func(t *testing.T) {
		s, v, c := setup(t, "one two\nthree", 0)
		key(t, s, v, c, "d")
		key(t, s, v, c, "w")
		if got := s.Snapshot().Text(); got != "two\nthree" {
			t.Fatalf("dw text=%q", got)
		}
		if register, line := v.RegisterValue(); register != "one " || line {
			t.Fatalf("dw register=%q line=%v", register, line)
		}
	})
	t.Run("dd middle line", func(t *testing.T) {
		s, v, c := setup(t, "a\nb\nc", 2)
		key(t, s, v, c, "d")
		key(t, s, v, c, "d")
		if got := s.Snapshot().Text(); got != "a\nc" {
			t.Fatalf("dd text=%q", got)
		}
		if register, line := v.RegisterValue(); register != "b\n" || !line {
			t.Fatalf("dd register=%q line=%v", register, line)
		}
	})
}

func TestVisualCharacterAndLineOperations(t *testing.T) {
	t.Run("character selection deletes inclusive range", func(t *testing.T) {
		s, v, c := setup(t, "abc", 0)
		key(t, s, v, c, "v")
		key(t, s, v, c, "l")
		if r, ok, line := v.SelectionRange(s.Snapshot()); !ok || line || r != (text.Range{From: 0, To: 2}) {
			t.Fatalf("visual range=%+v ok=%v line=%v", r, ok, line)
		}
		key(t, s, v, c, "d")
		if got := s.Snapshot().Text(); got != "c" {
			t.Fatalf("visual delete text=%q", got)
		}
	})
	t.Run("linewise selection deletes complete line", func(t *testing.T) {
		s, v, c := setup(t, "a\nb\nc", 2)
		key(t, s, v, c, "V")
		key(t, s, v, c, "d")
		if got := s.Snapshot().Text(); got != "a\nc" {
			t.Fatalf("line visual delete text=%q", got)
		}
	})
}

func TestVimInsertEscapeAndWordMotion(t *testing.T) {
	t.Run("insert then escape places normal caret on inserted character", func(t *testing.T) {
		s, v, c := setup(t, "abc", 1)
		key(t, s, v, c, "i")
		key(t, s, v, c, "X")
		key(t, s, v, c, "Escape")
		state := s.Snapshot()
		if state.Text() != "aXbc" || state.Selection() != text.Cursor(1) || v.Mode() != "normal" {
			t.Fatalf("text=%q selection=%+v mode=%s", state.Text(), state.Selection(), v.Mode())
		}
	})
	t.Run("counted word motion", func(t *testing.T) {
		s, v, c := setup(t, "one two three", 0)
		key(t, s, v, c, "2")
		key(t, s, v, c, "w")
		if got := s.Snapshot().Selection().Head; got != 8 {
			t.Fatalf("2w landed at %d, want 8", got)
		}
	})
}

func TestCharacterPasteBeforeAndAfter(t *testing.T) {
	t.Run("p inserts after the current character", func(t *testing.T) {
		s, v, c := setup(t, "abc", 1)
		key(t, s, v, c, "y")
		key(t, s, v, c, "h") // yank the character before the caret
		key(t, s, v, c, "p")
		if got := s.Snapshot().Text(); got != "abac" {
			t.Fatalf("p text=%q want %q", got, "abac")
		}
	})
	t.Run("P inserts before the current character", func(t *testing.T) {
		s, v, c := setup(t, "abc", 1)
		key(t, s, v, c, "y")
		key(t, s, v, c, "h") // yank the character before the caret
		key(t, s, v, c, "P")
		if got := s.Snapshot().Text(); got != "aabc" {
			t.Fatalf("P text=%q want %q", got, "aabc")
		}
	})
}

func TestEmptyLineMotionsAndLinewiseRegister(t *testing.T) {
	t.Run("horizontal motions stay on an empty line", func(t *testing.T) {
		s, v, c := setup(t, "alpha\n\nbeta", 6)
		key(t, s, v, c, "l")
		key(t, s, v, c, "h")
		if got := s.Snapshot().Selection().Head; got != 6 {
			t.Fatalf("empty-line horizontal motion landed at %d", got)
		}
	})
	t.Run("deleting empty line with yy/yank preserves empty register", func(t *testing.T) {
		s, v, c := setup(t, "alpha\n", 6)
		key(t, s, v, c, "y")
		key(t, s, v, c, "y")
		if value, line := v.RegisterValue(); value != "" || !line || !v.HasRegister() {
			t.Fatalf("register value=%q line=%v valid=%v", value, line, v.HasRegister())
		}
		key(t, s, v, c, "p")
		if got := s.Snapshot().Text(); got != "alpha\n\n" {
			t.Fatalf("put of empty line produced %q", got)
		}
	})
	t.Run("linewise put handles unterminated source lines", func(t *testing.T) {
		for _, tc := range []struct{ key, want string }{
			{key: "P", want: "beta\nalpha\nbeta"},
			{key: "p", want: "alpha\nbeta\nbeta"},
		} {
			s, v, c := setup(t, "alpha\nbeta", 6)
			key(t, s, v, c, "y")
			key(t, s, v, c, "y")
			if err := s.SetSelection(text.Cursor(0)); err != nil {
				t.Fatal(err)
			}
			key(t, s, v, c, tc.key)
			if got := s.Snapshot().Text(); got != tc.want {
				t.Fatalf("yy %s produced %q, want %q", tc.key, got, tc.want)
			}
		}
	})
}

func TestEmptyLineWordMotionsAndOperators(t *testing.T) {
	t.Run("e continues to next source word", func(t *testing.T) {
		s, v, c := setup(t, "alpha\n\nbeta", 6)
		key(t, s, v, c, "e")
		if got := s.Snapshot().Selection().Head; got != 10 {
			t.Fatalf("e landed at %d, want 10", got)
		}
	})
	t.Run("de removes the next word from an empty line", func(t *testing.T) {
		s, v, c := setup(t, "alpha\n\nbeta", 6)
		key(t, s, v, c, "d")
		key(t, s, v, c, "e")
		if got := s.Snapshot().Text(); got != "alpha\n" {
			t.Fatalf("de on empty line produced %q", got)
		}
	})
}

func TestSearchInputAndRepeatNavigation(t *testing.T) {
	s, v, c := setup(t, "alpha beta alpha", 0)
	key(t, s, v, c, "/")
	if !v.SearchActive() {
		t.Fatal("/ did not enter search input")
	}
	for _, ch := range []string{"a", "l", "p", "h", "a"} {
		key(t, s, v, c, ch)
	}
	key(t, s, v, c, "Enter")
	if got := s.Snapshot().Selection().Head; got != 11 {
		t.Fatalf("forward search landed at %d, want 11", got)
	}
	key(t, s, v, c, "n")
	if got := s.Snapshot().Selection().Head; got != 0 {
		t.Fatalf("wrapped n landed at %d, want 0", got)
	}
}

func TestBackwardSearchAndReverseRepeat(t *testing.T) {
	s, v, c := setup(t, "x a x a x", 8)
	key(t, s, v, c, "?")
	key(t, s, v, c, "a")
	key(t, s, v, c, "Enter")
	if got := s.Snapshot().Selection().Head; got != 6 {
		t.Fatalf("backward search landed at %d, want 6", got)
	}
	key(t, s, v, c, "N")
	if got := s.Snapshot().Selection().Head; got != 2 {
		t.Fatalf("reverse repeat landed at %d, want 2", got)
	}
}

func TestSearchUsesSmartCaseAndReplaceableProvider(t *testing.T) {
	t.Run("lowercase query is case insensitive", func(t *testing.T) {
		s, v, c := setup(t, "Alpha alpha", 0)
		for _, k := range []string{"/", "a", "l", "p", "h", "a", "Enter"} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Selection().Head; got != 6 {
			t.Fatalf("smart-case search landed at %d, want 6", got)
		}
	})
	t.Run("uppercase query is case sensitive", func(t *testing.T) {
		s, v, c := setup(t, "Alpha alpha", 0)
		for _, k := range []string{"/", "A", "l", "p", "h", "a", "Enter"} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Selection().Head; got != 0 {
			t.Fatalf("smart-case uppercase search landed at %d, want wrapped 0", got)
		}
	})
	t.Run("consumer provider can override search semantics", func(t *testing.T) {
		s, v, c := setup(t, "abc", 0)
		v.SetSearchProvider(fixedSearch{at: 2})
		for _, k := range []string{"/", "x", "Enter"} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Selection().Head; got != 2 {
			t.Fatalf("custom provider search landed at %d", got)
		}
	})
}

func TestSystemClipboardRegisterUsesHostPort(t *testing.T) {
	s, v, c := setup(t, "abc", 0)
	clipboard := &testClipboard{value: "Q"}
	v.SetClipboard(clipboard)
	for _, k := range []string{`"`, "+", "y", "w"} {
		key(t, s, v, c, k)
	}
	if clipboard.value != "abc" {
		t.Fatalf("system register yank=%q", clipboard.value)
	}
	clipboard.value = "Q"
	if err := s.SetSelection(text.Cursor(1)); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"`, "+", "P"} {
		key(t, s, v, c, k)
	}
	if got := s.Snapshot().Text(); got != "aQbc" {
		t.Fatalf("system register paste=%q", got)
	}
}

func TestWordAndDelimitedTextObjects(t *testing.T) {
	t.Run("diw", func(t *testing.T) {
		s, v, c := setup(t, "one two three", 5)
		for _, k := range []string{"d", "i", "w"} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Text(); got != "one  three" {
			t.Fatalf("diw text=%q", got)
		}
	})
	t.Run("daw includes trailing whitespace", func(t *testing.T) {
		s, v, c := setup(t, "one two three", 5)
		for _, k := range []string{"d", "a", "w"} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Text(); got != "one three" {
			t.Fatalf("daw text=%q", got)
		}
	})
	t.Run("ci quote changes only the inner text", func(t *testing.T) {
		s, v, c := setup(t, `say "hello" now`, 6)
		for _, k := range []string{"c", "i", `"`} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Text(); got != `say "" now` || v.Mode() != "insert" {
			t.Fatalf("ci quote text=%q mode=%q", got, v.Mode())
		}
	})
	t.Run("visual inner word", func(t *testing.T) {
		s, v, c := setup(t, "one two", 5)
		for _, k := range []string{"v", "i", "w", "d"} {
			key(t, s, v, c, k)
		}
		if got := s.Snapshot().Text(); got != "one " {
			t.Fatalf("visual iw delete text=%q", got)
		}
	})
}

func TestReplaceCharacterCommand(t *testing.T) {
	s, v, c := setup(t, "abc", 1)
	key(t, s, v, c, "r")
	key(t, s, v, c, "X")
	if got := s.Snapshot().Text(); got != "aXc" || s.Snapshot().Selection() != text.Cursor(1) {
		t.Fatalf("replace text=%q selection=%+v", got, s.Snapshot().Selection())
	}
}

func TestVimMotionAndReplaceUseExtendedGraphemes(t *testing.T) {
	t.Run("horizontal motion skips combining sequence", func(t *testing.T) {
		s, v, c := setup(t, "a\u0301b", 0)
		key(t, s, v, c, "l")
		if got := s.Snapshot().Selection().Head; got != 3 {
			t.Fatalf("l landed at byte %d, want 3", got)
		}
		key(t, s, v, c, "h")
		if got := s.Snapshot().Selection().Head; got != 0 {
			t.Fatalf("h landed at byte %d, want 0", got)
		}
	})
	t.Run("replace accepts one multi-rune grapheme", func(t *testing.T) {
		s, v, c := setup(t, "ab", 0)
		key(t, s, v, c, "r")
		key(t, s, v, c, "👨‍👩‍👧‍👦")
		if got := s.Snapshot().Text(); got != "👨‍👩‍👧‍👦b" {
			t.Fatalf("grapheme replacement=%q", got)
		}
	})
}

func TestDotRepeatsTheLastSimpleChange(t *testing.T) {
	t.Run("replacement", func(t *testing.T) {
		s, v, c := setup(t, "abc", 0)
		key(t, s, v, c, "r")
		key(t, s, v, c, "X")
		key(t, s, v, c, "l")
		key(t, s, v, c, ".")
		if got := s.Snapshot().Text(); got != "XXc" {
			t.Fatalf("dot after r text=%q", got)
		}
	})
	t.Run("delete motion", func(t *testing.T) {
		s, v, c := setup(t, "a verylongword", 0)
		key(t, s, v, c, "d")
		key(t, s, v, c, "w")
		key(t, s, v, c, ".")
		if got := s.Snapshot().Text(); got != "" {
			t.Fatalf("dot after dw text=%q", got)
		}
	})
	t.Run("change motion replays inserted text and motion", func(t *testing.T) {
		s, v, c := setup(t, "one two three", 0)
		for _, k := range []string{"c", "w", "X", "Escape"} {
			key(t, s, v, c, k)
		}
		if err := s.SetSelection(text.Cursor(1)); err != nil {
			t.Fatal(err)
		}
		key(t, s, v, c, ".")
		if got := s.Snapshot().Text(); got != "XXthree" {
			t.Fatalf("dot after cw text=%q", got)
		}
	})
	t.Run("insert text", func(t *testing.T) {
		s, v, c := setup(t, "abc", 0)
		key(t, s, v, c, "i")
		key(t, s, v, c, "X")
		key(t, s, v, c, "Escape")
		key(t, s, v, c, "l")
		key(t, s, v, c, ".")
		if got := s.Snapshot().Text(); got != "XXabc" {
			t.Fatalf("dot after insert text=%q", got)
		}
	})
}
