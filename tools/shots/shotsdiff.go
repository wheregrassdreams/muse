// Command shotsdiff compares two directories of scene screenshots and prints,
// for each scene, the percentage of pixels whose colour differs. It is the
// numeric second opinion under tools/shots/shots.sh's contact sheet: the eye still
// decides whether a difference is right, but a number says whether a revision
// changed anything at all.
//
//	sh tools/shots/shots.sh HEAD
//	go run tools/shots/shotsdiff.go out/shots/HEAD~1 out/shots/HEAD
//
// A scene missing on either side counts as fully different, and a size change
// counts as 100%: those are not pixel comparisons anymore. Only the standard
// library is used, so the helper builds without the app's dependencies.
package main

import (
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: shotsdiff <base-dir> <rev-dir>")
		os.Exit(2)
	}
	base, rev := os.Args[1], os.Args[2]
	scenes, err := sceneNames(base, rev)
	if err != nil {
		fmt.Fprintln(os.Stderr, "shotsdiff:", err)
		os.Exit(1)
	}
	for _, scene := range scenes {
		pct, err := diff(filepath.Join(base, scene+".png"), filepath.Join(rev, scene+".png"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "shotsdiff: %s: %v\n", scene, err)
			os.Exit(1)
		}
		fmt.Printf("%s\t%.2f\n", scene, pct)
	}
}

// sceneNames is the union of the two directories' PNGs, without extensions.
func sceneNames(dirs ...string) ([]string, error) {
	seen := map[string]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(name), ".png") {
				continue
			}
			seen[strings.TrimSuffix(name, filepath.Ext(name))] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// diff returns the percentage of pixels that differ at all. Two images of
// different sizes are 100%: every pixel of one has no counterpart in the other.
func diff(aPath, bPath string) (float64, error) {
	a, err := read(aPath)
	if err != nil {
		return 0, err
	}
	b, err := read(bPath)
	if err != nil {
		return 0, err
	}
	if a.Bounds() != b.Bounds() {
		return 100, nil
	}
	bounds := a.Bounds()
	total := bounds.Dx() * bounds.Dy()
	if total == 0 {
		return 0, nil
	}
	changed := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if colour(a.At(x, y)) != colour(b.At(x, y)) {
				changed++
			}
		}
	}
	return 100 * float64(changed) / float64(total), nil
}

// colour packs a pixel's 16-bit channels so two colours compare in one value.
func colour(c interface{ RGBA() (r, g, b, a uint32) }) uint64 {
	r, g, b, a := c.RGBA()
	return uint64(r)<<48 | uint64(g)<<32 | uint64(b)<<16 | uint64(a)
}

func read(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}
