# The media page: one page framework, a registered Media type

**Status:** implemented, 2026-12-06 · branch `lab/media-page` · base `db8178cb`
(`lab/inset-scale`) · commits `2c83526a` (plan) → `c1f4c0b2` → `b702ac2b` →
`7842b1ce` → `f52e8e60` → `3b622de4` → `9fbc60d7` → `cf195962`.

The proposal, in one sentence: a picture is a note that only has a picture, so
the page answers *what is this document* and the preview overlay answers *I
want to look at this closely*. This document fixes the product model first and
the code second. The implementation follows it in the commit order in §5.

## 2026-12-13 addendum: the picture body moves into the note editor page

**This supersedes the `imagedocument`/`imagepage` *page package* described
below; it does not change the product model or the `Media` type.**

The picture no longer gets its own page package. Its body — the fitted bitmap,
click-to-open-preview, the decode-failure text, the context Copy action and the
read-only media projection — is absorbed into the note editor's page surface as
its **media body** (`internal/shell/editor/surface`, `media.go` and
`media_view.go`). The page frame, the document header, the metadata line and the
open/restore/close lifecycle come from the note editor page, which already owned
them; `internal/shell/features/imagepage` is deleted. There is now one
implementation of a document page instead of two that had to be kept in step.

What still holds from this plan:

- **One page framework, a registered `Media` type.** `Media` stays a registered
  type and `Type.Surface` still decides which surface opens a document — that
  decision lands on the note editor's media body instead of a second page
  package. §2's frame primitives are what the note editor page already mounts.
- **The lightbox stays separate.** Zoom, pan, fit and fullscreen still live in
  the overlay (§3), now the image kind of the merged
  `internal/shell/features/viewer` package; the page keeps one action on the
  picture: click to open the viewer.
- **The media projection, its read-only rows and the metadata line** (§4) move
  with the body unchanged, as do the chrome-parity assertions against the note
  page's frame.

Read `imagedocument`/`imagepage` below as "the note editor's media body", and
§5 step 4 ("the picture page is the media page") as "the picture body is the
media body".

---

## 1. The type

### Where types live

`native/document/types` is already the plugin seam. A `Type` says which files
the app can open, which parser they use and whether they are editable
(`native/document/types/registry.go`). The composition root is supposed to bind
a type to a surface, but today it does the opposite: `openWorkspacePane`
branches on an ad-hoc path predicate, `doctypes.IsImagePath(request.Path)`
(`native/nativeui/app.go:846`). The picture is therefore not a registered
document type; it is a special case in the pane opener. That is the model gap
this work closes.

### What a type carries

`Type` gains four fields beside `ID`, `Name`, `Extensions`, `Parser` and
`Editable`:

| field | meaning | `Note` | `Media` |
| --- | --- | --- | --- |
| `Surface` | which document surface the composition root opens | `NoteSurface` | `MediaSurface` |
| `Icon` | the registered mark the type wears (tab, picker, header) | `wiki-note` | `wiki-image` |
| `Previewable` | the type has a close-look overlay | false | true |
| `Embeddable` | a note can link or embed it | true | true |
| `Editable` | written back through a text editor | true | **false** |
| `Parser` | parser selected by the composition root | Markdown / text | **empty** |

`Media` is registered for the engine's own image set,
`inlineblock.ImageExtensions()` (PNG, JPEG, GIF, WebP, BMP, SVG, TIFF, ICO,
AVIF, HEIC, HEIF). Its `Name` is `Media`. The registry stops returning “not
openable” for an image extension: `Lookup(".png")` now returns the Media type,
`Resolve("logo.png")` succeeds with an empty parser, and `IsMediaPath` is the
type-level predicate. `IsMarkdownPath` and `IsEditablePath` stay false, so every
text consumer keeps its old answer. `IsImagePath` stays as the engine
classification (what the renderer draws and what a drop embeds); the two are
deliberately not merged: an engine can draw a picture the document layer has not
registered yet.

The app switches its surface decision to the type:

```go
if request.Path != "" {
    if t := doctypes.TypeOfPath(request.Path); t != nil && t.Surface == doctypes.MediaSurface {
        return a.openImagePane(request)
    }
}
```

Everything else that asks “is this an image?” keeps `IsImagePath`: the tree,
search rows, thumbnails, links and the drop writers are about pixels, not about
document types.

### Why `Media`, not `Image`

`Image` names the first surface, not the type. Video and audio will want the
same page (a title, facts, the content, a preview overlay) and the same
registry row. Choosing `Image` now would force a second rename through the
registry ID, the tab model, the properties projection and every test. `Media`
is the durable category; `Image` remains the name of the current surface
(`imagedocument`) and of the engine predicate.

A `Media` type must not reopen the questions the image-tab work closed:
tab restore, the thumbnail, the recent list and “note-only commands are absent”
all keep operating on the path/engine predicate, not on the new type ID.

---

## 2. The page framework

### What a note page and a picture page already share

- **The page card.** The window shell draws it: `appearance.DressCard`, a 12
  DIP radius, the 1 DIP `PaperBorder`, both shadows and the clip
  (`workbench/framework/shell/app_layout.go:renderCanvas`). Neither feature
  owns the card.
- **The chrome band.** `theme.ChromeBand` is 44 DIP. The document header is the
  same component in both pages (`noteeditor.RenderHeader`), with 28/r7 controls
  on the `theme.ChromeInset` grid.
- **The page top.** `App.pageTopInset` is the one number both pages read. On a
  note it becomes the editor's `TopInset`; on a picture it is passed through
  `imagedocument.Options.PageTopInset`.
- **The page column.** `theme.PageColumn` 696 and `theme.PageGutter` 40. A
  note's title, body and metadata row all sit on this column; a picture's
  metadata line already does (`renderPageChrome`).
- **The metadata line.** `properties.RenderMetadataLine` is the one component.
  A note mounts it through `Host.RenderSummary`; a picture mounts it directly
  with only `DocumentType` and `BacklinkCount` set. Its row is 24 DIP and its
  text is the note's 13 DIP quiet ink.
- **The properties sheet.** The window shell places it, gives it the 8 DIP pane
  seam and the 12 DIP card radius (`shell/app_layout.go:renderInspector`). The
  properties feature draws the card, the 44 DIP header, the 32 DIP rows and the
  eyebrow sections.

### What is genuinely different

| fact | note page | picture page |
| --- | --- | --- |
| content | a virtualized, scrolled text surface owned by the editor | one fitted bitmap |
| scroll | the metadata line scrolls with the page | the line is fixed at the page top |
| page background | `theme.Paper` (shell card / flat canvas) | `t.Background` today — wrong paper |
| row presence | a metadata row exists only if the note has a type, backlinks or summary fields | the type and its backlinks always exist |
| page-owned actions | none | zoom, pan, fit, fullscreen (moving out) |
| title | the document's first heading | none: the picture is the content |

### The smallest shared abstraction

A new package `native/nativeui/workbench/framework/pageshell`:

```go
type Frame struct {
    TopInset     float32 // App.pageTopInset
    HeaderHeight float32 // the band an in-flow header spends
    HeaderFloats bool
}

func (f Frame) PageTop() float32
func (f Frame) ContentTop(hasMetadata bool) float32

type Slots struct {
    Chrome   func() // the header, in flow or floating
    Metadata func() // the shared metadata row component
    Content  func() // the page's body
    Sheet    func() // reserved; see below
}

func Render(c *ui.Context, frame Frame, slots Slots)
func MetadataRow(c *ui.Context, column, gutter float32, render func())
```

`Render` owns exactly the things two pages must agree on:

1. the page background is `theme.Paper`;
2. the chrome slot runs first (so an in-flow header is part of the page);
3. the content starts at `PageTop + MetadataRowHeight + 12`, less the header
   band only when the header is in flow — the same arithmetic the note's
   `padTop` does with `TopInset + headerH + metadataToTitle`;
4. the metadata row is pinned at `PageTop`, on the centred page column, on top
   of the content — which is what the picture page already does and what keeps
   the note's line fixed under the chrome;
5. the `Sheet` slot exists but is **not** drawn by the page shell. The window
   shell mounts the right-hand sheet for both document kinds, because it owns
   the seam, the page's trailing inset, the pane animation and
   `inspectorTopInset`. A page-owned sheet would create a second seam and a
   second “where does the pane start” arithmetic, which is precisely the
   divergence `docs/inspector-visual.md` §8.6 records.

The note page does not mount `Render`: its content slot is the editor's scroll
view, which owns its scroll offset, first-frame layout, caret anchoring and
chunk virtualisation. Forcing it through a generic content box would duplicate
scroll state and undo the first-frame stability work
(`note_page_frame_stability_test.go`, `page_rhythm_test.go`). It mounts the same
**frame primitives** instead: `pageshell.MetadataRow` for the row and
`PageTop/ContentTop` for the top arithmetic. The picture page mounts `Render`
because it has no scroll owner of its own. That is the smallest set of shared
facts that makes the two pages measure the same.

What will **not** be abstracted, and why:

- **the content itself** — scroll, layout and selection belong to the note
  editor. A “content framework” that could host both would either give the
  picture a scroll it does not need or take scroll ownership away from the
  editor.
- **the header renderer** — the note's header is a shell overlay
  (`view.go:renderEditorHeaderOverlay`); the picture page has no editor, so it
  draws the same `RenderHeader` itself. The component is shared; the placement
  mechanism is not, and should not be.
- **the page card and the sheet placement** — the window shell already owns
  both. Copying either into a feature is how the two cards drifted apart before.
- **the title** — only a note has one. A “title slot” for a picture would be an
  empty row that has to reserve air.

---

## 3. What leaves the page

These leave `imagedocument` and live only in the preview overlay:

| fact | where it is today | where it goes |
| --- | --- | --- |
| wheel / trackpad zoom and pan | `Render` `HandleInput` on the page canvas | `imagepreview.Render` input handler (already there) |
| pointer drag to pan | `BeginDrag/PanBy/EndDrag` in the page state | `imagepreview.state.Apply` (already there) |
| zoom out / zoom in / readout | `renderPageChrome` right-hand row | overlay toolbar |
| fit to window | page `controlButton` | overlay toolbar |
| fullscreen | page `controlButton` | already the overlay itself; the header's fullscreen action opens it |
| zoom limits / disabled ink | page `controlInk` | overlay toolbar's disabled states |
| page `ZoomBy/PanBy/BeginDrag/EndDrag/ResetView` actions and `viewport.Transform` | `imagedocument.Action`, `state.transform` | removed from `imagedocument` |

The page keeps **one** action on the picture: a click opens the overlay. The
path already exists: the page's fullscreen control and the document header's
image-preview control both call `App.openImagePreview` through `OnFullscreen`,
and `imageDocumentPath` already resolves the live picture. The click becomes
`OnOpenPreview` on the fitted image element; the header's preview control keeps
working. The context-menu Copy action and the decode-failure text stay on the
page; the picture is still the document's content.

The overlay's own controls become the family C rank while the controls move
there: 28 DIP square, 7 DIP radius, 16 DIP registered mark, quiet white ink on
the near-black backdrop, a 2 DIP gap, the same 40 DIP tabular readout and
disabled zoom limits. This is small because the overlay already owns all the
state and actions; only its toolbar drawing changes.

---

## 4. Properties for a picture

### Which fields

| field | source | row |
| --- | --- | --- |
| File name | `filepath.Base(path)` | text |
| Dimensions | `images.IntrinsicSize` (header only, no pixel decode) | `400 × 300` |
| Format | the extension, uppercase | `PNG` |
| File size | `documentapp.MetadataReader` | `1.2 MB` |
| Created | `documentapp.MetadataReader` | date |
| Path | the absolute path | text |
| Backlinks | the existing backlink port | the existing `Linked Notes` section |

A note's fields — type, tags, aliases, status, the hidden system group, add /
edit / YAML source — are absent. The media rows are read-only: no pin, hide,
reorder or delete, because there is no frontmatter to reorder.

### How the panel knows

The panel does not branch on a path. The projection does:

- `properties.Projection` gains a `Kind` (`Note`, `Media`, none) beside
  `Markdown`; `Host.Enabled` is true for either document kind.
- `NativeAdapter.Project` asks the registry for the active document's surface.
  A `MediaSurface` goes to `ProjectMedia`, whose input is file facts and
  backlinks; everything else goes through the existing frontmatter projection.
- `ProjectMedia` returns the same `ViewModel` shape the panel already renders:
  `Fields` with 32 DIP rows, a `DocumentType` for the metadata line, backlinks,
  and `Media: true` for the header's capabilities. `Field.Icon` carries the
  registered mark for each row, so the panel still chooses no icon per type.
- The panel's header says **Media** (the type's name), keeps its 13/500 title,
  hides `Edit Type`, and its overflow menu keeps only `Close Properties`. The
  `Media` flag is the model's capability; the view does not inspect the path.

The metadata line above the page is the same projection: `DocumentType:
Media`, the backlink count, no summary fields. The picture page mounts
`Host.RenderSummary`, the same call the note page makes, so the line is one
component and one model.

`selectImageDocument` stops closing the properties panel. Switching note →
picture re-projects the open sheet to the picture's facts; closing it is the
user's action. `Host.PageFacts` reports `Media` and `SummaryRow: true` for a
picture, so the page's metadata band is reserved on the first frame.

### Facts the adapter needs

`NativePorts` gains `MediaDimensions func(path string) (width, height int,
ok bool)`. The app implements it with `images.IntrinsicSize` over the file's
header, cached per path, so a frame does not re-read the file. Size and dates
come from the metadata reader the port already receives. The adapter does no
new I/O beyond that port.

---

## 5. Migration order

Each step is a commit and leaves the tree buildable. The proof is the test or
the render named beside it; “the full suite” means the same command as the base
with the failing set compared by package.

| # | commit | risk | proof |
| --- | --- | --- | --- |
| 1 | `docs(media): the page framework and the Media type, planned` | none: documentation only | reviewed against the code it cites |
| 2 | `feat(types): Media is a registered document type` | `Lookup`/`Resolve` no longer refuse image extensions; a text consumer that relied on the refusal could open an image. Mitigation: `Editable` false, empty parser, `IsMarkdownPath` false, and the pane opener consumes `Surface`. | `native/document/types` tests updated (`TestLookupKnownAndFallback`, `TestResolveRefusesBinary` → media); `IsMediaPath`/`TypeOfPath`; a note and a picture opened through `openWorkspacePane` in the integration test |
| 3 | `feat(pageshell): one page frame for a note and a media page` | the note's first-frame row and top can move. Mitigation: the note keeps its scroll and only the row wrapper moves. | `editor:TestPageRhythm`, `TestPageWithoutMetadataStartsAtTheInset`, `nativeui:TestNotePageFirstFrameShowsItsPropertiesRow` (both chrome modes) |
| 4 | `feat(imagedocument): the picture page is the media page` | page top/column drift, click target, page background, lost zoom state on relocate. Mitigation: the frame is measured against the note, click is one action, zoom state leaves the document. | `imagedocument` chrome tests rewritten: metadata line equals the note's, page has no controls, click dispatches `OpenPreview`, image sits on the page column; `nativeui:TestImagePageChromeMatchesANotePage` |
| 5 | `feat(properties): a media projection, not a note branch` | the note projection or preference path regresses while the picture is active. Mitigation: projection selection is by registry surface; the note path is untouched. | `properties` projection tests plus `TestMediaProjection...`; the picture's sheet shows media fields and the note's sheet still shows type/tags/aliases |
| 6 | `feat(imagepreview): the overlay owns the view controls` | the overlay's buttons can break Escape/drag/wheel or the readout. Mitigation: only the toolbar drawing and disabled state change; gestures stay. | `imagepreview` toolbar tests updated: 28/r7, 16 marks, 2 gap, 40 readout, disabled at both zoom limits; Escape/drag/wheel tests unchanged and passing |
| 7 | `feat(tabs): a media tab reports the media type and mark` | the thumbnail fallback or the note-only command rules change. Mitigation: `Image` keeps driving the thumbnail and the note-only rules; the type only adds the ID and the fallback mark. | `tabs` leading-mark test, `nativeui` image-tab integration tests, `TestImageTab...` |
| 8 | `docs(visual): the media page's pass, the renders and what is left` | none | the side-by-side renders at 2× in both appearances, read frame by frame; `visual-consistency-log.md` and `visual-backlog.md` updated |

The renders are one scene pair per appearance: a note page and a picture page
side by side (split pane), the properties sheet over the note, the properties
sheet over the picture, and the overlay open on the picture. They are compared
by the page column x, the chrome band's top and the metadata line's x/y, not by
class name.

**What actually landed, and one deviation.** Steps 4 and 5 landed as one
commit (`7842b1ce`) instead of two: the picture page's metadata line had to read
the media projection from the first frame, and splitting them would have left
an intermediate commit whose line came from a note projection. The registry
default (`cf195962`) is an extra commit after the renders: it is a plugin
default only and changes no pixel in the frames.

---

## Decisions this plan makes, and the alternatives it rejects

- **`Media`, not `Image`.** Future video/audio share the page; a rename later
  would touch the registry, tabs and the panel.
- **A page shell with four slots, but the sheet stays with the window shell.**
  The `Sheet` slot is part of the frame's vocabulary; drawing it inside the
  page would duplicate the 8 DIP seam and the pane animation.
- **The note mounts the frame's primitives, not its `Render`.** The editor's
  scroll view is the content owner; a generic content box would duplicate
  scroll and first-frame state.
- **The metadata line is the shared component and the shared projection.** The
  picture's line gains the `Media` type label; it is not a hand-drawn line with
  a count.
- **No zoom/pan state on the document.** `Relocate` keeps the file path, not a
  viewport; the overlay is where a reader's zoom lives and it opens fresh.
- **Read-only media rows.** The properties panel is reused, but a picture has
  no frontmatter to edit; showing disabled pin/hide/reorder controls would be
  new vocabulary for no capability.
