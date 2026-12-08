package nativeui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
)

func editorPlace(t *testing.T, a *App) noteeditor.Place {
	t.Helper()
	commands := a.noteEditor()
	if commands == nil || commands.PlaceCommands() == nil {
		t.Fatal("the editor has no place commands")
	}
	return commands.PlaceCommands().Place()
}

// waitEditorPlace pumps frames until the shown note reaches the wanted place.
// A restore that fires before layout never gets there, and a second restore
// that fights a later move shows up as a failure here.
func waitEditorPlace(t *testing.T, tt *ui.Tester, commands func() noteeditor.Commands, path string, want func(noteeditor.Place) bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last noteeditor.Place
	for time.Now().Before(deadline) {
		tt.Frame()
		current := commands()
		if current == nil || current.Snapshot().Path != path || current.PlaceCommands() == nil {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		last = current.PlaceCommands().Place()
		if want(last) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s never reached the wanted place (last = %+v)", path, last)
}
