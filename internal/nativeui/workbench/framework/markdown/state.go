package markdown

import (
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// adaptStateDiagram attaches the backend-neutral state graph to the native
// flowchart drawing/layout adapter.
func adaptStateDiagram(source string) (*mermaidGraph, bool) {
	model, ok := diagrams.ParseState(source, diagrams.StateOptions{StartLabel: i18n.DiagramStart(), EndLabel: i18n.DiagramEnd()})
	if !ok {
		return nil, false
	}
	return adaptStateModel(model), true
}

func adaptStateModel(model *diagrams.StateDiagram) *mermaidGraph {
	return adaptFlowchart(model.Flowchart())
}
