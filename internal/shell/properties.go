package shell

import (
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"

	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

func (a *App) routePropertyWorkflow(request propertypanel.WorkflowRequest) error {
	if a == nil {
		return propertypanel.ErrUnavailable
	}
	switch request.Kind {
	case propertypanel.SetValue, propertypanel.AddValue, propertypanel.DeleteValue, propertypanel.ReplaceSource:
		// The reconcile route: the panel edits the document it sits beside,
		// so the mutation pins to that document's own editing session and
		// rides its undo stack. Untitled documents have no path to resolve;
		// they keep the focused-editor route below, which reaches the same
		// session's editor directly.
		if session, ok := a.activeSessionMetadataSource(); ok {
			properties := a.noteProperties()
			switch request.Kind {
			case propertypanel.SetValue:
				return properties.SetPropertyIn(session, request.FieldKey, request.Value)
			case propertypanel.AddValue:
				return properties.AddPropertyIn(session, request.Add.Key, request.Add.Value, appPropertyValueKind(request.Add.Kind))
			case propertypanel.DeleteValue:
				return properties.DeletePropertyIn(session, request.FieldKey)
			}
		}
		if a.noteEditor() == nil {
			return propertypanel.ErrUnavailable
		}
		metadata := document.NewMetadataEditor(a.noteEditor())
		switch request.Kind {
		case propertypanel.SetValue:
			return metadata.SetProperty(request.FieldKey, request.Value)
		case propertypanel.AddValue:
			return metadata.AddProperty(request.Add.Key, request.Add.Value, appPropertyValueKind(request.Add.Kind))
		case propertypanel.DeleteValue:
			return metadata.DeleteProperty(request.FieldKey)
		default:
			// ReplaceYAML stays on the focused editor: a whole-source
			// replacement has no meaning for a note nobody has open.
			return metadata.ReplaceYAML(request.Value)
		}
	case propertypanel.NavigateBacklink:
		a.navigateIndexed(request.Backlink.Path, request.Backlink.Offset)
	case propertypanel.NavigateBacklinks:
		a.openLinks()
	case propertypanel.OpenInspector:
		a.features.properties.Open()
	case propertypanel.OpenMigration:
		if a.dialogs.migrationHost != nil {
			a.dialogs.migrationHost.OpenPreview()
		}
	}
	return nil
}

func (a *App) currentBacklinkSources() []vaultlinks.BacklinkSource {
	path := a.documentPath()
	if a.imageDocumentOpen() && a.imageDocumentPath() != "" {
		path = a.imageDocumentPath()
	}
	return a.backlinkSourcesFor(path)
}

// backlinkSourcesFor answers for one path, not for whichever document happens
// to be focused: a background picture pane draws its own metadata line while
// a note is active, and it must not borrow the note's links.
func (a *App) backlinkSourcesFor(path string) []vaultlinks.BacklinkSource {
	if a == nil || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready || path == "" {
		return nil
	}
	return a.workspace.vault.BacklinkSourcesForDocument(path)
}

func appPropertyValueKind(kind doctypes.PropertyKind) document.PropertyValueKind {
	switch kind {
	case doctypes.KindList:
		return document.PropertyList
	case doctypes.KindCheckbox:
		return document.PropertyBoolean
	case doctypes.KindNumber:
		return document.PropertyNumber
	case doctypes.KindDate:
		return document.PropertyDate
	case doctypes.KindUnknown:
		return document.PropertyStructure
	case doctypes.KindSelect:
		// A select still writes through the existing text path this round; the
		// frontmatter layer has no select representation yet.
		return document.PropertyText
	default:
		return document.PropertyText
	}
}
