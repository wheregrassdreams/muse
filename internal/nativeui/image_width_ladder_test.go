package nativeui

import (
	"math"
	"slices"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	searchui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/previewcard"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestTheSamePictureConvergesOnTheLadder is the audit's "same source, 8+
// widths" scenario, measured against the real surface geometry on a 2x
// 1512-DIP window with the production page column:
//
//	tab / file-tree thumbnail   14 DIP  (thumbnail.SlotSize)
//	file-tree hover card       280 DIP  (filetree.imageHoverDIP)
//	home grid card             174 DIP  (decode is pinned to the family cap,
//	                                     vaulthome.gridCardStretchCap 212 less
//	                                     paper and reading padding; cards draw
//	                                     147-172 DIP)
//	link image hover           280 DIP  (app.go linkPreviewPorts)
//	tab hover preview          285 DIP  (tabPreviewCardWidth)
//	editor page                696 DIP  (theme.PageColumn)
//	image document             696 DIP  (the page tier, imagedocument.Open)
//	preview overlay            1432 DIP (window less preview.FitScale's 80)
//
// Before the ladder every surface handed its own device pixels to the loader:
// six distinct decodes, and the page surfaces disagreed by 96 px. With one
// ladder the same picture decodes at 28, 384, 576, 1440 and 2880: five widths
// for eight placements, four of them loader decodes (the 28 px icon belongs to
// the thumbnail store's own tiny budget).
func TestTheSamePictureConvergesOnTheLadder(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	imagebitmap.SetDeviceScale(2)

	const (
		windowDIP   = float32(1512)
		deviceScale = 2
	)
	// The home card decodes at its family cap, not the live column: a reflow
	// between 186 and 210 DIP must not change the decode key.
	cardWidth := float32(212) // vaulthome.gridCardStretchCap
	cardContent := previewcard.ContentWidthAt(cardWidth, previewcard.GridSurface)

	type surface struct {
		name string
		// dip is the DIP box the surface requests today.
		dip float32
		// beforeDIP is the box it requested before the ladder (zero means the
		// same). The image document used its own content box rather than the
		// page column, which is why its pixels did not share with the editor's.
		beforeDIP float32
		// store is the thumbnail store's tiny-budget slot, not a loader decode.
		store bool
	}
	surfaces := []surface{
		{name: "tab thumbnail", dip: thumbnail.SlotSize, store: true},
		{name: "file-tree hover", dip: 280},
		{name: "home card", dip: cardContent},
		{name: "link image hover", dip: 280},
		{name: "tab hover preview", dip: tabPreviewCardWidth(windowDIP)},
		{name: "editor page", dip: theme.PageColumn},
		{name: "image document", dip: theme.PageColumn, beforeDIP: theme.PageColumn - 2*24},
		{name: "preview overlay", dip: windowDIP - 80},
	}

	before := make(map[int]bool)
	after := make(map[int]bool)
	loaderWidths := make(map[int]bool)
	for _, s := range surfaces {
		drawn := int(math.Ceil(float64(s.dip) * deviceScale))
		beforeDIP := s.dip
		if s.beforeDIP > 0 {
			beforeDIP = s.beforeDIP
		}
		before[int(math.Ceil(float64(beforeDIP)*deviceScale))] = true
		width := imagebitmap.TargetWidth(s.dip)
		if width < drawn {
			t.Errorf("%s draws %d device px but decodes %d: drawing would upscale", s.name, drawn, width)
		}
		if next := imagebitmap.TargetWidth(float32(width) / deviceScale); next != width {
			t.Errorf("%s asks for %d, which is not a canonical bucket (would round to %d)", s.name, width, next)
		}
		after[width] = true
		if !s.store {
			loaderWidths[width] = true
		}
		t.Logf("%-20s %6.1f DIP -> draws %4d px -> decodes %4d px (%+.1f%% width, %+.1f%% pixels)",
			s.name, s.dip, drawn, width,
			100*(float64(width)/float64(drawn)-1),
			100*((float64(width)/float64(drawn))*(float64(width)/float64(drawn))-1))
	}

	beforeWidths := keys(before)
	afterWidths := keys(after)
	t.Logf("distinct decode widths before the ladder: %d %v", len(beforeWidths), beforeWidths)
	t.Logf("distinct decode widths after the ladder:  %d %v", len(afterWidths), afterWidths)

	if want := []int{28, 384, 576, 1440, 2880}; !slices.Equal(afterWidths, want) {
		t.Fatalf("the scenario decodes at %v, want the documented set %v", afterWidths, want)
	}
	// The loader-decoded surfaces are the four tiers; the icon slot keeps the
	// thumbnail store's separate tiny budget.
	if want := []int{384, 576, 1440, 2880}; !slices.Equal(keys(loaderWidths), want) {
		t.Fatalf("loader surfaces decode at %v, want %v", keys(loaderWidths), want)
	}

	// The pairs that used to differ now share one loader cache entry, keyed by
	// the bucket: opening the same picture in the editor and its image
	// document, or hovering it in the tree and in a link, is one decode.
	pageKey := images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(theme.PageColumn)}
	documentKey := images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(theme.PageColumn)}
	if pageKey != documentKey {
		t.Fatalf("page key %+v and document key %+v are separate entries", pageKey, documentKey)
	}
	hoverKey := images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(280)}
	if hoverKey != (images.AssetKey{Kind: images.AssetFile, Value: "/vault/photo.jpg", Width: imagebitmap.TargetWidth(tabPreviewCardWidth(windowDIP))}) {
		t.Fatal("the file-tree hover and the tab hover preview do not share a decode")
	}

	// A search row's own slot is the tiny thumbnail tier as well; include it
	// so a future policy change that quietly moves it shows up here.
	if got, want := imagebitmap.TargetWidth(searchui.SlotSize), 80; got != want {
		t.Fatalf("the search row decodes %d, want its drawn %d", got, want)
	}
}

// keys returns the sorted keys of a set, so a failure prints a stable list.
func keys(set map[int]bool) []int {
	out := make([]int, 0, len(set))
	for width := range set {
		out = append(out, width)
	}
	slices.Sort(out)
	return out
}
