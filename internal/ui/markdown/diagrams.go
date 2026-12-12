package markdown

import (
	"container/list"
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/mathvisual"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"image"
	"math"
	"strings"
	"sync"
	"time"
	"weak"
)

var piePalette = []string{
	"#4f7cff", "#2bb5a0", "#f0a43c", "#9b6cff",
	"#e5679b", "#6aa84f", "#5aa9e6", "#d97757",
}

func renderPie(chart *diagrams.PieChart) {
	c := ui.Current()
	t := c.Theme()
	ui.Box().Style(style.Width(style.Fill), style.Height(286)).Draw(func(p *ui.Painter, r ui.Rect) { drawPie(p, r, t, chart) })
}

func drawPie(p *ui.Painter, r ui.Rect, t *ui.Theme, chart *diagrams.PieChart) {
	titleH := float32(0)
	if chart.Title != "" {
		titleH = 26
		sp := ui.Span{Text: chart.Title, Style: style.Of(style.FontSize(13), style.TextColor(t.Text))}
		// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
		tw, _ := p.MeasureText(0, sp)
		p.RichText(r.X+(r.W-tw)/2, r.Y+8, 0, sp)
	}
	total := 0.0
	for _, s := range chart.Slices {
		total += s.Value
	}
	radius := float32(math.Min(92, float64((r.H-titleH-28)/2)))
	cx := r.X + radius + 44
	cy := r.Y + titleH + (r.H-titleH)/2
	start := float32(-math.Pi / 2)
	for i, s := range chart.Slices {
		sweep := float32(s.Value/total) * 2 * float32(math.Pi)
		path := ui.Path{}
		path.MoveTo(cx, cy)
		path.LineTo(cx+float32(math.Cos(float64(start)))*radius, cy+float32(math.Sin(float64(start)))*radius)
		steps := int(math.Ceil(float64(sweep) / (math.Pi / 30)))
		if steps < 1 {
			steps = 1
		}
		for j := 1; j <= steps; j++ {
			a := float64(start) + float64(sweep)*float64(j)/float64(steps)
			path.LineTo(cx+float32(math.Cos(a))*radius, cy+float32(math.Sin(a))*radius)
		}
		path.Close()
		color := style.Hex(piePalette[i%len(piePalette)])
		p.FillPath(&path, color)
		p.StrokePath(&path, 1.2, t.Background)
		start += sweep
	}

	lx := cx + radius + 52
	ly := r.Y + titleH + 18
	for i, s := range chart.Slices {
		if ly+22 > r.Y+r.H-8 {
			break
		}
		color := style.Hex(piePalette[i%len(piePalette)])
		p.Fill(ui.Rect{X: lx, Y: ly + 4, W: 10, H: 10}, color, 2)
		sp := ui.Span{Text: s.Label, Style: style.Of(style.FontSize(11.5), style.TextColor(t.Text))}
		p.RichText(lx+16, ly, 150, sp)
		pct := ui.Span{Text: fmt.Sprintf("%.0f%%", s.Value/total*100), Style: style.Of(style.FontSize(11), style.TextColor(t.TextMuted))}
		p.RichText(lx+180, ly, 60, pct)
		ly += 24
	}
}

func renderGantt(chart *diagrams.GanttChart) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Height(chart.Height()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(chart.Height())).Draw(func(p *ui.Painter, r ui.Rect) { drawGantt(p, r, t, chart) })
}

func drawGantt(p *ui.Painter, r ui.Rect, t *ui.Theme, g *diagrams.GanttChart) {
	y := r.Y + 12
	if g.Title != "" {
		sp := ui.Span{Text: g.Title, Style: style.Of(style.FontSize(13), style.FontWeight(650), style.TextColor(t.Text))}
		p.RichText(r.X+16, y, 0, sp)
		y += 24
	}
	labelW := float32(160)
	timelineX := r.X + labelW
	timelineW := r.W - labelW - 20
	if timelineW < 120 {
		timelineW = 120
	}
	days := float32(g.End.Sub(g.Start).Hours() / 24)
	if days <= 0 {
		days = 1
	}
	pxPerDay := timelineW / days

	for i, ticks := 0, 5; i <= ticks; i++ {
		x := timelineX + timelineW*float32(i)/float32(ticks)
		p.Line(x, y, x, y+float32(len(g.Rows))*26+4, 1, t.Border)
		label := g.Start.Add(time.Duration(float64(days) * float64(i) / float64(ticks) * float64(24*time.Hour))).Format("01-02")
		sp := ui.Span{Text: label, Style: style.Of(style.FontSize(9.5), style.TextColor(t.TextMuted))}
		p.RichText(x+3, y-16, 0, sp)
	}
	y += 8

	rowY := y
	for _, row := range g.Rows {
		if row.Task == nil {
			sp := ui.Span{Text: row.Section, Style: style.Of(style.FontSize(11), style.FontWeight(650), style.TextColor(t.Text))}
			p.RichText(r.X+16, rowY+5, labelW-24, sp)
			rowY += 26
			continue
		}
		task := row.Task
		sp := ui.Span{Text: task.Name, Style: style.Of(style.FontSize(10.5), style.TextColor(t.Text))}
		p.RichText(r.X+24, rowY+6, labelW-32, sp)
		offset := float32(task.Start.Sub(g.Start).Hours() / 24)
		x := timelineX + offset*pxPerDay
		w := float32(task.Duration.Hours()/24) * pxPerDay
		if task.Milestone {
			path := ui.Path{}
			path.MoveTo(x+5, rowY+5)
			path.LineTo(x+10, rowY+13)
			path.LineTo(x+5, rowY+21)
			path.LineTo(x, rowY+13)
			path.Close()
			p.FillPath(&path, t.TextMuted)
			rowY += 26
			continue
		}
		if w < 4 {
			w = 4
		}
		color := style.Hex(piePalette[0])
		if task.Done {
			color = style.Hex("#6aa84f")
		} else if task.Active {
			color = style.Hex("#4f7cff")
		} else if task.Critical {
			color = style.Hex("#e5679b")
		}
		p.Fill(ui.Rect{X: x, Y: rowY + 7, W: w, H: 12}, color, 3)
		rowY += 26
	}
}

// ParseSketchDiagram asks the backend-neutral diagrams subsystem to parse
// Mermaid and adapts its shape/label result to the MyGo painter.
func ParseSketchDiagram(code string, opts diagrams.Options) (Diagram, bool) {
	result, ok := diagrams.Parse(code, opts)
	if !ok {
		return Diagram{}, false
	}
	return DiagramFromResult(result), true
}

// DiagramFromResult adapts an immutable, backend-neutral diagram projection
// into MyGo drawing primitives. It defensively copies label storage so a
// surface cannot retain mutable parser or editor-owned slices.
func DiagramFromResult(result diagrams.Result) Diagram {
	result.Labels = append([]diagrams.Label(nil), result.Labels...)
	d := &sketchDiagram{result: result, drawn: map[int]*ui.Bitmap{}}
	return Diagram{width: func() float32 { return result.Width }, height: func() float32 { return result.Height }, draw: d.draw}
}

type sketchDiagram struct {
	result diagrams.Result
	mu     sync.Mutex
	drawn  map[int]*ui.Bitmap
}

func (d *sketchDiagram) draw(p *ui.Painter, r ui.Rect, t *ui.Theme) {
	w, h := d.result.Width, d.result.Height
	if w <= 0 || h <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	scale := min(r.W/w, r.H/h)
	if scale <= 0 {
		return
	}
	const density = 2.0
	x0 := r.X + (r.W-w*scale)/2
	y0 := r.Y + (r.H-h*scale)/2
	if bmp := d.shapeBitmap(int(w*scale*density+0.5), int(h*scale*density+0.5), scale*density); bmp != nil {
		p.Image(bmp, ui.Rect{X: x0, Y: y0, W: w * scale, H: h * scale}, ui.Contain)
	}
	for _, tx := range d.result.Labels {
		// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
		c := style.Color{R: tx.Color.R, G: tx.Color.G, B: tx.Color.B, A: tx.Color.A}
		if c == (style.Color{}) {
			c = t.Text
		}
		sp := ui.Span{Text: tx.Text, Style: style.Of(style.FontSize(tx.Size*scale), style.TextColor(c))}
		if tx.Bold {
			sp.Weight = 700
		}
		labelX := x0 + tx.X*scale
		// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
		textWidth, _ := p.MeasureText(0, sp)
		switch tx.Anchor {
		case 1:
			labelX -= textWidth / 2
		case 2:
			labelX -= textWidth
		}
		p.RichText(labelX, y0+tx.Y*scale-sp.Size*0.8, 0, sp)
	}
}

func (d *sketchDiagram) shapeBitmap(w, h int, scale float32) *ui.Bitmap {
	key := w<<16 | h
	d.mu.Lock()
	defer d.mu.Unlock()
	if bmp, ok := d.drawn[key]; ok {
		return bmp
	}
	c, err := canvas.ParseSVG(strings.NewReader(d.result.Shapes))
	if c == nil {
		return nil
	}
	_ = err // a part the rasterizer cannot read is still omitted gracefully
	img := rasterizer.Draw(c, canvas.DPMM(float64(scale)), canvas.DefaultColorSpace)
	if img == nil {
		return nil
	}
	bmp := ui.NewBitmap(img)
	if len(d.drawn) > 8 {
		d.drawn = map[int]*ui.Bitmap{}
	}
	d.drawn[key] = bmp
	return bmp
}

func renderSequence(graph *diagrams.SequenceDiagram) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Height(graph.Height()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(graph.Height())).Draw(func(p *ui.Painter, r ui.Rect) { drawSequence(p, r, t, graph) })
}

func drawSequence(p *ui.Painter, r ui.Rect, t *ui.Theme, graph *diagrams.SequenceDiagram) {
	positions := graph.Layout(r.W)
	byID := make(map[string]diagrams.SequencePosition, len(graph.Participants))
	top := r.Y + 12
	for i, part := range graph.Participants {
		pos := positions[i]
		pos.X += r.X
		byID[part.ID] = pos
		box := ui.Rect{X: pos.X - pos.Width/2, Y: top, W: pos.Width, H: 30}
		p.Fill(box, t.Surface, 6)
		p.Border(box, t.Border, 1, 6)
		sp := ui.Span{Text: part.Label, Style: style.Of(style.FontSize(12), style.TextColor(t.Text))}
		// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
		tw, th := p.MeasureText(box.W-12, sp)
		p.RichText(box.X+(box.W-tw)/2, box.Y+(box.H-th)/2, box.W-12, sp)
		for y := box.Y + box.H + 6; y < r.Y+r.H-12; y += 7 {
			p.Line(pos.X, y, pos.X, y+3, 1, t.Border)
		}
	}
	y := top + 54
	for _, event := range graph.Events {
		from, fromOK := byID[event.From]
		to, toOK := byID[event.To]
		if !fromOK || !toOK {
			continue
		}
		if event.Kind == diagrams.SequenceNote {
			x0, x1 := from.X, to.X
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			box := ui.Rect{X: x0 - 40, Y: y, W: x1 - x0 + 80, H: 28}
			p.Fill(box, t.Surface, 5)
			p.Border(box, t.Border, 1, 5)
			sp := ui.Span{Text: event.Text, Style: style.Of(style.FontSize(10.5), style.TextColor(t.Text))}
			tw, th := p.MeasureText(box.W-12, sp)
			p.RichText(box.X+(box.W-tw)/2, box.Y+(box.H-th)/2, box.W-12, sp)
			y += 34
			continue
		}
		drawSeqMessage(p, t, from.X, to.X, y, event.Text, event.Dashed)
		y += 42
	}
}
func drawSeqMessage(p *ui.Painter, t *ui.Theme, x1, x2, y float32, text string, dashed bool) {
	color := t.TextMuted
	if x1 == x2 {
		// Self message: a small loop.
		p.Line(x1, y, x1+24, y, 1.3, color)
		p.Line(x1+24, y, x1+24, y+10, 1.3, color)
		p.Line(x2+11, y+10, x2, y+10, 1.3, color)
		arrowRight(p, x2, y+10, color)
		sp := ui.Span{Text: text, Style: style.Of(style.FontSize(10.5), style.TextColor(t.Text))}
		p.RichText(x1+30, y-14, 0, sp)
		return
	}
	dir := float32(1)
	if x2 < x1 {
		dir = -1
	}
	if dashed {
		for x := x1; (dir > 0 && x < x2) || (dir < 0 && x > x2); x += dir * 8 {
			end := x + dir*4
			p.Line(x, y, end, y, 1.3, color)
		}
	} else {
		p.Line(x1, y, x2, y, 1.3, color)
	}
	if dir > 0 {
		arrowRight(p, x2, y, color)
	} else {
		arrowLeft(p, x2, y, color)
	}
	sp := ui.Span{Text: text, Style: style.Of(style.FontSize(10.5), style.TextColor(t.Text))}
	// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
	tw, _ := p.MeasureText(0, sp)
	p.RichText((x1+x2)/2-tw/2, y-15, 0, sp)
}

func arrowRight(p *ui.Painter, x, y float32, c style.Color) {
	p.Line(x, y, x-7, y-4, 1.3, c)
	p.Line(x, y, x-7, y+4, 1.3, c)
}

func arrowLeft(p *ui.Painter, x, y float32, c style.Color) {
	p.Line(x, y, x+7, y-4, 1.3, c)
	p.Line(x, y, x+7, y+4, 1.3, c)
}

// Diagram is a Mermaid diagram mdoc draws natively: flowcharts, sequence,
// state, pie, class and Gantt subsets.
type Diagram struct {
	width  func() float32
	height func() float32
	draw   func(p *ui.Painter, r ui.Rect, t *ui.Theme)
}

// Width returns the least width the diagram draws well at: drawn narrower,
// its nodes and labels spill out of the box.
func (d Diagram) Width() float32 { return d.width() }

// Height returns how tall the diagram is at a width.
func (d Diagram) Height(width float32) float32 { return d.height() }

// Draw paints the diagram in r, in the colors of t.
func (d Diagram) Draw(p *ui.Painter, r ui.Rect, t *ui.Theme) { d.draw(p, r, t) }

// ParseDiagramThemed reads a Mermaid diagram and draws it in the colors and
// the text widths of the page it is in. sketch draws every Mermaid kind pele
// draws; the older parsers here are the fallback for what it refuses.
func ParseDiagramThemed(code string, opts diagrams.Options) (Diagram, bool) {
	if opts.DefaultSection == "" {
		opts.DefaultSection = i18n.DiagramTask()
	}
	if opts.StartLabel == "" {
		opts.StartLabel = i18n.DiagramStart()
	}
	if opts.EndLabel == "" {
		opts.EndLabel = i18n.DiagramEnd()
	}
	if opts.Today.IsZero() {
		opts.Today = time.Now()
	}
	model, ok := diagrams.ParseModel(code, opts)
	if !ok {
		return Diagram{}, false
	}
	return DiagramFromModel(model), true
}

// ParseDiagram reads a Mermaid diagram, in the order the renderer tries
// its kinds, and reports false for one it cannot draw.
func ParseDiagram(code string) (Diagram, bool) {
	model, ok := diagrams.ParseFallbackModel(code, diagrams.Options{
		DefaultSection: i18n.DiagramTask(), StartLabel: i18n.DiagramStart(),
		EndLabel: i18n.DiagramEnd(), Today: time.Now(),
	})
	if !ok {
		return Diagram{}, false
	}
	return DiagramFromModel(model), true
}

// diagramFromCode parses a preview's Mermaid fence with the same order the
// editor's fallback parsers use, and adapts the model for drawing. It is the
// one parser path the preview and its height estimate share.
func diagramFromCode(code string) (Diagram, bool) {
	return ParseDiagram(code)
}

// renderDiagram draws a diagram at the metrics' scale, fitted into the
// content width and into whatever height the preview has left. The transform
// scales the whole drawing — nodes, labels and line work — so a diagram that
// is wider than a card keeps its proportions instead of spilling past the
// card's edge.
func renderDiagram(d Diagram, s rstyle) {
	c := ui.Current()
	nw, nh := d.Width(), d.Height(d.Width())
	if nw <= 0 || nh <= 0 {
		return
	}
	scale := float32(1)
	band := float32(0)
	if m := s.o.Preview; m != nil {
		scale = m.Scale
		fitted, ok := s.fitMedia(m.DiagramBand())
		if !ok {
			return
		}
		band = fitted
	}
	fitW := s.contentWidth()
	if fitW <= 0 {
		fitW = nw
	}
	fit := min(1, fitW/(nw*scale))
	if band > 0 {
		fit = min(fit, band/(nh*scale))
	}
	if fit <= 0 {
		return
	}
	final := scale * fit
	boxH := nh * final
	if m := s.o.Preview; m != nil && boxH < m.MinMedia() {
		return
	}
	t := c.Theme()
	// TODO(mygo 1.0): .Height(boxH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(boxH)).Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + max((r.W-nw*final)/2, 0)
		p.Transform(ui.Scaling(final, final).Around(x, r.Y), func() {
			d.Draw(p, ui.Rect{X: x, Y: r.Y, W: nw, H: nh}, t)
		})
	})
}

// DiagramFromModel creates a MyGo drawing adapter for an already parsed,
// backend-neutral diagram model. Layout dimensions remain owned by the model;
// this adapter only translates it into native drawing operations.
func DiagramFromModel(model diagrams.Model) Diagram {
	switch model.Kind {
	case diagrams.ModelSketch:
		return DiagramFromResult(model.Sketch)
	case diagrams.ModelGantt:
		chart := model.Gantt
		return Diagram{
			width:  chart.Width,
			height: func() float32 { return chart.Height() },
			draw:   func(p *ui.Painter, r ui.Rect, t *ui.Theme) { drawGantt(p, r, t, chart) },
		}
	case diagrams.ModelClass:
		g := adaptClassModel(model.Class)
		return Diagram{width: g.width, height: g.height, draw: g.draw}
	case diagrams.ModelPie:
		chart := model.Pie
		return Diagram{
			width:  func() float32 { return diagrams.PieWidth },
			height: func() float32 { return 286 },
			draw:   func(p *ui.Painter, r ui.Rect, t *ui.Theme) { drawPie(p, r, t, chart) },
		}
	case diagrams.ModelState:
		g := adaptStateModel(model.State)
		return Diagram{width: g.width, height: g.height, draw: g.draw}
	case diagrams.ModelSequence:
		graph := model.Sequence
		return Diagram{
			width:  graph.Width,
			height: func() float32 { return graph.Height() },
			draw:   func(p *ui.Painter, r ui.Rect, t *ui.Theme) { drawSequence(p, r, t, graph) },
		}
	case diagrams.ModelFlowchart:
		g := adaptFlowchart(model.Flowchart)
		return Diagram{width: g.width, height: g.height, draw: g.draw}
	}
	return Diagram{}
}

// mermaidGraph is the MyGo painter adapter for the backend-neutral flowchart
// model and its computed layout.
type mermaidGraph struct {
	model *diagrams.Flowchart
	dir   string
	nodes []*mermaidNode
	edges []mermaidEdge
	byID  map[string]*mermaidNode
}

type mermaidNode struct {
	id, label string
	level     int
	rect      ui.Rect
}

type mermaidEdge struct {
	from, to *mermaidNode
	label    string
	dashed   bool
}

func adaptFlowchart(model *diagrams.Flowchart) *mermaidGraph {
	graph := &mermaidGraph{model: model, dir: model.Direction, byID: make(map[string]*mermaidNode, len(model.Nodes))}
	for _, node := range model.Nodes {
		adapted := &mermaidNode{id: node.ID, label: node.Label, level: node.Level}
		graph.nodes = append(graph.nodes, adapted)
		graph.byID[node.ID] = adapted
	}
	for _, edge := range model.Edges {
		if edge.From < 0 || edge.From >= len(graph.nodes) || edge.To < 0 || edge.To >= len(graph.nodes) {
			continue
		}
		graph.edges = append(graph.edges, mermaidEdge{from: graph.nodes[edge.From], to: graph.nodes[edge.To], label: edge.Label, dashed: edge.Dashed})
	}
	return graph
}

func adaptFlowchartSource(source string) (*mermaidGraph, bool) {
	model, ok := diagrams.ParseFlowchart(source, diagrams.FlowchartOptions{StartLabel: i18n.DiagramStart()})
	if !ok {
		return nil, false
	}
	return adaptFlowchart(model), true
}

func (g *mermaidGraph) horizontal() bool {
	return g.model.Direction == "LR" || g.model.Direction == "RL"
}
func (g *mermaidGraph) width() float32  { return g.model.Width() }
func (g *mermaidGraph) height() float32 { return g.model.Height() }

func renderMermaid(g *mermaidGraph, _ rstyle) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Height(g.height()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(g.height())).Draw(func(p *ui.Painter, r ui.Rect) { g.draw(p, r, t) })
}

func (g *mermaidGraph) draw(p *ui.Painter, r ui.Rect, t *ui.Theme) {
	layout := g.model.Layout(r.W, r.H)
	for i, node := range g.nodes {
		if i >= len(layout) {
			continue
		}
		box := layout[i].Rect
		node.rect = ui.Rect{X: r.X + box.X, Y: r.Y + box.Y, W: box.W, H: box.H}
	}
	for _, edge := range g.edges {
		g.drawEdge(p, edge, t)
	}
	for _, node := range g.nodes {
		rect := node.rect
		p.Fill(rect, t.Surface, 7)
		p.Border(rect, t.Border, 1, 7)
		sp := ui.Span{Text: node.label, Style: style.Of(style.FontSize(12.5), style.TextColor(t.Text))}
		// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
		tw, th := p.MeasureText(rect.W-16, sp)
		p.RichText(rect.X+(rect.W-tw)/2, rect.Y+(rect.H-th)/2, rect.W-16, sp)
	}
}

func (g *mermaidGraph) drawEdge(p *ui.Painter, e mermaidEdge, t *ui.Theme) {
	a, b := e.from.rect, e.to.rect
	color := t.TextMuted
	// Back edges take a route outside the column so they do not overlap the
	// forward edge and its label.
	if g.horizontal() {
		back := (g.dir == "LR" && b.X < a.X) || (g.dir == "RL" && b.X > a.X)
		if back {
			x0 := a.X + a.W/2
			y0 := a.Y + a.H
			x2 := b.X + b.W/2
			y2 := b.Y + b.H
			mid := maxF(y0, y2) + 26
			p.Line(x0, y0, x0, mid, 1.4, color)
			p.Line(x0, mid, x2, mid, 1.4, color)
			p.Line(x2, mid, x2, y2, 1.4, color)
			p.Line(x2, y2, x2-4, y2+6, 1.4, color)
			p.Line(x2, y2, x2+4, y2+6, 1.4, color)
			if e.label != "" {
				sp := ui.Span{Text: e.label, Style: style.Of(style.FontSize(10.5), style.TextColor(t.TextMuted))}
				// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
				tw, _ := p.MeasureText(0, sp)
				p.RichText((x0+x2)/2-tw/2, mid+4, 0, sp)
			}
			return
		}
	} else {
		back := (g.dir == "TD" || g.dir == "TB") && b.Y < a.Y
		if back {
			x0 := a.X + a.W
			y0 := a.Y + a.H/2
			x2 := b.X + b.W
			y2 := b.Y + b.H/2
			mid := maxF(x0, x2) + 26
			p.Line(x0, y0, mid, y0, 1.4, color)
			p.Line(mid, y0, mid, y2, 1.4, color)
			p.Line(mid, y2, x2, y2, 1.4, color)
			p.Line(x2, y2, x2+6, y2-4, 1.4, color)
			p.Line(x2, y2, x2+6, y2+4, 1.4, color)
			if e.label != "" {
				sp := ui.Span{Text: e.label, Style: style.Of(style.FontSize(10.5), style.TextColor(t.TextMuted))}
				p.RichText(mid+4, (y0+y2)/2, 0, sp)
			}
			return
		}
	}

	var x1, y1, x2, y2 float32
	if g.horizontal() {
		if g.dir == "RL" {
			x1, y1, x2, y2 = a.X, a.Y+a.H/2, b.X+b.W, b.Y+b.H/2
		} else {
			x1, y1, x2, y2 = a.X+a.W, a.Y+a.H/2, b.X, b.Y+b.H/2
		}
	} else if g.dir == "BT" {
		x1, y1, x2, y2 = a.X+a.W/2, a.Y, b.X+b.W/2, b.Y+b.H
	} else {
		x1, y1, x2, y2 = a.X+a.W/2, a.Y+a.H, b.X+b.W/2, b.Y
	}
	// A top-down edge that has to move sideways goes across a bus between
	// the two ranks instead of cutting the diagonal: the bus is where the
	// label sits, and the label covers the line it rides.
	bus := g.busY(a, b)
	if bus > 0 && !g.horizontal() && x1 != x2 {
		p.Line(x1, y1, x1, bus, 1.4, color)
		p.Line(x1, bus, x2, bus, 1.4, color)
		p.Line(x2, bus, x2, y2, 1.4, color)
	} else {
		p.Line(x1, y1, x2, y2, 1.4, color)
	}
	// Arrowhead.
	if g.horizontal() {
		p.Line(x2, y2, x2-6, y2-4, 1.4, color)
		p.Line(x2, y2, x2-6, y2+4, 1.4, color)
	} else if g.dir == "BT" {
		p.Line(x2, y2, x2-4, y2-6, 1.4, color)
		p.Line(x2, y2, x2+4, y2-6, 1.4, color)
	} else {
		p.Line(x2, y2, x2-4, y2+6, 1.4, color)
		p.Line(x2, y2, x2+4, y2+6, 1.4, color)
	}
	if e.label != "" {
		sp := ui.Span{Text: e.label, Style: style.Of(style.FontSize(10.5), style.TextColor(t.TextMuted))}
		tw, th := p.MeasureText(0, sp)
		lx, ly := (x1+x2)/2-tw/2, (y1+y2)/2-th/2-4
		if bus > 0 && !g.horizontal() {
			// On the bus, past the corner: the plate covers the line.
			ly = bus - th/2
			if x2 > x1 {
				lx = x1 + (x2-x1)*0.5 - tw/2
			}
		}
		p.Fill(ui.Rect{X: lx - 3, Y: ly - 1, W: tw + 6, H: th + 2}, t.Background, 3)
		p.RichText(lx, ly, 0, sp)
	}
}

// busY returns the y of the line an edge crosses sideways at, for a graph
// that runs top-down: the middle of the room between the two ranks, or 0
// when the edge does not need one.
func (g *mermaidGraph) busY(a, b ui.Rect) float32 {
	if g.horizontal() {
		return 0
	}
	if g.dir == "BT" {
		return (a.Y - (b.Y + b.H)) / 2
	}
	if b.Y < a.Y {
		return 0 // a back edge has its own route
	}
	return a.Y + a.H + (b.Y-(a.Y+a.H))/2
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// MathVisual is a shared cached formula bitmap and its system-font fallback.
type MathVisual = mathvisual.Visual

func mathBitmap(expr string, size float64, dark bool, display bool) *ui.Bitmap {
	visual := mathvisual.Typeset(expr, size, dark, display, "")
	if visual == nil {
		return nil
	}
	return visual.Bitmap()
}

func mathRendered(expr string, size float64, dark bool, display bool, fontFamily string) *MathVisual {
	return mathvisual.Typeset(expr, size, dark, display, fontFamily)
}

func drawMathBlock(visual *MathVisual, s rstyle) {
	if visual == nil || visual.Bitmap() == nil {
		return
	}
	// A card typesets its formula at its own size and paints it at that size;
	// a page keeps the 1.4x the editor's display formulas have always had.
	draw := float32(1.4)
	if p := s.o.Preview; p != nil && p.MathDraw > 0 {
		draw = p.MathDraw
	}
	w, h := visual.Bitmap().Size()
	fw := float32(w) * 72 / texmath.MathDPI * draw
	fh := float32(h) * 72 / texmath.MathDPI * draw
	maxW := s.contentWidth()
	if fw > maxW {
		fh = fh * maxW / fw
		fw = maxW
	}
	// A preview gives display math a band derived from its type scale, so
	// the formula shrinks with the card and never runs past its edge. An
	// editor draws the formula at its natural size in a centered row.
	band := float32(0)
	if s.o.Preview != nil {
		band = s.o.Preview.MathBand()
		fit, ok := s.fitMedia(band)
		if !ok {
			return
		}
		band = fit
		if fh > band {
			fw = fw * band / fh
			fh = band
		}
	}
	row := ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center))
	if band > 0 {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		row = row.Height(band)
	} else {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		row = row.Padding(8, 0)
	}
	row.Children(func() {
		// TODO(mygo 1.0): .Size(fw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(fw), style.Height(fh)).Draw(func(p *ui.Painter, r ui.Rect) { visual.Draw(p, r) })
	})
}

// RenderMath exposes the math-font bitmap portion of a formula.
func RenderMath(expr string, size float64, dark bool) *ui.Bitmap {
	return mathBitmap(expr, size, dark, true)
}

// RenderMathVisual typesets a formula with the host text renderer's CJK font.
func RenderMathVisual(expr string, size float64, dark bool, display bool, fontFamily string) *MathVisual {
	return mathRendered(expr, size, dark, display, fontFamily)
}

// RenderMathBaseline returns the formula bitmap and its baseline in pixels.
func RenderMathBaseline(expr string, size float64, dark bool) (*ui.Bitmap, float32) {
	visual := mathRendered(expr, size, dark, false, "")
	if visual == nil {
		return nil, 0
	}
	return visual.Bitmap(), visual.Baseline()
}

// MissingImageMessage is the localized renderer label for a missing source.
func MissingImageMessage(src string) string {
	src = strings.TrimSpace(src)
	if len(src) >= len("data:") && strings.EqualFold(src[:len("data:")], "data:") {
		return i18n.DocumentMissingImage()
	}
	src = strings.ReplaceAll(src, "\\", "/")
	if src == "" {
		return i18n.DocumentMissingImage()
	}
	return i18n.DocumentMissingImageNamed(src)
}

// ResolveImageSource resolves a path relative to a document or vault root.
// Vault-rooted resolution requires the LocalFiles capability for confinement.
func ResolveImageSource(src, base, root string) string {
	return ResolveImageSourceWithLocalFilesAndLookup(src, base, root, nil, nil)
}

// ResolveImageSourceWithLookup adapts the native UI's vault lookup callback to
// the Markdown feature's renderer-neutral source resolver.
func ResolveImageSourceWithLookup(src, base, root string, lookup func(name string) string) string {
	return ResolveImageSourceWithLocalFilesAndLookup(src, base, root, nil, lookup)
}

// ResolveImageSourceWithLocalFilesAndLookup resolves a source using the
// platform-provided file capability and an optional catalog attachment lookup.
func ResolveImageSourceWithLocalFilesAndLookup(src, base, root string, files images.LocalFiles, lookup func(name string) string) string {
	return images.ResolveSource(src, images.SourceOptions{BaseDir: base, Root: root, Lookup: lookup, LocalFiles: files})
}

// ImageAsset adapts a feature-owned neutral image Asset to MyGo's Bitmap.
// The image pipeline, source cache, decode budget, and GIF clock live in
// muse/markdown/images; this type only owns the renderer bitmap handle.
type ImageAsset struct {
	core *images.Asset
	// bitmap and version are the renderer bitmap last returned for core and
	// the frame it shows. The shared imagebitmap cache owns its lifetime; the
	// fields let this adapter adopt a bitmap that outlived an eviction instead
	// of building a second one.
	bitmap  *ui.Bitmap
	version uint64
}

const maxImageAssetAdapters = 1024

type imageAssetAdapterRef struct {
	asset   weak.Pointer[images.Asset]
	wrapper weak.Pointer[ImageAsset]
}

var imageAssetAdapters = struct {
	mu      sync.Mutex
	entries map[weak.Pointer[images.Asset]]*list.Element
	lru     list.List
}{entries: make(map[weak.Pointer[images.Asset]]*list.Element)}

func wrapImageAsset(asset *images.Asset) *ImageAsset {
	if asset == nil {
		return nil
	}
	key := weak.Make(asset)
	imageAssetAdapters.mu.Lock()
	if e := imageAssetAdapters.entries[key]; e != nil {
		imageAssetAdapters.lru.MoveToFront(e)
		ref := e.Value.(*imageAssetAdapterRef)
		if wrapper := ref.wrapper.Value(); wrapper != nil && wrapper.core == asset {
			imageAssetAdapters.mu.Unlock()
			return wrapper
		}
		imageAssetAdapters.lru.Remove(e)
		delete(imageAssetAdapters.entries, key)
	}
	wrapper := &ImageAsset{core: asset}
	e := imageAssetAdapters.lru.PushFront(&imageAssetAdapterRef{asset: key, wrapper: weak.Make(wrapper)})
	imageAssetAdapters.entries[key] = e
	if imageAssetAdapters.lru.Len() > maxImageAssetAdapters {
		old := imageAssetAdapters.lru.Back()
		imageAssetAdapters.lru.Remove(old)
		delete(imageAssetAdapters.entries, old.Value.(*imageAssetAdapterRef).asset)
	}
	imageAssetAdapters.mu.Unlock()
	return wrapper
}

// LoadImageAsset returns a stable UI adapter. Source reads and decode are
// asynchronous, with renderer-neutral pixels managed by markdown/images.
func LoadImageAsset(src, baseDir string, onLoad func()) *ImageAsset {
	return LoadImageAssetWithCacheStore(src, baseDir, nil, onLoad)
}

// LoadImageAssetWithCacheStore loads a source using the application's remote
// byte cache store when it is remote.
func LoadImageAssetWithCacheStore(src, baseDir string, store images.CacheStore, onLoad func()) *ImageAsset {
	return LoadImageAssetWithSizeAndCacheStore(src, baseDir, store, nil, onLoad)
}

// LoadImageAssetWithSize calls onSize after intrinsic dimensions are known
// and before pixel decoding finishes.
func LoadImageAssetWithSize(src, baseDir string, onSize, onLoad func()) *ImageAsset {
	return LoadImageAssetWithSizeAndCacheStore(src, baseDir, nil, onSize, onLoad)
}

// LoadImageAssetWithSizeAndCacheStore combines intrinsic-size and completion
// callbacks with an optional application supplied remote cache store.
func LoadImageAssetWithSizeAndCacheStore(src, baseDir string, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return LoadImageAssetWithLocalFiles(src, baseDir, nil, store, onSize, onLoad)
}

// LoadImageAssetWithLocalFiles loads through the supplied consumer-owned local
// file capability while keeping remote byte caching and decode in markdown/images.
// It keeps animation: the editor page and the full-window overlay are players.
func LoadImageAssetWithLocalFiles(src, baseDir string, files images.LocalFiles, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return loadImageAsset(src, baseDir, files, store, 0, false, onSize, onLoad)
}

// LoadImageAssetForDisplay is LoadImageAssetWithLocalFiles for a still picture
// a preview draws at width device pixels: the decoded plane is reduced to that
// width on the way out, and the shared cache keys it by that width, so a card
// and the same picture at page size do not evict each other. The surface only
// ever asks for one frame, so an animated GIF's remaining frames are not
// decoded or retained (13.4 MB -> 18.8 KB for one eight-frame 800x600 GIF).
func LoadImageAssetForDisplay(src, baseDir string, width int, files images.LocalFiles, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return loadImageAsset(src, baseDir, files, store, width, true, onSize, onLoad)
}

// LoadImageAssetForDisplayAnimated is LoadImageAssetForDisplay for a surface
// that plays an animation, such as the full-window image preview. The decoded
// plane is still reduced to width.
func LoadImageAssetForDisplayAnimated(src, baseDir string, width int, files images.LocalFiles, store images.CacheStore, onSize, onLoad func()) *ImageAsset {
	return loadImageAsset(src, baseDir, files, store, width, false, onSize, onLoad)
}

func loadImageAsset(src, baseDir string, files images.LocalFiles, store images.CacheStore, width int, stillOnly bool, onSize, onLoad func()) *ImageAsset {
	asset := images.Load(src, images.LoadOptions{
		Source:      images.SourceOptions{BaseDir: baseDir, LocalFiles: files},
		Store:       store,
		TargetWidth: width,
		StillOnly:   stillOnly,
	}, onSize, onLoad)
	return wrapImageAsset(asset)
}

// Bitmap returns the adapter bitmap for the current neutral frame, if loaded.
// It is the shared bitmap for the feature Asset, so every surface drawing the
// same picture shares one texture.
func (a *ImageAsset) Bitmap() *ui.Bitmap {
	if a == nil || a.core == nil {
		return nil
	}
	a.bitmap, a.version = imagebitmap.Bitmap(a.core, a.bitmap, a.version)
	return a.bitmap
}

// BitmapStill returns the one frame a still surface shows. It publishes a
// picture's first frame when nothing has yet, but never advances an animation:
// a card, a thumbnail or a tab preview is a photograph of a note.
func (a *ImageAsset) BitmapStill() *ui.Bitmap {
	if a == nil || a.core == nil {
		return nil
	}
	a.bitmap, a.version = imagebitmap.Still(a.core, a.bitmap, a.version)
	return a.bitmap
}

// Loaded reports whether loading and decode completed.
func (a *ImageAsset) Loaded() bool { return a != nil && a.core != nil && a.core.Loaded() }

// Failed reports whether source loading or decoding completed with an error.
func (a *ImageAsset) Failed() bool { return a == nil || a.core == nil || a.core.Failed() }

// TooLarge reports whether the failure was the decode budget refusing the
// source, so a surface can say the picture is too large instead of naming it
// missing. A nil asset (a path that did not resolve) is not too large.
func (a *ImageAsset) TooLarge() bool { return a != nil && a.core != nil && a.core.TooLarge() }

// IntrinsicSize reports source dimensions once header inspection completes.
func (a *ImageAsset) IntrinsicSize() (image.Point, bool) {
	if a == nil || a.core == nil {
		return image.Point{}, false
	}
	return a.core.IntrinsicSize()
}

// ApproxPixelBytes estimates feature-owned pixels; MyGo's Bitmap shares the
// feature RGBA backing store, so the adapter adds no second pixel plane.
func (a *ImageAsset) ApproxPixelBytes() int64 {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.ApproxPixelBytes()
}

// Advance moves the neutral asset to the frame appropriate for now and syncs
// the MyGo bitmap on the caller's UI thread.
func (a *ImageAsset) Advance(now time.Time) (time.Duration, bool) {
	if a == nil || a.core == nil {
		return 0, false
	}
	next, changed := a.core.Advance(now)
	a.bitmap, a.version = imagebitmap.Bitmap(a.core, a.bitmap, a.version)
	return next, changed
}

func (a *ImageAsset) frameIndex() int {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.FrameIndex()
}
func (a *ImageAsset) frameCount() int {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.FrameCount()
}
func (a *ImageAsset) currentFrame() image.Image {
	if a == nil || a.core == nil {
		return nil
	}
	return a.core.CurrentFrame()
}
func (a *ImageAsset) frameDelay(index int) time.Duration {
	if a == nil || a.core == nil {
		return 0
	}
	return a.core.FrameDelay(index)
}
func (a *ImageAsset) gifFrameReady(index int) bool {
	if a == nil || a.core == nil {
		return false
	}
	return a.core.FrameReady(index)
}

// ImageAssetCacheStats reports the single feature-owned decoded LRU.
func ImageAssetCacheStats() (int, int64) { return images.CacheStats() }

// ImageDecodeQueueStats reports the feature-owned bounded decode and frame jobs.
func ImageDecodeQueueStats() (int, int) { return images.QueueStats() }
