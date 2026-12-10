// Package workspacestore persists workspace snapshots in the per-user config
// directory. It validates portable layout data before it reaches the UI.
package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wheregrassdreams/tarn/internal/core/workspace"
)

type WorkspaceStore struct{ path string }

var _ workspace.Repository = (*WorkspaceStore)(nil)

func NewWorkspaceStore(path string) *WorkspaceStore { return &WorkspaceStore{path: path} }

func DefaultWorkspaceStorePath() string {
	if dir := os.Getenv("TARN_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "workspace.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Muse", "workspace.json")
}

func (s *WorkspaceStore) Load() (workspace.State, error) {
	if s == nil || s.path == "" {
		return workspace.State{}, errors.New("workspace store path is empty")
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return workspace.State{Version: 1}, nil
	}
	if err != nil {
		return workspace.State{}, err
	}
	var state workspace.State
	if err := json.Unmarshal(data, &state); err != nil {
		return workspace.State{}, err
	}
	if state.Version == 0 {
		if len(state.Tabs) != 0 {
			return workspace.State{}, fmt.Errorf("%w: version is required for tabbed snapshots", workspace.ErrInvalidState)
		}
		state, err = migrateLegacy(data)
		if err != nil {
			return workspace.State{}, err
		}
	}
	if err := state.Validate(); err != nil {
		return workspace.State{}, err
	}
	return cleanMissingDocuments(state), nil
}

func (s *WorkspaceStore) Save(state workspace.State) error {
	if s == nil || s.path == "" {
		return errors.New("workspace store path is empty")
	}
	if err := state.Validate(); err != nil {
		return err
	}
	if err := validateDocumentPaths(state); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	_, err = WriteAtomic(s.path, ".workspace-*.tmp", data, 0o600)
	return err
}

type legacyState struct {
	Root   string `json:"root,omitempty"`
	Path   string `json:"path,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

func migrateLegacy(data []byte) (workspace.State, error) {
	var old legacyState
	if err := json.Unmarshal(data, &old); err != nil {
		return workspace.State{}, err
	}
	state := workspace.State{Version: 1, VaultPath: old.Root}
	if old.Path == "" {
		return state, nil
	}
	if old.Root == "" {
		state.VaultPath = filepath.Dir(old.Path)
	}
	offset := old.Offset
	if offset < 0 {
		offset = 0
	}
	const tabID, paneID = "main", "main"
	state.Tabs = []workspace.Tab{{
		ID:           tabID,
		ActivePaneID: paneID,
		Layout:       workspace.Leaf(workspace.Pane{ID: paneID, Document: workspace.Document{Path: old.Path, CursorOffset: offset}}),
	}}
	state.ActiveTab = tabID
	return state, nil
}

func cleanMissingDocuments(state workspace.State) workspace.State {
	root := state.VaultPath
	if root != "" {
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return workspace.State{Version: 1}
		}
	}
	tabs := state.Tabs[:0]
	for _, tab := range state.Tabs {
		if node, ok := cleanNode(root, tab.Layout); ok {
			tab.Layout = node
			if !containsPane(node, tab.ActivePaneID) {
				tab.ActivePaneID = firstPane(node)
			}
			tabs = append(tabs, tab)
		}
	}
	state.Tabs = tabs
	if len(tabs) == 0 {
		state.ActiveTab = ""
		return state
	}
	for _, tab := range tabs {
		if tab.ID == state.ActiveTab {
			return state
		}
	}
	state.ActiveTab = tabs[0].ID
	return state
}

func cleanNode(root string, node workspace.LayoutNode) (workspace.LayoutNode, bool) {
	if pane, ok := node.Leaf(); ok {
		path := pane.Document.Path
		if !filepath.IsAbs(path) || root == "" || !withinRoot(root, path) {
			return workspace.LayoutNode{}, false
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return workspace.LayoutNode{}, false
		}
		return workspace.Leaf(pane), true
	}
	if !node.IsSplit() {
		return workspace.LayoutNode{}, false
	}
	split := node.Split
	first, firstOK := cleanNode(root, split.First)
	next, nextOK := cleanNode(root, split.Next)
	if !firstOK && !nextOK {
		return workspace.LayoutNode{}, false
	}
	if !firstOK {
		return next, true
	}
	if !nextOK {
		return first, true
	}
	return workspace.Branch(split.Axis, split.Ratio, first, next), true
}

func containsPane(node workspace.LayoutNode, id workspace.PaneID) bool {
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

func firstPane(node workspace.LayoutNode) workspace.PaneID {
	var id workspace.PaneID
	found := false
	node.Walk(func(pane workspace.Pane) {
		if !found {
			id, found = pane.ID, true
		}
	})
	return id
}

func withinRoot(root, path string) bool {
	rootAbs, rootErr := filepath.Abs(filepath.Clean(root))
	pathAbs, pathErr := filepath.Abs(filepath.Clean(path))
	if rootErr != nil || pathErr != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func validateDocumentPaths(state workspace.State) error {
	if len(state.Tabs) == 0 {
		return nil
	}
	if !filepath.IsAbs(state.VaultPath) {
		return fmt.Errorf("workspace: vault path must be absolute: %q", state.VaultPath)
	}
	for _, tab := range state.Tabs {
		if err := validateNodePaths(state.VaultPath, tab.Layout); err != nil {
			return err
		}
	}
	return nil
}

func validateNodePaths(root string, node workspace.LayoutNode) error {
	if pane, ok := node.Leaf(); ok {
		path := pane.Document.Path
		if !filepath.IsAbs(path) || !withinRoot(root, path) {
			return fmt.Errorf("workspace: document path %q is outside vault %q", path, root)
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("workspace: document %q is unavailable", path)
		}
		return nil
	}
	if !node.IsSplit() {
		return fmt.Errorf("%w: layout node must contain exactly one variant", workspace.ErrInvalidState)
	}
	if err := validateNodePaths(root, node.Split.First); err != nil {
		return err
	}
	return validateNodePaths(root, node.Split.Next)
}
