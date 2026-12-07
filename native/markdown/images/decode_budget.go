package images

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
)

// maxDisplayDecodeTransientBytes bounds the pixel memory one display-width
// decode of a large still may allocate while it runs. Go's standard JPEG
// decoder cannot stream into a smaller plane: it allocates the source YCbCr
// plane before this package can downscale it, so the bound must admit the
// source plane plus the display-sized RGBA result.
//
// 128 MiB admits the 48 MP phone photo the redesign targets: 8000x6000 at
// 4:2:0 is ~72 MiB of YCbCr plus a ~6 MiB 1392-wide RGBA result. It refuses
// 12000x9000 (108 MP, ~162 MiB of YCbCr) before allocating, and it stays below
// the two-worker pool's combined allowance so two 48 MP decodes are serialized
// by displayDecodeGate. The width==0 policy is deliberately not raised:
// maxSingleImageDecodePixels keeps the document page's full plane bounded.
//
// Measured (linux/amd64, i5-12400, CGO disabled; time and cumulative allocated
// bytes per decode including the RGBA result):
//
//	6000x4000 width 1392:  162 ms, 41.2 MB   (full plane: 213 ms, 132.0 MB)
//	8000x6000 width 1392:  270 ms, 77.9 MB   (full plane: 410 ms, 264.0 MB)
//	12000x9000 width 1392: refused in 33 us (estimated 167.9 MB > 128 MiB)
const maxDisplayDecodeTransientBytes int64 = 128 << 20

// maxIntrinsicSizePixels bounds the dimensions IntrinsicSize reports without
// allocating pixels. Header-only publication is cheap enough that a 24-48 MP
// photo must not disappear from the layout, but a corrupt or absurd header
// still cannot make the UI reserve an unbounded box.
const maxIntrinsicSizePixels int64 = 1 << 30

// displayDecodeBytes estimates the transient bytes of decoding data at width.
// It is the shared input to the display-width budget and to the byte-weighted
// decode gate, so one function explains both. A zero estimate means the header
// could not be read and the caller should let the normal decoder report it.
func displayDecodeBytes(data []byte, width int) int64 {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return 0
	}
	srcPixels := int64(config.Width) * int64(config.Height)
	if width <= 0 {
		// The document path decodes the source plane, so its estimate is the
		// full plane. JPEG is the worst common case at 3 bytes per pixel.
		return srcPixels*4 + 64<<10
	}
	outW, outH := displayedPlaneSize(config.Width, config.Height, width, jpegOrientation(data))
	outBytes := int64(outW) * int64(outH) * 4
	var srcBytes int64
	switch format {
	case "jpeg":
		srcBytes = jpegSourcePlaneBytes(data, config.Width, config.Height)
	case "png":
		if nonInterlacedPNG(data) {
			// The scaled decoder streams rows; only its coefficient tables and
			// the result plane are live.
			return outBytes + scaledPNGCoefficientBytes(config.Width, config.Height, outW, outH) + 64<<10
		}
		srcBytes = srcPixels * 4
	default:
		srcBytes = srcPixels * 4
	}
	return srcBytes + outBytes + 64<<10
}

// displayedPlaneSize is the size the display sees after EXIF orientation and
// the width downscale, used only to estimate the result plane.
func displayedPlaneSize(width, height, targetWidth, orientation int) (int, int) {
	w, h := orientedSize(width, height, orientation)
	if targetWidth <= 0 || w <= targetWidth {
		return w, h
	}
	h = max(int(math.Round(float64(h)*float64(targetWidth)/float64(w))), 1)
	return targetWidth, h
}

// jpegSourcePlaneBytes estimates image.YCbCr's buffers from the JPEG's own
// sampling factors. A 4:2:0 photo is 1.5 bytes per pixel, 4:2:2 is 2, and
// 4:4:4 is 3; the estimate is what lets a 48 MP 4:2:0 photo through while a
// 48 MP 4:4:4 one, which would need ~144 MiB, is refused.
func jpegSourcePlaneBytes(data []byte, width, height int) int64 {
	bpp := jpegSamplingBytesPerPixel(data)
	if bpp <= 0 {
		bpp = 3
	}
	return int64(math.Ceil(float64(width)*float64(height)*bpp)) + 64<<10
}

// jpegSamplingBytesPerPixel returns sum(component h*v) / (maxH*maxV), which is
// the number of YCbCr samples per source pixel. It returns 0 when the SOF
// segment cannot be read.
func jpegSamplingBytesPerPixel(data []byte) float64 {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 0
	}
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xff {
			return 0
		}
		marker := data[i+1]
		// Markers without a length: SOI (already consumed), TEM, and restart.
		if marker == 0xd8 || marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			i += 2
			continue
		}
		if marker == 0xda || marker == 0xd9 {
			return 0
		}
		size := int(binary.BigEndian.Uint16(data[i+2:]))
		if size < 2 || i+2+size > len(data) {
			return 0
		}
		isSOF := marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc
		if isSOF {
			seg := data[i+4 : i+2+size]
			if len(seg) < 6 {
				return 0
			}
			n := int(seg[5])
			if n < 1 || len(seg) < 6+3*n {
				return 0
			}
			maxH, maxV, total := 1, 1, 0
			for c := 0; c < n; c++ {
				hv := seg[6+3*c+1]
				h, v := int(hv>>4), int(hv&0x0f)
				if h <= 0 {
					h = 1
				}
				if v <= 0 {
					v = 1
				}
				total += h * v
				maxH, maxV = max(maxH, h), max(maxV, v)
			}
			return float64(total) / float64(maxH*maxV)
		}
		i += 2 + size
	}
	return 0
}

// checkDisplayRasterDecodeBudget applies the width>0 policy: a source above
// the full-plane limit is admitted when its display-width decode's estimated
// transient memory fits maxDisplayDecodeTransientBytes. Everything at or below
// the full-plane limit keeps the old behaviour.
func checkDisplayRasterDecodeBudget(data []byte, width int) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		// SVG and undecodable inputs have their own paths.
		return nil
	}
	if config.Width <= 0 || config.Height <= 0 {
		return errEmptyImageDimensions
	}
	pixels := int64(config.Width) * int64(config.Height)
	if width <= 0 {
		if pixels > maxSingleImageDecodePixels {
			return tooManyPixelsError(config.Width, config.Height, pixels, maxSingleImageDecodePixels)
		}
		return nil
	}
	if pixels <= maxSingleImageDecodePixels {
		return nil
	}
	if format == "png" && nonInterlacedPNG(data) {
		w, h := scaledPNGTarget(config.Width, config.Height, width)
		if scaledPNGMemoryBudgetOK(config.Width, config.Height, w, h) {
			return nil
		}
		return tooManyBytesError(config.Width, config.Height, pixels,
			scaledPNGCoefficientBytes(config.Width, config.Height, w, h), scaledPNGMaxCandidateBytes)
	}
	estimate := displayDecodeBytes(data, width)
	if estimate > maxDisplayDecodeTransientBytes {
		return tooManyBytesError(config.Width, config.Height, pixels, estimate, maxDisplayDecodeTransientBytes)
	}
	return nil
}
