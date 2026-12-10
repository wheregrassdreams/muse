package render

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestContentClipInsetsByTheBorderAndDropsTheSameRadius(t *testing.T) {
	for _, c := range []struct {
		name       string
		box        ui.Rect
		radius     float32
		border     float32
		want       ui.Rect
		wantRadius float32
	}{
		{
			name: "panel without a border keeps its box and radius",
			box:  ui.Rect{X: 10, Y: 20, W: 300, H: 80}, radius: 6,
			want: ui.Rect{X: 10, Y: 20, W: 300, H: 80}, wantRadius: 6,
		},
		{
			name: "a one DIP border insets the box and the radius",
			box:  ui.Rect{X: 10, Y: 20, W: 300, H: 80}, radius: 4, border: 1,
			want: ui.Rect{X: 11, Y: 21, W: 298, H: 78}, wantRadius: 3,
		},
		{
			name: "a border wider than the radius does not go negative",
			box:  ui.Rect{X: 0, Y: 0, W: 100, H: 40}, radius: 2, border: 3,
			want: ui.Rect{X: 3, Y: 3, W: 94, H: 34}, wantRadius: 0,
		},
		{
			name: "a border wider than half the box leaves no clip",
			box:  ui.Rect{X: 0, Y: 0, W: 4, H: 10}, radius: 2, border: 3,
			want: ui.Rect{}, wantRadius: 0,
		},
		{
			name: "a negative border is no border",
			box:  ui.Rect{X: 1, Y: 2, W: 30, H: 40}, radius: 5, border: -2,
			want: ui.Rect{X: 1, Y: 2, W: 30, H: 40}, wantRadius: 5,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, gotRadius := ContentClip(c.box, c.radius, c.border)
			if got != c.want || gotRadius != c.wantRadius {
				t.Fatalf("ContentClip(%+v, %v, %v) = %+v, %v; want %+v, %v", c.box, c.radius, c.border, got, gotRadius, c.want, c.wantRadius)
			}
		})
	}
}
