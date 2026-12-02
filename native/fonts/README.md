# Bundled document face

Muse ships OPPO Sans so the document looks the same on every Windows machine,
instead of falling back to Segoe UI with Microsoft YaHei underneath for Han.

| File | Weight | Used for |
| --- | --- | --- |
| `OPPOSans-Regular.ttf` | 400 | body, lists, quotes, tables |
| `OPPOSans-Medium.ttf` | 500 | H3–H6 (the scale asks for 600) |
| `OPPOSans-Bold.ttf` | 700 | H1–H2, bold and strong runs |

They are registered under the family name **OPPO Sans** by `Register()` and
selected per platform in `nativeui/editor_font.go`.

## Licence

OPPO Sans is published by OPPO under its own licence, which permits free use —
including commercial use and bundling in an application — provided the font is
not sold on its own. Keep this notice with the font files.

The TTFs here come from the OPPO Sans 4.0 system font set distributed with
ColorOS (mirrored in the public `kelsuita/OPPOSans-Android11` repository). If a
newer official release is used, replace all three files together: the weights
are matched by the family's face names, so mixing releases can drop a weight.

## Size and build options

Three weights are about 30 MB, which is the price of not depending on the
machine's fonts: the shipped binary is ~129 MB with them and ~99 MB without.

The default build bundles them. Build with the `nofonts` tag to drop them, and
the document falls back to the platform chain in `nativeui/editor_font.go`
(Noto Sans SC, then Microsoft YaHei UI on Windows):

```sh
CGO_ENABLED=0 GOOS=windows go build -C native -tags nofonts -o ../out/Muse.exe ./cmd/muse-native
```

Dropping to Regular and Bold only (20 MB) would also cover the scale, at the
cost of H3–H6 rendering in bold instead of medium.
