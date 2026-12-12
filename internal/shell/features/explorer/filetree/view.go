// Package filetree owns the file tree's transient presentation state and the
// value types its controller speaks. Discovery, filtering, filesystem
// operations, and drag/drop policy belong to the host.
package filetree

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type EntryKind uint8

const (
	File EntryKind = iota + 1
	Directory
)

// Entry is one already ordered and already visible tree row. ID is opaque to
// this package and should be stable while the row remains the same item.
type Entry struct {
	ID             string
	Label          string
	Detail         string
	Kind           EntryKind
	Depth          int
	CanSelect      bool
	CanExpand      bool
	CanOpen        bool
	CanDrag        bool
	CanDrop        bool
	DragIDs        []string
	ContextActions []Command
	Previewable    bool
	DropHint       bool
	Icon           *ui.SVG
	IconTint       s.Color
}

// Command describes an explorer menu or toolbar action. The host maps its
// typed ID back to an application use case.
type Command struct {
	ID      CommandID
	Label   string
	Icon    *ui.SVG
	Enabled bool
}

// RecentItem is a live workspace destination offered by the empty-state open
// menu. The host owns opening the path.
type RecentItem struct {
	Path  string
	Label string
	IsDir bool
}

// CommandID is an explorer-owned intent returned by a context menu. The host
// maps it to an application use case; it is not a filesystem operation.
type CommandID string

const (
	CommandCreateFile   CommandID = "create-file"
	CommandCreateFolder CommandID = "create-folder"
	CommandPaste        CommandID = "paste"
	CommandCollapse     CommandID = "collapse"
	CommandCopy         CommandID = "copy"
	CommandCut          CommandID = "cut"
	CommandChangeIcon   CommandID = "change-icon"
	CommandCopyRelative CommandID = "copy-relative"
	CommandCopyAbsolute CommandID = "copy-absolute"
	CommandRename       CommandID = "rename"
	CommandTrash        CommandID = "trash"
	CommandReveal       CommandID = "reveal"
	CommandOpenFile     CommandID = "open-file"
	CommandOpenFolder   CommandID = "open-folder"
)

type ActionKind uint8

const (
	SelectEntry ActionKind = iota + 1
	NavigateEntry
	SubmitEntry
	ToggleEntry
	OpenEntry
	OpenRecent
	InvokeCommand
	DropEntries
	InvokeContextCommand
	HoverEntry
	LeaveEntry
	StartDrag
	BeginNativeHandoff
	EndDrag
	DropNative
	ImportFiles
)

func cloneIDs(ids []string) []string {
	return append([]string(nil), ids...)
}
