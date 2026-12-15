package blockcopy

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"strings"

	// Registered decoders let a JPEG or GIF source be re-encoded as PNG,
	// which is the one image format the clipboard API carries.
	_ "image/gif"
	_ "image/jpeg"
)

// ImageBlock is a picture block. Path is where the file lives, Rel is how the
// document links it, and Bytes are the encoded source as stored, so copying
// does not resample the picture the user resized on screen.
type ImageBlock struct {
	Path  string
	Rel   string
	Alt   string
	Bytes []byte
	MIME  string
	// Wiki writes Markdown as the app's own ![[embed]] instead of
	// ![alt](path), matching the links the editor inserts.
	Wiki bool
	// Markdown and PlainText override the generated flavours. Empty means
	// generated, which is what a block copy wants.
	Markdown  string
	PlainText string
}

func (im ImageBlock) Flavours(ctx CopyContext) []Flavour {
	var out []Flavour
	if pngBytes, ok := im.png(); ok {
		out = append(out, withKind(Image, Flavour{Bytes: pngBytes}))
	}
	abs := strings.TrimSpace(im.Path)
	if abs == "" {
		abs = strings.TrimSpace(im.Rel)
	}
	if abs != "" && !filepath.IsAbs(abs) && ctx.AbsolutePath != nil {
		abs = ctx.AbsolutePath(abs)
	}
	if abs != "" && filepath.IsAbs(abs) {
		out = append(out, withKind(FileURL, Flavour{Path: abs}))
	}
	out = append(out, withKind(Markdown, Flavour{Text: im.markdown()}))
	plain := im.PlainText
	if plain == "" {
		plain = im.Alt
	}
	if plain == "" {
		plain = im.linkPath()
	}
	out = append(out, withKind(Plain, Flavour{Text: plain}))
	return out
}

func (ImageBlock) CopyLabel() string { return "Copied image" }

func (im ImageBlock) linkPath() string {
	if rel := strings.TrimSpace(im.Rel); rel != "" {
		return filepath.ToSlash(rel)
	}
	if p := strings.TrimSpace(im.Path); p != "" {
		return filepath.ToSlash(p)
	}
	return ""
}

func (im ImageBlock) markdown() string {
	if md := im.Markdown; md != "" {
		return md
	}
	dest := im.linkPath()
	if dest == "" {
		return ""
	}
	alt := strings.NewReplacer("\\", "\\\\", "]", "\\]").Replace(im.Alt)
	if im.Wiki {
		dest = strings.NewReplacer("|", "\\|", "]", "\\]").Replace(dest)
		return "![[" + dest + "]]"
	}
	if strings.ContainsAny(dest, " ()") {
		dest = "<" + dest + ">"
	}
	return "![" + alt + "](" + dest + ")"
}

// png returns the image as PNG. A PNG source passes through untouched; any
// other encoding is decoded and re-encoded once, at copy time, which costs a
// decode of the original.
func (im ImageBlock) png() ([]byte, bool) {
	if len(im.Bytes) == 0 {
		return nil, false
	}
	if (im.MIME == "" || im.MIME == MIMEImage) && isPNG(im.Bytes) {
		return im.Bytes, true
	}
	img, _, err := image.Decode(bytes.NewReader(im.Bytes))
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

func isPNG(b []byte) bool {
	sig := []byte("\x89PNG\r\n\x1a\n")
	return len(b) >= len(sig) && bytes.Equal(b[:len(sig)], sig)
}
