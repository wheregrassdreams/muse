# Style Lab

The development harness for the app's type choices. It opens its own window,
embeds a folder of downloaded faces, and writes what the picker lands on as
the app's font preference (`font` in `settings.json`): the same section the
product reads on its next launch. Legacy `fontlab.json` files are migrated
into that section by the product's config store on first load.

The switches the panel once offered for icon sets, tab paints and spacing
guides are gone: the product builds carry one shipped answer each now, so
there was nothing left to compare.

## Build and run

    sh tools/stylelab/fonts/fetch.sh   # once, to download the faces (needs gh auth)
    cd tools/stylelab && go build .    # or: go run .
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o ../../out/StyleLab.exe .

The old `scripts/build-fontlab.sh` built the whole app with `-tags
fontlab,stylelab`; this standalone tool replaces it, and the product no longer
has any stylelab/fontlab build tags.

The `muse` module (and its two local mirrors) resolve through the `replace`
directives in `go.mod`, the same paths the root `go.work` uses, so the tool
builds with the workspace absent.
