package types

import (
	"reflect"
	"testing"

	inline "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
)

// TestImageExtensionsMirrorTheEngineList pins the document registry's copy of
// the drawable image extensions to the rendering engine's list. The copy exists
// so document production code does not import the engine; this test is the
// only engine import and fails on any drift in contents or order.
func TestImageExtensionsMirrorTheEngineList(t *testing.T) {
	want := inline.ImageExtensions()
	if got := ImageExtensions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("ImageExtensions() = %v, want the engine list %v", got, want)
	}
}
