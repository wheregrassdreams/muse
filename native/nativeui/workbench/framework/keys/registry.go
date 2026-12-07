package keys

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// MenuPolicy says which presentation surfaces a binding belongs to.
type MenuPolicy struct {
	InMenu          bool
	ShowAccelerator bool
	InPalette       bool
}

// Binding is one keyboard action: the keys that run it, the scope that owns
// them, who executes it, and how it is presented. Run is the only execution
// entry: the menu, the palette, the router and a scope element all call it.
type Binding struct {
	ID     ID
	Label  func() string
	Chords []Chord
	Scope  Scope
	Owner  Owner
	Group  string
	Order  int
	// Enabled is an availability predicate. Nil means always available. A
	// disabled binding is neither registered by the router nor displayed by
	// a menu accelerator.
	Enabled func() bool
	// Repeat is the key-repeat policy. Dynamic bindings default to Reject.
	Repeat Repeat
	// Run is the one execution entry for OwnerExecutor; nil for
	// OwnerEditor and OwnerDisplay.
	Run func()
	// Menu says where the binding is projected.
	Menu MenuPolicy
	// PrecedenceNote documents a chord that legitimately appears in more
	// than one scope. Freeze rejects a cross-scope duplicate without one.
	PrecedenceNote string
	// ActionID optionally bridges to the semantic action layer.
	ActionID string
	// AllowBare admits a binding with no non-Shift modifier. It is only
	// legal in a focus scope (panel, overlay, tabs) and is skipped while a
	// text field or an input method has the keyboard.
	AllowBare bool
}

// EditorShortcut is what the composition root mirrors from the editor's own
// shortcut table. The keys package never imports the editor.
type EditorShortcut struct {
	ID       ID
	Chord    Chord
	Label    func() string
	Group    string
	Order    int
	ActionID string
}

// Conflict is one registry validation failure.
type Conflict struct {
	Code    string
	Message string
}

func (c Conflict) String() string { return c.Code + ": " + c.Message }

// MissingHint records a display lookup for an unknown binding ID.
type MissingHint struct {
	ID    ID
	Count int
}

// Registry owns every binding. It is frozen once at startup; Freeze reports
// every conflict at once instead of letting a warning through.
type Registry struct {
	platform  Platform
	bindings  []Binding
	byID      map[ID]Binding
	missing   map[ID]int
	conflicts []Conflict
	frozen    bool
}

// NewRegistry returns an empty registry for the running platform.
func NewRegistry() *Registry { return NewRegistryFor(FromRuntime()) }

// NewRegistryFor returns an empty registry for an explicit platform. Tests use
// it to render both projections without changing runtime.GOOS.
func NewRegistryFor(platform Platform) *Registry {
	return &Registry{platform: platform, byID: map[ID]Binding{}, missing: map[ID]int{}}
}

// Platform reports the platform the registry displays for.
func (r *Registry) Platform() Platform {
	if r == nil {
		return FromRuntime()
	}
	return r.platform
}

// Register adds a binding. Validation happens at Freeze so a composition root
// sees every problem at once.
func (r *Registry) Register(b Binding) error {
	if r == nil {
		return errors.New("keys: nil registry")
	}
	if r.frozen {
		return errors.New("keys: registry is frozen")
	}
	if b.Scope == "" {
		b.Scope = ScopeGlobal
	}
	r.bindings = append(r.bindings, b)
	return nil
}

// MustRegister registers a binding and panics on a programming error. It is
// the composition root's ergonomic form.
func (r *Registry) MustRegister(b Binding) {
	if err := r.Register(b); err != nil {
		panic(err)
	}
}

func (o Owner) String() string {
	switch o {
	case OwnerExecutor:
		return "executor-owned"
	case OwnerEditor:
		return "editor-owned"
	case OwnerDisplay:
		return "display-only"
	}
	return fmt.Sprintf("owner %d", uint8(o))
}

// PlatformsIllegal reports whether any chord names both the platform primary
// modifier and physical Control, which normalize to the same display on
// Windows and Linux.
func (b Binding) PlatformsIllegal() bool {
	for _, chord := range b.Chords {
		if chord.Mods&ModPrimary != 0 && chord.Mods&ModControl != 0 {
			return true
		}
	}
	return false
}

// Freeze validates and locks the registry. It returns every conflict, joined.
func (r *Registry) Freeze() error {
	if r == nil {
		return errors.New("keys: nil registry")
	}
	if r.frozen {
		return nil
	}
	r.conflicts = nil
	r.byID = make(map[ID]Binding, len(r.bindings))
	for _, b := range r.bindings {
		if b.ID == "" {
			r.conflict("E1", "binding has an empty ID")
			continue
		}
		if _, exists := r.byID[b.ID]; exists {
			r.conflict("E1", fmt.Sprintf("duplicate binding ID %q", b.ID))
			continue
		}
		r.byID[b.ID] = b
		switch b.Owner {
		case OwnerExecutor:
			if b.Run == nil {
				r.conflict("E2", fmt.Sprintf("%q is an executor binding with no Run", b.ID))
			}
		case OwnerEditor, OwnerDisplay:
			if b.Run != nil {
				r.conflict("E2", fmt.Sprintf("%q is %s and must not have Run", b.ID, b.Owner))
			}
		default:
			r.conflict("E2", fmt.Sprintf("%q has an unknown owner %d", b.ID, b.Owner))
		}
		if len(b.Chords) == 0 {
			r.conflict("E1", fmt.Sprintf("%q has no chords", b.ID))
		}
		if b.Scope == ScopeGlobal {
			for _, chord := range b.Chords {
				if chord.Mods&^ModShift == 0 && !b.AllowBare {
					r.conflict("E6", fmt.Sprintf("%q is a global binding without a non-Shift modifier", b.ID))
				}
			}
		}
		if b.AllowBare && b.Scope == ScopeGlobal {
			r.conflict("E6", fmt.Sprintf("%q asks for a bare global binding", b.ID))
		}
		if b.PlatformsIllegal() {
			r.conflict("E6", fmt.Sprintf("%q combines the primary modifier with physical Control", b.ID))
		}
	}
	if len(r.conflicts) == 0 {
		r.checkPlatformCollisions()
	}
	r.frozen = true
	if len(r.conflicts) == 0 {
		return nil
	}
	messages := make([]string, len(r.conflicts))
	for i, conflict := range r.conflicts {
		messages[i] = conflict.String()
	}
	return errors.New(strings.Join(messages, "\n"))
}

func (r *Registry) conflict(code, message string) {
	r.conflicts = append(r.conflicts, Conflict{Code: code, Message: message})
}

type effectiveChord struct {
	mods   Mods
	key    Key
	scope  Scope
	owner  Owner
	hidden bool
	id     ID
	note   string
}

func (c effectiveChord) signature() string {
	return fmt.Sprintf("%d/%s", c.mods, c.key)
}

// effectiveMods is what the chord means on a platform: on macOS primary and
// physical Control are different keys; elsewhere both display and dispatch as
// Control.
func effectiveMods(mods Mods, p Platform) Mods {
	if p.isDarwin() {
		return mods
	}
	mods &^= ModPrimary
	return mods | ModControl
}

func (r *Registry) checkPlatformCollisions() {
	for _, platform := range []Platform{Darwin, Windows, Linux} {
		byScope := map[string][]effectiveChord{}
		bySignature := map[string][]effectiveChord{}
		for _, b := range r.bindings {
			for _, chord := range b.Chords {
				if !chord.Matches(platform) {
					continue
				}
				ec := effectiveChord{
					mods: effectiveMods(chord.Mods, platform), key: chord.Key,
					scope: b.Scope, owner: b.Owner, hidden: chord.Hidden,
					id: b.ID, note: b.PrecedenceNote,
				}
				scopeKey := string(b.Scope) + "|" + ec.signature()
				byScope[scopeKey] = append(byScope[scopeKey], ec)
				bySignature[ec.signature()] = append(bySignature[ec.signature()], ec)
			}
		}
		for _, bucket := range byScope {
			if len(bucket) > 1 {
				ids := bindingIDs(bucket)
				r.conflict("E3", fmt.Sprintf("on %s the same chord is bound twice in %s: %s", platform, bucket[0].scope, strings.Join(ids, ", ")))
			}
		}
		for _, bucket := range bySignature {
			if len(bucket) < 2 {
				continue
			}
			scopes := map[Scope]bool{}
			for _, ec := range bucket {
				scopes[ec.scope] = true
			}
			if len(scopes) > 1 {
				for _, ec := range bucket {
					if ec.note == "" {
						r.conflict("E4", fmt.Sprintf("on %s chord %s is shared by %s without a PrecedenceNote", platform, ec.signature(), strings.Join(bindingIDs(bucket), ", ")))
						break
					}
				}
			}
			var editor, executor bool
			for _, ec := range bucket {
				switch ec.owner {
				case OwnerEditor:
					editor = true
				case OwnerExecutor:
					executor = true
				}
			}
			if editor && executor {
				r.conflict("E5", fmt.Sprintf("on %s chord %s is both editor-owned and executor-owned: %s", platform, bucket[0].signature(), strings.Join(bindingIDs(bucket), ", ")))
			}
		}
	}
}

func bindingIDs(bucket []effectiveChord) []string {
	seen := map[ID]bool{}
	var ids []string
	for _, ec := range bucket {
		if seen[ec.id] {
			continue
		}
		seen[ec.id] = true
		ids = append(ids, string(ec.id))
	}
	sort.Strings(ids)
	return ids
}

// Conflicts returns the Freeze failures.
func (r *Registry) Conflicts() []Conflict {
	if r == nil {
		return nil
	}
	return append([]Conflict(nil), r.conflicts...)
}

// Binding returns a registered binding by ID.
func (r *Registry) Binding(id ID) (Binding, bool) {
	if r == nil {
		return Binding{}, false
	}
	b, ok := r.byID[id]
	return b, ok
}

// Bindings returns every binding in registration order.
func (r *Registry) Bindings() []Binding {
	if r == nil {
		return nil
	}
	return append([]Binding(nil), r.bindings...)
}

// ByScope returns the bindings of one scope in registration order.
func (r *Registry) ByScope(scope Scope) []Binding {
	if r == nil {
		return nil
	}
	var result []Binding
	for _, b := range r.bindings {
		if b.Scope == scope {
			result = append(result, b)
		}
	}
	return result
}

// HasScope reports whether any binding belongs to scope. A feature that can
// run without the composition root (a package test, for instance) uses it to
// keep its local fallback only when the registry did not declare the scope.
func (r *Registry) HasScope(scope Scope) bool {
	if r == nil {
		return false
	}
	for _, b := range r.bindings {
		if b.Scope == scope {
			return true
		}
	}
	return false
}

// EditorChords returns the chords mirrored from the editor's own table. The
// drift test compares this set with inputadapter.Shortcuts().
func (r *Registry) EditorChords() []Chord {
	if r == nil {
		return nil
	}
	var result []Chord
	for _, b := range r.bindings {
		if b.Owner == OwnerEditor {
			result = append(result, b.Chords...)
		}
	}
	return result
}

// Enabled reports whether a binding is currently runnable.
func (b Binding) EnabledNow() bool {
	return b.Enabled == nil || b.Enabled()
}

// ChordsFor returns the chords executable on p, hidden aliases included.
func (b Binding) ChordsFor(p Platform) []Chord {
	var result []Chord
	for _, chord := range b.Chords {
		if chord.Matches(p) {
			result = append(result, chord)
		}
	}
	return result
}

// DisplayChord returns the first visible chord on p.
func (b Binding) DisplayChord(p Platform) (Chord, bool) {
	for _, chord := range b.Chords {
		if chord.Hidden || !chord.Matches(p) {
			continue
		}
		return chord, true
	}
	return Chord{}, false
}

// noteMissing records a display lookup for an unknown ID. The runtime renders
// empty; tests fail on Missing.
func (r *Registry) noteMissing(id ID) {
	if r == nil {
		return
	}
	r.missing[id]++
}

// Missing returns the unknown IDs looked up since the last ResetMissing.
func (r *Registry) Missing() []MissingHint {
	if r == nil {
		return nil
	}
	result := make([]MissingHint, 0, len(r.missing))
	for id, count := range r.missing {
		result = append(result, MissingHint{ID: id, Count: count})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// ResetMissing clears the missing-ID log.
func (r *Registry) ResetMissing() {
	if r == nil {
		return
	}
	r.missing = map[ID]int{}
}

var (
	currentMu sync.RWMutex
	current   = NewRegistry()
)

// Use installs the process-wide registry. The composition root calls it once;
// deep presentation calls read Current instead of threading a formatter
// through every feature.
func Use(r *Registry) {
	if r == nil {
		return
	}
	currentMu.Lock()
	current = r
	currentMu.Unlock()
}

// Current returns the process-wide registry.
func Current() *Registry {
	currentMu.RLock()
	defer currentMu.RUnlock()
	return current
}

// ResetForTest replaces the process-wide registry with an empty one.
func ResetForTest() { Use(NewRegistry()) }
