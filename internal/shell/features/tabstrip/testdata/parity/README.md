# Tab-strip pixel-parity goldens

These PNGs are the frozen visual contract for replacing
`internal/shell/features/tabstriplegacy` with `internal/shell/features/tabstrip`.
Every file is one checkpoint of one scene in
`internal/shell/features/tabstrip/parity_spec_test.go`, rendered by the
**shipped legacy renderer** over the surface the shell paints behind it.

File name: `<scene>--<checkpoint>.png`.

## Regenerate (only when intentionally accepting the legacy renderer's output)

```sh
TARN_TAGS=tabstrip_parity_ref \
  sh scripts/go.sh test -tags=tantivy,tabstrip_parity_ref \
  ./internal/shell/features/tabstrip -run TestReferenceParity -count=1 -update
```

or set `TABSTRIP_PARITY_UPDATE=1` instead of `-update`.

## Verify

```sh
# Reference rig: exact comparison + determinism + negative control.
TARN_TAGS=tabstrip_parity_ref \
  sh scripts/go.sh test -tags=tantivy,tabstrip_parity_ref \
  ./internal/shell/features/tabstrip -count=1

# No legacy dependency; checks the inventory and each golden's shape.
sh scripts/go.sh test ./internal/shell/features/tabstrip -count=1
```

The comparator is exact RGBA equality, alpha included. There is no tolerance.
A mismatch reports the scene, checkpoint, both sizes, the first differing
pixel and the number of differing pixels.

## What is frozen

- Card/Floating, Card/Inline, Flat/Inline and Strip/Chrome, light and dark.
- 0, 1, 3, 12 and 40 tabs; active first/middle/last; all inactive.
- Dirty active/inactive, the dot-to-close hover swap, long/CJK/empty titles.
- Home and Home-active, history with back/forward enabled and disabled,
  info/more with a populated menu model, right inset 72.
- Start/middle/end scroll, wheel scrolling in a 420-DIP overflow window.
- Thumbnail bitmap and the media fallback glyph.
- Host-computed press squeeze, hover, held press, lifted pill, drag gaps at
  several places, and drop.
- Reduced motion, the startup restore of an off-screen active tab, the
  reduced-motion activation jump, and one 2x retina capture.

## Known limits

- **Platform/font dependent.** The rig uses the production font and theme,
  with no substitute registered. The shipped macOS CoreText system font makes
  these goldens stable run-to-run on this machine, but another OS (or a
  changed system font) will produce different glyph pixels. Regenerate on the
  target platform before claiming parity there.
- **Menus are native, not raster.** `Tester.Image` does not paint the platform
  menu popup. `more-menu-open-flat-dark` freezes the button's open state;
  `TestMoreMenuIsPopulated` asserts the declared items reach the menu.
- **Join is a no-op in this revision.** The legacy renderer hard-codes
  `joined := false`, so the join scenes freeze the current (untongued) output.
  The state is still declared and will pin the future implementation.
- **Press scale is host-computed.** The legacy view paints `ViewModel.Press`;
  it does not derive the squeeze from a pointer press. The static press scenes
  freeze that contract; the scripted press scene freezes the held pointer's
  hover state.
- **1x by default.** Most scenes are captured at DIP scale 1 to keep the
  goldens small. `style-card-floating-retina-light` exercises the 2x path.
- **The animated reveal tween is not frozen.** The shipped renderer is a
  retained v1 view: `Motion.reveal` advances only when the host rebuilds the
  strip, and `Tester.Advance` alone cannot re-enter the view. The 40 legacy
  motion tests at HEAD fail for the same reason. The rig therefore freezes the
  two observable endpoints — startup restore of an off-screen active tab
  (`reveal-restored-narrow-light`) and the reduced-motion activation jump
  (`reduced-motion-activate-dark`) — and does not claim intermediate tween
  frames. The reference driver mirrors the shell's `ui.DynamicOn(tabsRev)`
  wrapper and deferred `Refresh`, so host-side activation and drag places do
  reach the view.
- **Drag refresh is deferred one frame.** `ViewModel.Refresh` schedules the
  revision bump for the frame the pointer handler ends in. A synchronous
  rebuild inside the handler disposes the element carrying the drag and the
  drop never fires in the headless tester. The frozen gaps are therefore the
  places the strip shows on the next frame.
- The background is the shell's surface colour for the mode/style
  (`Canvas`, `Paper` or `Chrome`), not the complete card/sidebar composition.
  This isolates the strip, which is what the rewrite must match.
