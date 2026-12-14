package tabs

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// PeekViewModel is one frame of the card: what it shows, where, and how visible.
// Controller makes it from its lifecycle; a test can make one directly and
// render the card against a fake MainSample.
type PeekViewModel struct {
	Visible bool
	TabID   string
	Path    string
	Title   string
	Dark    bool

	// At is the card's box at rest, in window coordinates. With Pose, the
	// position comes from the animated values; At still carries the box's
	// size.
	At    ui.Rect
	Scale float32
	Alpha float32

	// Pose and Opacity are the card's paint-time motion. When set, the card
	// follows its spring without a rebuild; a ViewModel with neither draws the
	// static At, Scale and Alpha.
	Pose    *ui.AnimatedPose
	Opacity *ui.Animated

	// Sample is the page's captured frame. Nil or a nil canvas shows the
	// placeholder; Capture is called inside the page's draw, before it paints,
	// and must fill the sample on a miss.
	Sample  *MainSample
	Picture Picture
	Capture func(*ui.Painter)
}

// RenderPeek draws the card above the page: the dark mat, its hairline, the sheet
// inside, and the shadow. It swallows the pointer and the wheel without acting
// on them, so a move or a click over the card cannot reach the page
// underneath; the page snapshot ignores input, so nothing in it activates.
func RenderPeek(vm PeekViewModel) {
	if !vm.Visible || vm.At.W <= 0 || vm.At.H <= 0 {
		return
	}
	card := ui.Box().Key(KeyCard).Style(cardStyle(vm)...).
		OnPointer(func(ui.PointerEvent) {}).
		OnScroll(func(ui.ScrollEvent) bool { return true })
	card.Children(func() {
		innerW, innerH := InnerSize(vm.At.W)
		inner := ui.Box().Style(
			sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Radius(MainRadius),
			sty.Background(theme.Paper(vm.Dark)), sty.Overflow(sty.Clip),
		)
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			if vm.Picture.Path != "" {
				pictureContent(vm, innerW, innerH)
				return
			}
			mainContent(vm)
		})
	})
}

// cardStyle is the mount's style and the card's motion, shared by the page and
// picture cards.
func cardStyle(vm PeekViewModel) []sty.Attr {
	attrs := []sty.Attr{
		sty.Position(sty.Absolute),
		sty.Width(vm.At.W), sty.Height(vm.At.H),
		sty.Padding(MatInset), sty.Radius(MatRadius), sty.ZIndex(CardZIndex),
		sty.Background(mat),
		sty.BorderWidth(MatHairline), sty.BorderColor(matBorder(vm.Dark)),
		sty.Shadow(sty.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: sty.RGBA(0, 0, 0, 0.16)}),
		sty.Overflow(sty.Clip),
	}
	if vm.Pose != nil {
		// The animated pose is the whole placement: the element sits at the
		// origin and the spring moves it, at paint.
		attrs = append(attrs, sty.Left(0), sty.Top(0), ui.LivePose(*vm.Pose))
	} else {
		attrs = append(attrs, sty.Left(vm.At.X), sty.Top(vm.At.Y), sty.Scale(vm.Scale))
	}
	if vm.Opacity != nil {
		attrs = append(attrs, ui.LiveOpacity(vm.Opacity))
	} else {
		attrs = append(attrs, sty.Opacity(vm.Alpha))
	}
	return attrs
}

// mainContent draws the page's snapshot: one image on a hit, one page repaint
// on a miss. The capture happens here, in paint, and the bitmap below it shows
// the frame the capture just drew.
func mainContent(vm PeekViewModel) {
	ui.Box().Key(KeyPage).Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).IgnoreInput(true).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if vm.Capture != nil {
				vm.Capture(p)
			}
			if vm.Sample != nil && vm.Sample.Canvas != nil {
				w, h := vm.Sample.Canvas.Size()
				p.ImageRegion(vm.Sample.Canvas.Bitmap(),
					ui.Rect{W: float32(w), H: float32(h)},
					ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H},
					ui.ImageOptions{})
				return
			}
			drawPlaceholder(p, r, vm.Dark)
		})
}

// pictureContent draws an image tab's card as the page card's sibling: the
// same sheet inside the mat, but the sheet is the picture itself, centred and
// fitted, with its dimensions and format on the band below.
func pictureContent(vm PeekViewModel, innerW, innerH float32) {
	caption := vm.Picture.Caption()
	band := float32(0)
	if caption != "" {
		band = CaptionBand
	}
	viewH := max(innerH-band, 0)
	if bitmap := vm.Picture.Bitmap; bitmap != nil {
		bw, bh := ui.ImageSize(bitmap)
		if bw > 0 && bh > 0 {
			fit := min((innerW-2*PicturePad)/bw, (viewH-2*PicturePad)/bh)
			fit = max(fit, 0)
			ui.Box().Key(KeyPicture).Style(sty.Position(sty.Absolute), sty.Width(innerW), sty.Height(viewH)).
				Children(func() {
					ui.Row().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Center), sty.Justify(sty.Center)).Children(func() {
						ui.Image(bitmap).Key(KeyImage).Style(sty.Width(bw*fit), sty.Height(bh*fit))
					})
				})
		}
	}
	if caption != "" {
		ui.Box().Key(KeyCaption).Style(
			sty.Position(sty.Absolute), sty.Top(viewH), sty.Width(innerW), sty.Height(band),
			sty.Padding(0, 8), sty.Align(sty.Center), sty.Justify(sty.Center),
		).Children(func() {
			ui.Text(caption).Style(sty.FontSize(10.5), sty.FontWeight(500), sty.TextColor(theme.TextMuted(vm.Dark)), sty.SingleLine(true), sty.Ellipsis("…"))
		})
	}
}

// drawPlaceholder is the card's one frame without a page: the first line's
// worth of quiet bars on the page's own column, so the card still reads as a
// sheet while the snapshot is being painted.
func drawPlaceholder(p *ui.Painter, r ui.Rect, dark bool) {
	line := ui.Rect{X: r.X + r.W*0.08, Y: r.Y + r.H*0.10, W: r.W * 0.55, H: 7}
	if line.H < 1 {
		return
	}
	ink := theme.PaperBorder(dark).Alpha(0.55)
	p.Fill(line, ink, 3)
	line.Y += 16
	line.W = r.W * 0.72
	p.Fill(line, ink, 3)
	line.Y += 16
	line.W = r.W * 0.64
	p.Fill(line, ink, 3)
}
