# Bundled document face

Muse ships HarmonyOS Sans SC so the document looks the same on every Windows
machine, instead of falling back to Segoe UI with Microsoft YaHei underneath for
Han. It was chosen in the font lab against LXGW Neo XiHei, MiSans and Noto Sans
SC: the Han and Latin shapes sit on one skeleton, and its middle weights hold
the heading scale without the size steps having to carry the hierarchy alone.

| File | Weight | Used for |
| --- | --- | --- |
| `HarmonyOS_Sans_SC_Regular.ttf` | 400 | body, lists, quotes, tables |
| `HarmonyOS_Sans_SC_Medium.ttf` | 500 | H3–H6 (the scale asks for 700) |
| `HarmonyOS_Sans_SC_Bold.ttf` | 700 | H1–H2, headings, bold and strong runs |

They are registered under the family name **HarmonyOS Sans SC** by `Register()`,
selected per platform in `nativeui/editor_font.go`, and used for the workbench
chrome as well, so the sidebar, tabs and menus speak the page's type.

## Licence

HarmonyOS Sans is published by Huawei under its own licence: free to use,
including in a commercial application and bundled with it, provided the font is
not sold on its own and the licence terms are respected. It is not open source.
Keep this notice with the font files.

The TTFs here come from the HarmonyOS Sans release archive (mirrored in the
public `huawei-fonts/HarmonyOS-Sans` repository). If a newer official release is
used, replace all three files together: the weights are matched by the family's
face names, so mixing releases can drop a weight.

## Size and build options

Three weights are about 24 MB, which is the price of not depending on the
machine's fonts: the shipped binary is ~123 MB with them and ~99 MB without.

The default build bundles them. Build with the `nofonts` tag to drop them, and
the document falls back to the platform chain in `nativeui/editor_font.go`
(Noto Sans SC, then Microsoft YaHei UI on Windows):

```sh
CGO_ENABLED=0 GOOS=windows go build -C native -tags nofonts -o ../out/Muse.exe ./cmd/muse-native
```

Dropping to Regular and Bold only (20 MB) would also cover the scale, at the
cost of H3–H6 rendering in bold instead of medium.
