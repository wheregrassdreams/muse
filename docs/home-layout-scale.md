# The All-notes overview at ten thousand notes

A decision document for the home grid's layout. Numbers are from
`vaulthome/perf_bench_test.go` (`BenchmarkHomeLayoutLargeNoteCount`) and
`perf_gate_test.go`, run with `CGO_LDFLAGS` as the native build needs, on one
CPU (`singleCore`), on an Apple M3. The CPU figures are the frame's work as
`cpuSeconds` sees it in the headless tester, software rendering included; the
tester paints what the window's GPU paints, so they are an upper bound of the
main thread's cost, and the shape of the curve matters more than the absolute
milliseconds.

## What was O(n) on every frame

The overview shows about nine cards at a time. Every frame it used to do the
whole collection's work anyway:

1. `App.activeCollectionNotes` copied the collection's note list, and when a
   search was active it lower-cased and `strings.Contains`-scanned every note
   in it (`native/nativeui/collections.go`).
2. `renderCollectionHome` called `homeCard` — a map lookup, or a parse — for
   every note and appended the result to a fresh `[]Card`.
3. `gridView` copied that slice again to stamp `Variant`, then `gridLayout`
   walked every card to place it, allocating an n-element `[]gridSlot`.
4. The renderer then visited every slot: the visible cards were built, and
   every other card became an empty `ui.Box` sheet. At 10k notes that is 10k
   UI elements per frame, which the rasteriser pays for even though nine cards
   are on screen.

The layout walk itself is not the expensive part (`gridLayout` is ~56 µs for
10k cards); the 10k elements and the per-frame projections are. The fix
therefore removes both: the layout is kept, and the frame renders only the
band the window can show.

## What it is now

### Card and filter caches (application)

`homeCardList` memoises the `[]Card` slice by
`(root, collection, files revision, index revision, search, mode)` and hands
back a revision that changes with it. `filteredHomeNotes` memoises the
search-filtered notes by `(root, collection, files, index, search)`; when the
query only grew it narrows the previous result instead of rescanning the
collection. A frame with no changes does neither a scan nor a projection.

### Layout keyed by revision and settled width (`GridState.layout`)

The masonry is kept across frames. It is rebuilt only when the view's revision
or the settled width changes — a scroll never rebuilds it. The lazy resize
policy is untouched: the first width is taken at once, a moving width is not
followed, and a settled one is adopted in one step (`settleWidth`, 200 ms).

### Checkpoints and a windowed band

The greedy walk is sequential, so the layout saves the column heights every
256 cards (`gridCheckpointEvery`). A frame with the body scrolled finds the
last checkpoint whose tallest column ends at or above the window, and walks
only from there until the shortest column passes the window's foot:

```
cost per frame = O(gridCheckpointEvery + visible cards)
```

That is ~265 placements at any collection size, into buffers `GridState`
reuses (`band`, `bandHeight`, `rows`); the frame allocates no `[]gridSlot` at
all. Checkpoints cost `n / 256 × cols` floats (10k notes at six columns: about
1 KB).

### Only the band is rendered

Each column renders the cards of the band, one leading empty sheet for the
cards above it and one trailing empty sheet for the cards below. A sheet's
height is computed from the saved column bottom, so the column flow lands the
visible cards on exactly the pixels the old all-slots flow did. At 10k notes a
frame now builds ~15 elements instead of 10k.

### Chunked first layout

A new layout (first show, vault revision change, settled resize) is placed
`gridLayoutChunk` = 2048 cards a frame and schedules the next slice with
`c.After(1ms)`. Until the build passes the window, the unplaced cards keep an
estimated share of the page height (the average placed height spread over the
columns); the last slice replaces it with the exact heights. The result is the
same slots the single pass produces, which the tests assert at several slice
sizes.

The one frame before the page has measured its width still uses the flexible
two-column masonry, but now distributes at most 160 cards: a large collection
no longer builds a sheet per note for a frame the measured grid replaces.

## Numbers

Per-frame cost while scrolling (CPU p50 / p95, and allocations per frame). The
same 900×680 window, the same 240-frame scroll down and back.

| notes | before p50 | after p50 | before p95 | after p95 | before allocs | after allocs |
|---|---|---|---|---|---|---|
| 200 | 0.66 ms | 0.53 ms | 1.16 ms | 0.79 ms | 1351 | 1290 |
| 2 000 | 2.14 ms | 0.53 ms | 4.00 ms | 0.56 ms | 1377 | 1290 |
| 10 000 | 14.79 ms | 0.53 ms | 19.97 ms | 0.77 ms | 1409 | 1290 |

First layout at 10k (measured from the first measured-width frame until the
layout is complete, painting included):

| | frames | total wall | layout walk |
|---|---|---|---|
| before | 1 | 36.7 ms | 56 µs |
| after | 5 | 9.5–11.5 ms (≈2 ms a frame) | 11 µs a slice |

The remaining per-frame spread (p95 0.56–0.79 ms, occasional 10 ms maxima from
GC/cold caches) does not grow with the collection. The allocation gate at 10k
is 1276–1277 allocations a frame, against 1332–1348 at 40 notes — the frame builds the
window, not the collection.

## The pixels are the same

`TestGridLayoutAtTwoHundredMatchesFullWalk` compares every slot of the new
layout with `gridLayout` (the old implementation) at four widths;
`TestGridCheckpointsMatchFullWalk`, `TestGridWindowMatchesFullWalk` and
`TestGridChunkedLayoutMatchesSinglePass` hold the shortcuts to the same walk.

As a check outside the layout, a real overview was rendered over a
two-hundred-note temp vault (branches `perf/home-layout-scale` and its base
`1504f17`), scrolled to y = 700:

| capture | SHA-256 |
|---|---|
| before (`docs/images/home-layout-scale/home-200-scrolled-before.png`) | `16dcd514aa22e46c599733b41d293a7873deb4b7378c8823d66ed1a1e8391c1d` |
| after (`docs/images/home-layout-scale/home-200-scrolled-after.png`) | `16dcd514aa22e46c599733b41d293a7873deb4b7378c8823d66ed1a1e8391c1d` |

The top-of-page capture was byte-identical too. The captures used
`MUSE_CONFIG_DIR`/`MUSE_SHOTS` temp directories, so no existing vault or config
was touched.

## What remains O(n), and why

- **The card projection, once per revision.** Building `[]Card` is a map lookup
  per note. It is cached by revision, so it costs once per vault change, not
  per frame; making it incremental would need the index to report per-note
  changes, which it does not.
- **The layout walk, once per revision and settled width.** It is O(n) over the
  cards, ~56 µs at 10k, split into 2048-card slices so no frame carries it
  whole. A resize that settles still lays the collection out again; the walk is
  sequential and its column heights are the layout.
- **Checkpoint memory.** `n / 256` checkpoints of `cols` floats. This is the
  price of O(1)-ish random access without a slot per card; at 100k notes it is
  about 10 KB.
- **Search filtering, once per new query.** It scans the previous match (or the
  whole collection when the query is not a prefix of it) and lower-cases the
  notes it keeps. Per-frame rescanning is gone; making a keystroke sublinear
  would need a lowercase/token index the library projection does not have.
- **The unmeasured-width frame**, capped at 160 cards: O(min(n, 160)).
- **List mode** (`Mode == List`) still builds a row per note, with no
  virtualisation; it is outside this change and still O(n) per frame. The
  compact list is the next candidate if a large vault is used in list view.

Deliberately not done: no background goroutine for the layout (the slices run
on the UI thread and reschedule themselves, so no shared state crosses
threads); no full `[]gridSlot` cache (the checkpoints and the band are the
cache — a slot per card would reintroduce the n-element allocation); no change
to the culling (`cardInView`), the reflow (`GridState.place`) or the
resize-settle timing; no list-mode virtualisation.

## Reproduce

```sh
cd native
export CGO_LDFLAGS="-L$PWD/.mygo/tantivy/v1.0.6/darwin-arm64 -L$(xcrun --show-sdk-path)/usr/lib"
go test ./nativeui/workbench/features/vaulthome/ -run '^$' \
  -bench BenchmarkHomeLayoutLargeNoteCount -benchtime=240x
go test ./nativeui/workbench/features/vaulthome/ -run 'TestGrid|TestHome|TestResize|TestLong' -count=1
```
