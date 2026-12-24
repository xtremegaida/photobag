package imaging

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"runtime/debug"

	"github.com/gen2brain/jpegn"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

// MaxPixels bounds the decoded size of a single image (about 1.6 GB RGBA).
const MaxPixels = 400_000_000

// ErrTooLarge is returned for images above MaxPixels.
var ErrTooLarge = errors.New("image dimensions are too large")

// ErrDecoder is returned for files that make a decoder panic.
var ErrDecoder = errors.New("the file is damaged in a way that breaks the image decoder")

// caught turns a panic into an error (defer caught(&err)). Image files come
// from anywhere, and one that trips a bug in a decoder must fail alone, not
// end the process: imports decode on goroutines nothing else recovers.
func caught(err *error) {
	if p := recover(); p != nil {
		slog.Error("image decoder panicked", "panic", p, "stack", string(debug.Stack()))
		*err = fmt.Errorf("%w (%v)", ErrDecoder, p)
	}
}

// DecodeConfig reads the image dimensions (before orientation) from r.
func DecodeConfig(f Format, r io.Reader) (w, h int, err error) {
	defer caught(&err)
	var c image.Config
	switch f {
	case JPEG:
		c, err = jpeg.DecodeConfig(r)
	case PNG:
		c, err = png.DecodeConfig(r)
	case GIF:
		c, err = gif.DecodeConfig(r)
	case WebP:
		c, err = webp.DecodeConfig(r)
	case BMP:
		c, err = bmp.DecodeConfig(r)
	case TIFF:
		c, err = tiff.DecodeConfig(r)
	default:
		return 0, 0, fmt.Errorf("unsupported format %q", f)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("reading %s header: %w", f, err)
	}
	if c.Width <= 0 || c.Height <= 0 {
		return 0, 0, fmt.Errorf("%s has invalid dimensions %dx%d", f, c.Width, c.Height)
	}
	if int64(c.Width)*int64(c.Height) > MaxPixels {
		return 0, 0, fmt.Errorf("%w (%dx%d)", ErrTooLarge, c.Width, c.Height)
	}
	return c.Width, c.Height, nil
}

// Decode decodes the image (first frame for animations), without applying
// orientation.
func Decode(f Format, b []byte) (img image.Image, err error) {
	defer caught(&err)
	if _, _, err := DecodeConfig(f, bytes.NewReader(b)); err != nil {
		return nil, err
	}
	r := bytes.NewReader(b)
	switch f {
	case JPEG:
		img, err = decodeJPEG(b)
	case PNG:
		img, err = png.Decode(r)
	case GIF:
		img, err = gif.Decode(r)
	case WebP:
		img, err = webp.Decode(r)
		if err != nil {
			if frame := webpFirstFrame(b); frame != nil {
				img, err = webp.Decode(bytes.NewReader(frame))
			}
		}
		if err == nil {
			img = vp8RGB(img)
		}
	case BMP:
		img, err = bmp.Decode(r)
	case TIFF:
		img, err = tiff.Decode(r)
	default:
		return nil, fmt.Errorf("unsupported format %q", f)
	}
	if err != nil {
		return nil, fmt.Errorf("decoding %s: %w", f, err)
	}
	return img, nil
}

// decodeJPEG decodes with jpegn, which is two to three times as fast as the
// standard library. It leaves to the standard library what it might get
// wrong: CMYK, whose inversion differs between decoders, and files that were
// cut short, for which jpegn makes up the rest instead of reporting it.
func decodeJPEG(b []byte) (image.Image, error) {
	c, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if c.ColorModel != color.CMYKModel && jpegComplete(b) {
		if img, err := jpegn.Decode(bytes.NewReader(b)); err == nil && img.Bounds() == image.Rect(0, 0, c.Width, c.Height) {
			return img, nil
		}
	}
	return jpeg.Decode(bytes.NewReader(b))
}

// jpegComplete reports whether the picture's data ends with the marker that
// says so.
func jpegComplete(b []byte) bool {
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		m := b[i+1]
		if m == 0xFF || m == 0x01 || 0xD0 <= m && m <= 0xD8 { // fill byte, or a marker alone
			i++
			if m != 0xFF {
				i++
			}
			continue
		}
		if m == 0xDA { // the scan: a 0xFF byte in it is followed by 0
			return bytes.Contains(b[i:], []byte{0xFF, 0xD9})
		}
		i += 2 + int(b[i+2])<<8 + int(b[i+3])
	}
	return false
}

// webpFirstFrame rebuilds the first frame of an animated WebP as a still
// WebP file, since x/image/webp does not decode animations. It returns nil
// if b is not an animated WebP.
func webpFirstFrame(b []byte) []byte {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil
	}
	for i := 12; i+8 <= len(b); {
		typ := string(b[i : i+4])
		n := int(binary.LittleEndian.Uint32(b[i+4:]))
		if n < 0 || i+8+n > len(b) {
			return nil
		}
		if typ == "ANMF" && n >= 16 {
			frame := b[i+8 : i+8+n]
			fw := 1 + (int(frame[6]) | int(frame[7])<<8 | int(frame[8])<<16) // stored minus one
			fh := 1 + (int(frame[9]) | int(frame[10])<<8 | int(frame[11])<<16)
			var alph, bits []byte
			var bitsType string
			for j := 16; j+8 <= len(frame); {
				st := string(frame[j : j+4])
				sn := int(binary.LittleEndian.Uint32(frame[j+4:]))
				if sn < 0 || j+8+sn > len(frame) {
					return nil
				}
				// The last chunk may lack its padding byte.
				chunk := frame[j:min(j+8+sn+sn&1, len(frame))]
				switch st {
				case "ALPH":
					alph = chunk
				case "VP8 ", "VP8L":
					bits, bitsType = chunk, st
				}
				j += 8 + sn + sn&1
			}
			if bits == nil {
				return nil
			}
			var body bytes.Buffer
			body.WriteString("WEBP")
			if bitsType == "VP8 " && alph != nil {
				vp8x := make([]byte, 18)
				copy(vp8x, "VP8X")
				binary.LittleEndian.PutUint32(vp8x[4:], 10)
				vp8x[8] = 1 << 4 // alpha
				put24(vp8x[12:], fw)
				put24(vp8x[15:], fh)
				body.Write(vp8x)
				body.Write(alph)
				if len(alph)%2 == 1 {
					body.WriteByte(0)
				}
			}
			body.Write(bits)
			if body.Len()%2 == 1 {
				body.WriteByte(0)
			}
			out := make([]byte, 8, 8+body.Len())
			copy(out, "RIFF")
			binary.LittleEndian.PutUint32(out[4:], uint32(body.Len()))
			return append(out, body.Bytes()...)
		}
		i += 8 + n + n&1
	}
	return nil
}

func put24(b []byte, v int) {
	v--
	b[0], b[1], b[2] = byte(v), byte(v>>8), byte(v>>16)
}

// vp8RGB converts the planes of a lossy WebP to RGB. VP8 stores BT.601
// "studio range" YUV (Y 16..235), as browsers decode it, while Go's YCbCr
// types assume the full range of JPEG; read as such, colours lose contrast.
// Chroma is upsampled the way libwebp's "fancy" upsampler does it.
func vp8RGB(img image.Image) image.Image {
	var yc *image.YCbCr
	var alpha []uint8
	var astride int
	switch m := img.(type) {
	case *image.YCbCr:
		yc = m
	case *image.NYCbCrA:
		yc, alpha, astride = &m.YCbCr, m.A, m.AStride
	default:
		return img
	}
	if yc.SubsampleRatio != image.YCbCrSubsampleRatio420 {
		return img
	}
	b := yc.Rect
	w, h := b.Dx(), b.Dy()
	cw, ch := (w+1)/2, (h+1)/2
	// chroma returns the 9-3-3-1 weighted chroma for luma pixel (x, y).
	chroma := func(plane []uint8, x, y int) int {
		cx, cy := x/2, y/2
		nx, ny := cx-1, cy-1
		if x%2 == 1 {
			nx = cx + 1
		}
		if y%2 == 1 {
			ny = cy + 1
		}
		nx, ny = min(max(nx, 0), cw-1), min(max(ny, 0), ch-1)
		at := func(i, j int) int { return int(plane[j*yc.CStride+i]) }
		return (9*at(cx, cy) + 3*at(nx, cy) + 3*at(cx, ny) + at(nx, ny) + 8) >> 4
	}
	clamp := func(v int) uint8 { return uint8(min(max(v, 0), 255)) }
	rgb := func(dst []uint8, x, y int) {
		c := 298 * (int(yc.Y[y*yc.YStride+x]) - 16)
		d := chroma(yc.Cb, x, y) - 128
		e := chroma(yc.Cr, x, y) - 128
		dst[0] = clamp((c + 409*e + 128) >> 8)
		dst[1] = clamp((c - 100*d - 208*e + 128) >> 8)
		dst[2] = clamp((c + 516*d + 128) >> 8)
	}
	if alpha == nil {
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			row := out.Pix[y*out.Stride:]
			for x := 0; x < w; x++ {
				rgb(row[4*x:], x, y)
				row[4*x+3] = 255
			}
		}
		return out
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := out.Pix[y*out.Stride:]
		for x := 0; x < w; x++ {
			rgb(row[4*x:], x, y)
			row[4*x+3] = alpha[y*astride+x]
		}
	}
	return out
}
