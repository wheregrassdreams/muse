// Command mdshot renders a Markdown or text file with the native renderer
// and writes a PNG, without opening a workspaceui.
//
// It is how the document renderer is checked visually while developing:
//
//	cd tools/mdshot && go run . -o doc.png ../../docs/native-migration.md
package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/markdown"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/platform"
)

func main() {
	width := flag.Int("w", 900, "image width in DIPs")
	height := flag.Int("h", 1400, "image height in DIPs")
	out := flag.String("o", "doc.png", "output PNG path")
	dark := flag.Bool("dark", false, "render on the dark theme")
	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: mdshot [flags] <file.md>")
		os.Exit(2)
	}
	path := flag.Arg(0)
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	doc := markdown.Parse(string(src))
	localFiles := platform.NewLocalImageFiles()
	tt := ui.NewTester(func(c *ui.Context) {
		markdownui.View(c, doc, markdownui.Options{LocalFiles: localFiles})
	}, *width, *height)
	tt.SetDark(*dark)
	tt.Frame()

	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%dx%d), %d blocks\n", *out, *width, *height, len(doc.Blocks))
}
