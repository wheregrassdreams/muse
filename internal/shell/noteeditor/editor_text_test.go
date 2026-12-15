package noteeditor

import (
	"testing"

	"github.com/wheregrassdreams/tarn/i18n"
)

func TestEditorTextProviderUsesShellI18nCatalog(t *testing.T) {
	tx := EditorTextProvider()
	if got, want := tx.CommonCopyAction(), i18n.CommonCopyAction(); got != want {
		t.Fatalf("CommonCopyAction = %q, want i18n %q", got, want)
	}
	if got, want := tx.DocumentLabel(), i18n.DocumentLabel(); got != want {
		t.Fatalf("DocumentLabel = %q, want i18n %q", got, want)
	}
	if got, want := tx.EditorTableCellAlignment(2, 3), i18n.EditorTableCellAlignment(2, 3); got != want {
		t.Fatalf("EditorTableCellAlignment = %q, want i18n %q", got, want)
	}
	if got, want := tx.EditorLinkSuggestionCreate("note"), i18n.EditorLinkSuggestionCreate("note"); got != want {
		t.Fatalf("EditorLinkSuggestionCreate = %q, want i18n %q", got, want)
	}
}
