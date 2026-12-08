# Headless Linux Go Test Runner

Runs `CGO_ENABLED=0 go test` with real Linux text shaping for MyGo (`internal/text/pango_linux.go`).

## Why this exists

MyGo uses `purego.Dlopen` (no cgo) on Linux to load the Pango/Cairo text shaping stack:

- **Required** (missing any one logs `mygo: ...: text will not show` and falls back to `stubEngine`):
  1. `libgobject-2.0.so.0`
  2. `libpango-1.0.so.0`
  3. `libglib-2.0.so.0`
  4. `libpangocairo-1.0.so.0`
  5. `libcairo.so.2`
- **Optional** (loaded when present for HarfBuzz glyph advances, app fonts, and Fontconfig matching):
  6. `libharfbuzz.so.0`
  7. `libpangoft2-1.0.so.0`
  8. `libfontconfig.so.1`

Headless `ui.Tester` tests use MyGo's software rasterizer and pure-Go image codecs; GTK3 (`libgtk-3.so.0` / `libgdk-3.so.0`) is not needed for headless text shaping.

On **NixOS** (such as this WSL2 NixOS 25.11 host), there is no global `/usr/lib` or `/etc/ld.so.cache`: ELF binaries locate libraries via RPATH, while `CGO_ENABLED=0` Go binaries calling `purego.Dlopen("libgobject-2.0.so.0")` search `LD_LIBRARY_PATH` and `nix-ld`'s lib dir (which lacks the Pango stack). All required libraries and their transitive closures are already present in `/nix/store` alongside `/etc/fonts/fonts.conf`.

## Usage

```sh
# Full test suite (defaults to ./...)
sh tools/headless/test.sh

# Specific packages or go test flags
sh tools/headless/test.sh -count=1 ./nativeui/workbench/features/sidebar
sh tools/headless/test.sh -v -run TestHeaderFade ./nativeui

# Print resolved MOD_DIR / LD_LIBRARY_PATH / FONTCONFIG_PATH to stderr
HEADLESS_VERBOSE=1 sh tools/headless/test.sh ./nativeui/workbench/features/sidebar
```

`test.sh` automatically supports both the pre-P3 (`native/go.mod`) and post-P3 (repo-root `go.mod`) module layouts.

## Provisioning modes

`tools/headless/test.sh` supports three library resolution paths in priority order on Linux:

1. **Local extraction (`tools/headless/libs-root/`, Mode B — non-NixOS without sudo):**
   If `libs-root/` exists, `test.sh` prepends its `usr/lib/{x86_64,aarch64}-linux-gnu`, `usr/lib`, and `lib` subdirectories to `LD_LIBRARY_PATH`, and exports `FONTCONFIG_PATH=$LIBS_ROOT/etc/fonts` when present. To populate it on Debian/Ubuntu without root:
   ```sh
   mkdir -p tools/headless/dl tools/headless/libs-root
   (cd tools/headless/dl && apt-get download libglib2.0-0 libpango-1.0-0 libpangocairo-1.0-0 libpangoft2-1.0-0 libcairo2 libharfbuzz0b libfontconfig1)
   for deb in tools/headless/dl/*.deb; do dpkg -x "$deb" tools/headless/libs-root/; done
   # Repeat for any missing transitive deps reported by `ldd tools/headless/libs-root/usr/lib/x86_64-linux-gnu/*.so*`.
   ```
   (`dl/` and `libs-root/` are ignored via `tools/headless/.gitignore`.)
2. **NixOS `/nix/store` auto-closure (active on this machine):**
   When `/nix/store` exists and `libgobject-2.0.so.0` is not already in `LD_LIBRARY_PATH`, `test.sh` locates `/nix/store/*-pango-*/lib/libpangocairo-1.0.so.0` and uses `ldd` to extract only the ABI-matched store directories for the libraries MyGo `dlopen`s (never prepending `glibc`). No system config or `/usr` files are modified.
3. **System libraries (Mode A — standard Linux distros / macOS):**
   On Debian/Ubuntu (`sudo apt-get install -y libglib2.0-0 libpango-1.0-0 libpangocairo-1.0-0 libpangoft2-1.0-0 libcairo2 libharfbuzz0b libfontconfig1 fonts-dejavu-core`) or macOS, `test.sh` leaves system loader resolution intact and runs `CGO_ENABLED=0 go test`.
