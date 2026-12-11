package workspace

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrSessionClosed = errors.New("application/workspace: session is closed")
	ErrUnknownTab    = errors.New("application/workspace: tab does not exist")
	ErrUnknownPane   = errors.New("application/workspace: pane does not exist")
	ErrUnknownSplit  = errors.New("application/workspace: split does not exist")
)

// WorkspaceSession coordinates the durable workspace snapshot and ephemeral focus
// history. It never owns editor buffers or rendered pane contents.
type WorkspaceSession struct {
	mu          sync.RWMutex
	repository  Repository
	state       State
	recentFocus map[TabID][]PaneID
	recentTabs  []TabID
	closed      bool
}

func NewWorkspaceSession(repository Repository, initial State) (*WorkspaceSession, error) {
	if initial.Version == 0 {
		initial.Version = 1
	}
	if err := initial.Validate(); err != nil {
		return nil, err
	}
	root, err := cleanAbsolutePath(initial.VaultPath)
	if err != nil {
		return nil, err
	}
	initial.VaultPath = root
	if err := validateOwnedDocuments(initial); err != nil {
		return nil, err
	}
	s := &WorkspaceSession{repository: repository, state: cloneState(initial), recentFocus: make(map[TabID][]PaneID)}
	for _, tab := range initial.Tabs {
		if tab.ActivePaneID != "" {
			s.rememberFocusLocked(tab.ID, tab.ActivePaneID)
		}
	}
	if initial.ActiveTab != "" {
		s.rememberTabLocked(initial.ActiveTab)
	}
	return s, nil
}

func (s *WorkspaceSession) Snapshot() State {
	if s == nil {
		return State{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneState(s.state)
}

// SwitchVault replaces the portable workspace state when its vault identity
// changes or its current document lies outside the target vault. The plan
// identifies why surfaces must reset and which default tab the host should use.
func (s *WorkspaceSession) SwitchVault(path, activeDocumentPath string) (VaultSwitchPlan, error) {
	if s == nil {
		return VaultSwitchPlan{}, ErrSessionClosed
	}
	target, err := cleanAbsolutePath(path)
	if err != nil {
		return VaultSwitchPlan{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return VaultSwitchPlan{}, ErrSessionClosed
	}
	previous, err := cleanAbsolutePath(s.state.VaultPath)
	if err != nil {
		return VaultSwitchPlan{}, err
	}
	activePath, err := cleanAbsolutePath(activeDocumentPath)
	if err != nil {
		return VaultSwitchPlan{}, err
	}
	vaultChanged := previous != target
	documentOutside := activePath != "" && !isOwnedDocumentPath(target, activePath)
	cause := VaultResetNone
	if vaultChanged && documentOutside {
		cause = VaultResetRootAndDocumentOutsideTarget
	} else if vaultChanged {
		cause = VaultResetRootChanged
	} else if documentOutside {
		cause = VaultResetDocumentOutsideTarget
	}
	reset := cause != VaultResetNone
	if !reset {
		plan, err := makeRestorePlan(s.state)
		if err != nil {
			return VaultSwitchPlan{}, err
		}
		s.state = plan.State
		return VaultSwitchPlan{
			PreviousVaultPath: previous, VaultPath: target, ActiveDocumentPath: activePath,
			State: plan.State, DefaultTab: plan.DefaultTab,
		}, nil
	}
	state := State{Version: 1, VaultPath: target}
	s.state = state
	s.recentFocus = make(map[TabID][]PaneID)
	s.recentTabs = nil
	return VaultSwitchPlan{
		PreviousVaultPath: previous, VaultPath: target, ActiveDocumentPath: activePath,
		Cause: cause,
		State: state, DefaultTab: DefaultTabPlan{Decision: CreateBlankTab, TabID: DefaultTabID, PaneID: DefaultPaneID},
	}, nil
}

// RecordActiveDocument atomically updates the active pane's document/cursor
// and focus. If the workspace is empty, the application creates its canonical
// default tab and pane instead of asking the presentation layer to invent IDs.
func (s *WorkspaceSession) RecordActiveDocument(snapshot ActiveDocumentSnapshot) (ActiveDocumentPlan, error) {
	if s == nil {
		return ActiveDocumentPlan{}, ErrSessionClosed
	}
	if !filepath.IsAbs(snapshot.Path) || strings.TrimSpace(snapshot.Path) == "" || snapshot.CursorOffset < 0 {
		return ActiveDocumentPlan{}, fmt.Errorf("application/workspace: active document path and cursor are invalid")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ActiveDocumentPlan{}, ErrSessionClosed
	}
	path := filepath.Clean(snapshot.Path)
	if err := validateOwnedDocument(s.state.VaultPath, path); err != nil {
		return ActiveDocumentPlan{}, err
	}
	candidate := cloneState(s.state)
	createdDefault := len(candidate.Tabs) == 0
	var tab *Tab
	if createdDefault {
		doc := Document{Path: path, CursorOffset: snapshot.CursorOffset}
		candidate.Tabs = []Tab{{
			ID: DefaultTabID, ActivePaneID: DefaultPaneID,
			Layout: Leaf(Pane{ID: DefaultPaneID, Document: doc}),
		}}
		candidate.ActiveTab = DefaultTabID
		tab = &candidate.Tabs[0]
	} else {
		i := tabIndex(candidate.Tabs, candidate.ActiveTab)
		if i < 0 {
			return ActiveDocumentPlan{}, fmt.Errorf("%w: active tab %q", ErrUnknownTab, candidate.ActiveTab)
		}
		tab = &candidate.Tabs[i]
		pane := tab.ActivePaneID
		if snapshot.PaneID != "" {
			if !containsPane(tab.Layout, snapshot.PaneID) {
				return ActiveDocumentPlan{}, ErrUnknownPane
			}
			pane = snapshot.PaneID
		}
		if !containsPane(tab.Layout, pane) {
			pane, _ = firstPane(tab.Layout)
		}
		if !updatePane(&tab.Layout, pane, func(p *Pane) {
			p.Document = Document{Path: path, CursorOffset: snapshot.CursorOffset}
		}) {
			return ActiveDocumentPlan{}, ErrUnknownPane
		}
		tab.ActivePaneID = pane
		candidate.ActiveTab = tab.ID
	}
	if err := candidate.Validate(); err != nil {
		return ActiveDocumentPlan{}, err
	}
	s.state = candidate
	s.rememberFocusLocked(tab.ID, tab.ActivePaneID)
	s.rememberTabLocked(tab.ID)
	return ActiveDocumentPlan{State: cloneState(candidate), TabID: tab.ID, PaneID: tab.ActivePaneID, CreatedDefaultTab: createdDefault}, nil
}

// DocumentRelocation is one pane whose document path moved. The presentation
// layer carries the live surface, its buffer and its viewer to To, so a tab
// follows the file it shows instead of keeping a path that no longer exists.
type DocumentRelocation struct {
	TabID  TabID
	PaneID PaneID
	From   string
	To     string
}

// RemapDocuments rewrites every pane's document path through remap, carrying
// cursor offsets and focus with it. It is the workspace's one path-remapping
// surface: a rename, a move into another folder, and a folder move all reach
// the open tabs here, whether the pane shows a note or a picture.
//
// remap receives an absolute document path. Returning the same path leaves the
// pane untouched; returning an empty, relative or vault-escaping path rejects
// the whole remap, so a caller that cannot keep a tab can close it instead of
// persisting a document the workspace does not own. The returned snapshot is
// only handed out after every pane was remapped, which keeps a partial move
// from becoming durable.
func (s *WorkspaceSession) RemapDocuments(remap func(string) string) (State, []DocumentRelocation, error) {
	if s == nil {
		return State{}, nil, ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return State{}, nil, ErrSessionClosed
	}
	if remap == nil {
		return cloneState(s.state), nil, nil
	}
	candidate := cloneState(s.state)
	moved := make([]DocumentRelocation, 0, 2)
	var visit func(*LayoutNode, TabID) error
	visit = func(node *LayoutNode, tabID TabID) error {
		if pane, ok := node.Leaf(); ok {
			from := pane.Document.Path
			to := remap(from)
			if strings.TrimSpace(to) == "" || !filepath.IsAbs(to) {
				return ErrDocumentOutsideVault
			}
			to = filepath.Clean(to)
			if to == from {
				return nil
			}
			if err := validateOwnedDocument(candidate.VaultPath, to); err != nil {
				return err
			}
			node.Pane.Document.Path = to
			moved = append(moved, DocumentRelocation{TabID: tabID, PaneID: pane.ID, From: from, To: to})
			return nil
		}
		if !node.IsSplit() {
			return ErrUnknownPane
		}
		if err := visit(&node.Split.First, tabID); err != nil {
			return err
		}
		return visit(&node.Split.Next, tabID)
	}
	for i := range candidate.Tabs {
		if err := visit(&candidate.Tabs[i].Layout, candidate.Tabs[i].ID); err != nil {
			return State{}, nil, err
		}
	}
	if len(moved) == 0 {
		return cloneState(s.state), nil, nil
	}
	if err := candidate.Validate(); err != nil {
		return State{}, nil, err
	}
	s.state = candidate
	return cloneState(candidate), moved, nil
}

// Restore atomically applies a validated, vault-confined state and returns
// the exact document/focus plan for the presentation host.
func (s *WorkspaceSession) Restore(state State) (RestorePlan, error) {
	if s == nil {
		return RestorePlan{}, ErrSessionClosed
	}
	plan, err := makeRestorePlan(state)
	if err != nil {
		return RestorePlan{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return RestorePlan{}, ErrSessionClosed
	}
	s.state = cloneState(plan.State)
	s.recentFocus = make(map[TabID][]PaneID)
	s.recentTabs = nil
	for _, tab := range plan.State.Tabs {
		if tab.ActivePaneID != "" {
			s.rememberFocusLocked(tab.ID, tab.ActivePaneID)
		}
	}
	if plan.State.ActiveTab != "" {
		s.rememberTabLocked(plan.State.ActiveTab)
	}
	return plan, nil
}

func (s *WorkspaceSession) Focus(tabID TabID, paneID PaneID) error {
	if s == nil {
		return ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionClosed
	}
	i := tabIndex(s.state.Tabs, tabID)
	if i < 0 {
		return ErrUnknownTab
	}
	if !containsPane(s.state.Tabs[i].Layout, paneID) {
		return ErrUnknownPane
	}
	s.state.ActiveTab = tabID
	s.state.Tabs[i].ActivePaneID = paneID
	s.rememberFocusLocked(tabID, paneID)
	s.rememberTabLocked(tabID)
	return nil
}

// ActivateTab restores the tab's last active pane, or its first leaf when it
// has never had a focused pane.
func (s *WorkspaceSession) ActivateTab(tabID TabID) (PaneID, error) {
	if s == nil {
		return "", ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", ErrSessionClosed
	}
	i := tabIndex(s.state.Tabs, tabID)
	if i < 0 {
		return "", ErrUnknownTab
	}
	tab := &s.state.Tabs[i]
	paneID := tab.ActivePaneID
	if !containsPane(tab.Layout, paneID) {
		paneID, _ = firstPane(tab.Layout)
		tab.ActivePaneID = paneID
	}
	s.state.ActiveTab = tabID
	s.rememberFocusLocked(tabID, paneID)
	s.rememberTabLocked(tabID)
	return paneID, nil
}

// CreateTab adds a validated durable tab. When activate is true the new tab
// becomes current; otherwise the existing active tab remains unchanged.
func (s *WorkspaceSession) CreateTab(tab Tab, activate bool) error {
	if s == nil {
		return ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionClosed
	}
	if tab.ID == "" || tab.ActivePaneID == "" || tab.ID == s.state.ActiveTab || tabIndex(s.state.Tabs, tab.ID) >= 0 {
		return fmt.Errorf("%w: tab identity or active pane is invalid", ErrInvalidState)
	}
	if err := validateOwnedTab(s.state.VaultPath, tab); err != nil {
		return err
	}
	candidate := cloneState(s.state)
	candidate.Tabs = append(candidate.Tabs, cloneTab(tab))
	if activate || candidate.ActiveTab == "" {
		candidate.ActiveTab = tab.ID
	}
	if err := candidate.Validate(); err != nil {
		return err
	}
	s.state = candidate
	s.rememberFocusLocked(tab.ID, tab.ActivePaneID)
	if candidate.ActiveTab == tab.ID {
		s.rememberTabLocked(tab.ID)
	}
	return nil
}

// CloseTab removes a tab and selects the most recently active surviving tab,
// falling back to the first tab when no runtime focus history remains.
func (s *WorkspaceSession) CloseTab(tabID TabID) (TabID, error) {
	if s == nil {
		return "", ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", ErrSessionClosed
	}
	index := tabIndex(s.state.Tabs, tabID)
	if index < 0 {
		return "", ErrUnknownTab
	}
	candidate := cloneState(s.state)
	candidate.Tabs = append(candidate.Tabs[:index], candidate.Tabs[index+1:]...)
	if candidate.ActiveTab == tabID {
		candidate.ActiveTab = focusTabFallback(s.recentTabs, candidate.Tabs)
	}
	if err := candidate.Validate(); err != nil {
		return "", err
	}
	s.state = candidate
	delete(s.recentFocus, tabID)
	s.pruneTabsLocked()
	return candidate.ActiveTab, nil
}

// MoveTab reorders a tab to the given zero-based position without changing
// active-tab identity. An invalid target index leaves the snapshot untouched.
func (s *WorkspaceSession) MoveTab(tabID TabID, index int) error {
	if s == nil {
		return ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionClosed
	}
	from := tabIndex(s.state.Tabs, tabID)
	if from < 0 {
		return ErrUnknownTab
	}
	if index < 0 || index >= len(s.state.Tabs) {
		return fmt.Errorf("%w: tab index %d is out of range", ErrInvalidState, index)
	}
	candidate := cloneState(s.state)
	tab := candidate.Tabs[from]
	candidate.Tabs = append(candidate.Tabs[:from], candidate.Tabs[from+1:]...)
	candidate.Tabs = append(candidate.Tabs, Tab{})
	copy(candidate.Tabs[index+1:], candidate.Tabs[index:])
	candidate.Tabs[index] = tab
	if err := candidate.Validate(); err != nil {
		return err
	}
	s.state = candidate
	return nil
}

func (s *WorkspaceSession) UpdateDocument(tabID TabID, paneID PaneID, doc Document) error {
	if s == nil {
		return ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionClosed
	}
	i := tabIndex(s.state.Tabs, tabID)
	if i < 0 {
		return ErrUnknownTab
	}
	if strings.TrimSpace(doc.Path) == "" || doc.CursorOffset < 0 {
		return fmt.Errorf("application/workspace: document path and cursor offset are invalid")
	}
	if err := validateOwnedDocument(s.state.VaultPath, doc.Path); err != nil {
		return err
	}
	if !updatePane(&s.state.Tabs[i].Layout, paneID, func(p *Pane) { p.Document = doc }) {
		return ErrUnknownPane
	}
	return nil
}

// SetLayout replaces one tab's complete split tree. Existing active focus is
// retained when its pane survives; otherwise the first pane becomes active.
func (s *WorkspaceSession) SetLayout(tabID TabID, layout LayoutNode) error {
	if s == nil {
		return ErrSessionClosed
	}
	if err := (State{Version: 1, ActiveTab: tabID, Tabs: []Tab{{ID: tabID, Layout: layout}}}).Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionClosed
	}
	if err := validateOwnedLayout(s.state.VaultPath, layout); err != nil {
		return err
	}
	i := tabIndex(s.state.Tabs, tabID)
	if i < 0 {
		return ErrUnknownTab
	}
	s.state.Tabs[i].Layout = cloneNode(layout)
	if !containsPane(layout, s.state.Tabs[i].ActivePaneID) {
		pane, _ := firstPane(layout)
		s.state.Tabs[i].ActivePaneID = pane
	}
	return nil
}

// SetSplitRatio updates a split identified by its stable tree path ("root",
// "root/first", ...). The ratio remains a domain value, not a UI width.
func (s *WorkspaceSession) SetSplitRatio(tabID TabID, nodePath string, ratio float64) error {
	if s == nil {
		return ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionClosed
	}
	i := tabIndex(s.state.Tabs, tabID)
	if i < 0 {
		return ErrUnknownTab
	}
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 || ratio >= 1 {
		return fmt.Errorf("%w: split ratio must be between 0 and 1", ErrInvalidState)
	}
	candidate := cloneState(s.state)
	if !setSplitRatio(&candidate.Tabs[i].Layout, nodePath, ratio) {
		return fmt.Errorf("%w: %q", ErrUnknownSplit, nodePath)
	}
	if err := candidate.Validate(); err != nil {
		return err
	}
	s.state = candidate
	return nil
}

// ClosePane removes the leaf and collapses its parent split. When the focused
// pane closes, focus returns to the most recently focused surviving pane.
func (s *WorkspaceSession) ClosePane(tabID TabID, paneID PaneID) (PaneID, error) {
	if s == nil {
		return "", ErrSessionClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", ErrSessionClosed
	}
	i := tabIndex(s.state.Tabs, tabID)
	if i < 0 {
		return "", ErrUnknownTab
	}
	candidate := cloneState(s.state)
	tab := &candidate.Tabs[i]
	if !containsPane(tab.Layout, paneID) {
		return "", ErrUnknownPane
	}
	if paneCount(tab.Layout) == 1 {
		return "", ErrUnknownPane
	}
	removePane(&tab.Layout, paneID)
	if tab.ActivePaneID == paneID {
		tab.ActivePaneID = focusFallback(s.recentFocus[tabID], tab.Layout)
	}
	if err := candidate.Validate(); err != nil {
		return "", err
	}
	s.state = candidate
	s.pruneFocusLocked(tabID, tab.Layout)
	if candidate.ActiveTab == tabID {
		s.rememberFocusLocked(tabID, tab.ActivePaneID)
	}
	return tab.ActivePaneID, nil
}

func (s *WorkspaceSession) FocusHistory(tabID TabID) []PaneID {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]PaneID(nil), s.recentFocus[tabID]...)
}

func (s *WorkspaceSession) Persist() error {
	if s == nil {
		return ErrSessionClosed
	}
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return ErrSessionClosed
	}
	repository, state := s.repository, cloneState(s.state)
	s.mu.RUnlock()
	if repository == nil {
		return ErrUnavailable
	}
	state, err := stateForPersistence(state)
	if err != nil {
		return err
	}
	return repository.Save(state)
}

func (s *WorkspaceSession) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func (s *WorkspaceSession) rememberFocusLocked(tab TabID, pane PaneID) {
	if pane == "" {
		return
	}
	history := s.recentFocus[tab]
	filtered := make([]PaneID, 0, len(history)+1)
	filtered = append(filtered, pane)
	for _, prior := range history {
		if prior != pane {
			filtered = append(filtered, prior)
		}
	}
	s.recentFocus[tab] = filtered
}

func (s *WorkspaceSession) rememberTabLocked(tab TabID) {
	if tab == "" {
		return
	}
	history := make([]TabID, 0, len(s.recentTabs)+1)
	history = append(history, tab)
	for _, prior := range s.recentTabs {
		if prior != tab {
			history = append(history, prior)
		}
	}
	s.recentTabs = history
}

func (s *WorkspaceSession) pruneTabsLocked() {
	kept := make([]TabID, 0, len(s.recentTabs))
	for _, id := range s.recentTabs {
		if tabIndex(s.state.Tabs, id) >= 0 {
			kept = append(kept, id)
		}
	}
	s.recentTabs = kept
}

func focusTabFallback(history []TabID, tabs []Tab) TabID {
	for _, id := range history {
		if tabIndex(tabs, id) >= 0 {
			return id
		}
	}
	if len(tabs) == 0 {
		return ""
	}
	return tabs[0].ID
}

func (s *WorkspaceSession) pruneFocusLocked(tab TabID, layout LayoutNode) {
	history := s.recentFocus[tab]
	kept := make([]PaneID, 0, len(history))
	for _, pane := range history {
		if containsPane(layout, pane) {
			kept = append(kept, pane)
		}
	}
	s.recentFocus[tab] = kept
}

func focusFallback(history []PaneID, layout LayoutNode) PaneID {
	for _, pane := range history {
		if containsPane(layout, pane) {
			return pane
		}
	}
	pane, _ := firstPane(layout)
	return pane
}

func tabIndex(tabs []Tab, id TabID) int {
	for i := range tabs {
		if tabs[i].ID == id {
			return i
		}
	}
	return -1
}

func containsPane(node LayoutNode, id PaneID) bool {
	if id == "" {
		return false
	}
	if pane, ok := node.Leaf(); ok {
		return pane.ID == id
	}
	if !node.IsSplit() {
		return false
	}
	return containsPane(node.Split.First, id) || containsPane(node.Split.Next, id)
}

func firstPane(node LayoutNode) (PaneID, bool) {
	var id PaneID
	found := false
	node.Walk(func(pane Pane) {
		if !found {
			id, found = pane.ID, true
		}
	})
	return id, found
}

func paneCount(node LayoutNode) int {
	count := 0
	node.Walk(func(Pane) { count++ })
	return count
}

func updatePane(node *LayoutNode, id PaneID, update func(*Pane)) bool {
	if pane, ok := node.Leaf(); ok {
		if pane.ID != id {
			return false
		}
		update(node.Pane)
		return true
	}
	if !node.IsSplit() {
		return false
	}
	return updatePane(&node.Split.First, id, update) || updatePane(&node.Split.Next, id, update)
}

func setSplitRatio(node *LayoutNode, nodePath string, ratio float64) bool {
	if !node.IsSplit() {
		return false
	}
	if nodePath == "root" {
		node.Split.Ratio = ratio
		return true
	}
	if len(nodePath) <= 5 || nodePath[:5] != "root/" {
		return false
	}
	remaining := nodePath[5:]
	if remaining == "first" {
		return setSplitRatio(&node.Split.First, "root", ratio)
	}
	if remaining == "next" {
		return setSplitRatio(&node.Split.Next, "root", ratio)
	}
	if len(remaining) > 6 && remaining[:6] == "first/" {
		return setSplitRatio(&node.Split.First, "root/"+remaining[6:], ratio)
	}
	if len(remaining) > 5 && remaining[:5] == "next/" {
		return setSplitRatio(&node.Split.Next, "root/"+remaining[5:], ratio)
	}
	return false
}

func removePane(node *LayoutNode, id PaneID) bool {
	if !node.IsSplit() {
		if pane, ok := node.Leaf(); ok && pane.ID == id {
			*node = LayoutNode{}
			return true
		}
		return false
	}
	if removePane(&node.Split.First, id) {
		if node.Split.First.isEmpty() {
			*node = cloneNode(node.Split.Next)
		}
		return true
	}
	if removePane(&node.Split.Next, id) {
		if node.Split.Next.isEmpty() {
			*node = cloneNode(node.Split.First)
		}
		return true
	}
	return false
}

func cloneState(state State) State {
	copy := state
	copy.Tabs = append([]Tab(nil), state.Tabs...)
	for i := range copy.Tabs {
		copy.Tabs[i].Layout = cloneNode(state.Tabs[i].Layout)
	}
	return copy
}

func cloneTab(tab Tab) Tab {
	tab.Layout = cloneNode(tab.Layout)
	return tab
}

func cloneNode(node LayoutNode) LayoutNode {
	if pane, ok := node.Leaf(); ok {
		return Leaf(pane)
	}
	if !node.IsSplit() {
		return LayoutNode{}
	}
	return Branch(node.Split.Axis, node.Split.Ratio, cloneNode(node.Split.First), cloneNode(node.Split.Next))
}
