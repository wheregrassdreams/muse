# Zen Browser sidebar marks

Vector copies of Zen Browser's own chrome icons, one file per sidebar concept.
Fetched 2026-12-04 from `zen-browser/desktop` at branch `dev`
(`src/browser/themes/shared/zen-icons/`).

## How they are drawn

Every file below comes from Zen's `nucleo/` directory: a single `<path>` (or two)
on an **18 × 18** grid, painted with **fill**, not stroke — the outline is a
double contour, so there is no `stroke-width` attribute to tweak. Rounded joins
throughout, corner radii around 2.75/18 (~3.7 on a 24 grid, vs Lucide's 2).

Measured against Lucide at equal rendered size the line weight is **the same**:
both resolve to ~2.0 units on a 24 grid (Zen's 1.5px at 18 × 18 = Lucide's 2px
at 24 × 24). Zen reads softer because of the radii and tighter counters, not
because it is heavier. Ink coverage at 192px, Zen → Lucide:

| concept | Zen | Lucide | |
|---|---|---|---|
| inbox | 16.9% | 29.4% (inbox) | lighter |
| all-notes | 34.8% | 36.6% (layout-grid) | same |
| recent | 27.1% | 26.0% (clock) | same |
| archive | 27.0% | 32.0% (archive) | lighter |
| folder | 21.4% | 23.9% (folder) | same |
| note | 25.5% | 34.2% (file-text) | lighter (no text rules) |
| settings | 28.9% | 30.3% (settings) | same |
| search | 18.7% | 19.6% (search) | same |
| new-note | 36.6% | 32.9% (square-pen) | slightly heavier |
| vault | 21.6% | 23.9% (key-round) | same |

## Licence — read this before shipping

The files carry the MPL-2.0 header, but that header is Zen's boilerplate and does
**not** cover the artwork. Zen ships a notice at
`src/browser/themes/shared/zen-icons/nucleo/nucleo-copyright-notice.html`:

> The Nucleo icons are copyrighted. Redistribution is not permitted. Use in source
> and binary forms, with or without modification, is permitted only if you possess
> a Nucleo license.

So these marks are **Nucleo's, not Mozilla's and not Zen's**. MPL-2.0 does not
grant a licence to them, and shipping them in a distributed app requires a Nucleo
licence (nucleoapp.com). Local development is fine; a public build is not.

`ionicons/` holds the escape hatch: Zen also bundles an **MIT** Ionicons subset
(`common/selectable/`, credit in its `CREDITS.md`). Those are *filled* glyphs on a
512 grid, so they are licence-clean but visually much heavier — a different look,
not a swap-in.

## Concepts with no exact mark

- `archive.svg` — Zen has no archive glyph. Zen's own downloads panel uses
  Lucide's `archive` verbatim (`src/zen/images/downloads/archive.svg`), i.e. the
  icon we already have. This file is Zen's `save` (closed box + down arrow) as
  the nearest thing.
- `new-note.svg` — no pencil anywhere in the set. This is `edit-theme` (a brush
  inside a broken square), the closest same-family mark. `signature` exists but is
  a 24-grid stroke at 1.5 weight and does not match the rest.

## macOS note

`jar.inc.mn` maps Windows and Linux to `nucleo/` and macOS to `sf/` (generated SF
Symbols, also 18 × 18 but ~1.75–2.0 weight). The `sf/` glyphs differ in shape —
its `downloads` is a circled arrow, much worse as an inbox — so this directory
uses `nucleo/`, the cross-platform set. Fetch `sf/` equivalents from the same
repo path if a Mac-only build wants them.
