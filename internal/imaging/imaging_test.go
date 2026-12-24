package imaging

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"reflect"
	"testing"

	"github.com/gen2brain/jpegn"

	"photobag/internal/testimg"
)

func mustProcess(t *testing.T, b []byte) *Result {
	t.Helper()
	f, reason := Sniff(b[:min(len(b), SniffLen)], "x")
	if f == "" {
		t.Fatalf("sniff failed: %s", reason)
	}
	r, err := Process(f, b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func fpOf(t *testing.T, b []byte) Fingerprint { return mustProcess(t, b).Fingerprint }

func TestSniff(t *testing.T) {
	scene := testimg.Scene(1, 40, 30)
	cases := []struct {
		name string
		data []byte
		want Format
	}{
		{"a.jpg", testimg.JPEG(scene, 90, testimg.EXIF{}), JPEG},
		{"a.png", testimg.PNG(scene, testimg.EXIF{}), PNG},
		{"a.heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), ""},
		{"a.nef", []byte("MM\x00*\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00"), ""},
		{"a.cr2", []byte("II*\x00\x10\x00\x00\x00CR\x02\x00\x00\x00\x00\x00"), ""},
		{"notes.txt", []byte("hello world, this is text"), ""},
		{"fake.jpg", []byte("hello world, this is text"), ""},
	}
	for _, c := range cases {
		got, reason := Sniff(c.data[:min(len(c.data), SniffLen)], c.name)
		if got != c.want {
			t.Errorf("%s: got %q (%s), want %q", c.name, got, reason, c.want)
		}
		if got == "" && reason == "" {
			t.Errorf("%s: missing reason", c.name)
		}
	}
}

func TestEXIFMetadata(t *testing.T) {
	scene := testimg.Scene(2, 40, 30)
	e := testimg.EXIF{Orientation: 6, DateTime: "2019:07:04 15:22:10", Offset: "+02:00"}
	for _, tc := range []struct {
		f Format
		b []byte
	}{
		{JPEG, testimg.JPEG(scene, 90, e)},
		{PNG, testimg.PNG(scene, e)},
	} {
		m := ReadMeta(tc.f, tc.b)
		if m.Orientation != 6 || m.TakenAt != "2019-07-04T15:22:10" || m.TakenOffset != "+02:00" {
			t.Errorf("%s: got %+v", tc.f, m)
		}
	}
	if m := ReadMeta(JPEG, testimg.JPEG(scene, 90, testimg.EXIF{})); m.Orientation != 1 || m.TakenAt != "" {
		t.Errorf("no exif: got %+v", m)
	}
}

func near(a, b uint8) bool { return int(a)-int(b) < 12 && int(b)-int(a) < 12 }

func TestAllOrientations(t *testing.T) {
	// A display image with a distinct colour in each quadrant.
	display := image.NewRGBA(image.Rect(0, 0, 60, 40))
	quad := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255}}
	for y := 0; y < 40; y++ {
		for x := 0; x < 60; x++ {
			q := 0
			if x >= 30 {
				q++
			}
			if y >= 20 {
				q += 2
			}
			display.SetRGBA(x, y, quad[q])
		}
	}
	for o := 1; o <= 8; o++ {
		stored := testimg.Transform(display, testimg.Inverse(o))
		for _, enc := range []struct {
			f Format
			b []byte
		}{
			{PNG, testimg.PNG(stored, testimg.EXIF{Orientation: o})},
			{JPEG, testimg.JPEG(stored, 95, testimg.EXIF{Orientation: o})},
		} {
			r, err := Process(enc.f, enc.b)
			if err != nil {
				t.Fatal(err)
			}
			if r.Width != 60 || r.Height != 40 {
				t.Errorf("o=%d %s: display size %dx%d, want 60x40", o, enc.f, r.Width, r.Height)
			}
			work, err := Working(enc.f, enc.b)
			if err != nil {
				t.Fatal(err)
			}
			for _, pt := range []struct {
				x, y, q int
			}{{5, 5, 0}, {55, 5, 1}, {5, 35, 2}, {55, 35, 3}} {
				c := work.RGBAAt(pt.x, pt.y)
				w := quad[pt.q]
				if !near(c.R, w.R) || !near(c.G, w.G) || !near(c.B, w.B) {
					t.Errorf("o=%d %s: pixel (%d,%d) = %v, want %v", o, enc.f, pt.x, pt.y, c, w)
				}
			}
		}
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	return testimg.Fixture(name)
}

func TestFixtureFormats(t *testing.T) {
	for _, name := range []string{
		"still_lossy.webp", "still_lossless.webp", "alpha_lossy.webp", "alpha_lossless.webp",
		"animated.webp", "animated_alpha.webp", "orient6.webp", "orient6.tif", "plain.tif", "plain.bmp",
	} {
		t.Run(name, func(t *testing.T) {
			r := mustProcess(t, readFixture(t, name))
			if r.Width != 64 || r.Height != 48 {
				t.Fatalf("display size %dx%d, want 64x48", r.Width, r.Height)
			}
			if len(r.Thumb) == 0 {
				t.Fatal("no thumbnail")
			}
			b := readFixture(t, name)
			f, _ := Sniff(b[:SniffLen], name)
			work, err := Working(f, b)
			if err != nil {
				t.Fatal(err)
			}
			// The black marker must end up in the top-left corner.
			if c := work.RGBAAt(2, 2); c.R > 40 || c.G > 40 || c.B > 40 {
				if name[:5] != "alpha" { // alpha fixtures fade the marker to the matte
					t.Errorf("top-left pixel %v, want black", c)
				}
			}
		})
	}
	if m := ReadMeta(WebP, readFixture(t, "orient6.webp")); m.Orientation != 6 {
		t.Errorf("webp EXIF orientation = %d", m.Orientation)
	}
	if webpFirstFrame(readFixture(t, "animated.webp")) == nil {
		t.Error("animated.webp should be recognised as animated")
	}
}

func TestGIFFirstFrame(t *testing.T) {
	pal := color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}}
	a := image.NewPaletted(image.Rect(0, 0, 20, 10), pal)
	b := image.NewPaletted(image.Rect(0, 0, 20, 10), pal)
	for i := range b.Pix {
		b.Pix[i] = 1
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{a, b}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	work, err := Working(GIF, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if c := work.RGBAAt(5, 5); c.R != 0 {
		t.Errorf("expected first (black) frame, got %v", c)
	}
}

func TestSimilarityRobustness(t *testing.T) {
	orig := testimg.Scene(42, 1600, 1200)
	base := fpOf(t, testimg.JPEG(orig, 92, testimg.EXIF{}))

	variants := map[string][]byte{
		"reencoded q50": testimg.JPEG(orig, 50, testimg.EXIF{}),
		"resized 50%":   testimg.JPEG(testimg.Resize(orig, 800, 600), 85, testimg.EXIF{}),
		"resized 20%":   testimg.JPEG(testimg.Resize(orig, 320, 240), 85, testimg.EXIF{}),
		"brighter":      testimg.JPEG(testimg.Brighten(orig, 12), 90, testimg.EXIF{}),
		"png":           testimg.PNG(orig, testimg.EXIF{}),
	}
	for name, b := range variants {
		fp := fpOf(t, b)
		s := Similarity(&base, &fp)
		t.Logf("%-14s ham=%2d dE=%5.2f sim=%.3f", name, Hamming(base.PHash, fp.PHash), ColorDistance(&base.Color, &fp.Color), s)
		if s < 0.85 {
			t.Errorf("%s: similarity %.3f too low for a near-duplicate", name, s)
		}
	}

	var maxOther float64
	for seed := uint64(100); seed < 140; seed++ {
		fp := fpOf(t, testimg.JPEG(testimg.Scene(seed, 400, 300), 85, testimg.EXIF{}))
		maxOther = max(maxOther, Similarity(&base, &fp))
	}
	t.Logf("max similarity to unrelated scenes: %.3f", maxOther)
	if maxOther > 0.7 {
		t.Errorf("unrelated scenes too similar: %.3f", maxOther)
	}
}

func TestFlatImagesNeedColourMatch(t *testing.T) {
	sky := fpOf(t, testimg.JPEG(testimg.Flat(1, 400, 300, color.RGBA{120, 170, 230, 255}), 90, testimg.EXIF{}))
	sky2 := fpOf(t, testimg.JPEG(testimg.Flat(2, 400, 300, color.RGBA{120, 170, 230, 255}), 90, testimg.EXIF{}))
	black := fpOf(t, testimg.JPEG(testimg.Flat(3, 400, 300, color.RGBA{5, 5, 5, 255}), 90, testimg.EXIF{}))
	if sky.ACEnergy >= FlatEnergy {
		t.Fatalf("flat sky energy %.2f not below FlatEnergy", sky.ACEnergy)
	}
	scene := fpOf(t, testimg.JPEG(testimg.Scene(9, 400, 300), 90, testimg.EXIF{}))
	if scene.ACEnergy < FlatEnergy {
		t.Fatalf("scene energy %.2f unexpectedly flat", scene.ACEnergy)
	}
	if s := Similarity(&sky, &black); s > 0.5 {
		t.Errorf("sky vs black frame similarity %.3f", s)
	}
	if s := Similarity(&sky, &scene); s > 0.5 {
		t.Errorf("sky vs textured scene similarity %.3f", s)
	}
	// Re-encoded or resized copies of a flat image must still match, even
	// though their pHash bits are mostly noise.
	img := testimg.Flat(1, 1200, 900, color.RGBA{120, 170, 230, 255})
	q95 := fpOf(t, testimg.JPEG(img, 95, testimg.EXIF{}))
	for name, b := range map[string][]byte{
		"q60":     testimg.JPEG(img, 60, testimg.EXIF{}),
		"resized": testimg.JPEG(testimg.Resize(img, 600, 450), 80, testimg.EXIF{}),
	} {
		fp := fpOf(t, b)
		if s := Similarity(&q95, &fp); s < 0.9 {
			t.Errorf("flat %s copy similarity %.3f (ham=%d)", name, s, Hamming(q95.PHash, fp.PHash))
		}
	}
	t.Logf("sky vs sky2 sim=%.3f", Similarity(&sky, &sky2))
}

func TestDownscaleNeverUpscales(t *testing.T) {
	small := testimg.Scene(5, 100, 50)
	out := Downscale(small, 1024)
	if out.Rect.Dx() != 100 || out.Rect.Dy() != 50 {
		t.Fatalf("got %v", out.Rect)
	}
	big := testimg.Scene(5, 5000, 1000)
	out = Downscale(big, 1024)
	if out.Rect.Dx() != 1024 || out.Rect.Dy() != 205 {
		t.Fatalf("got %v", out.Rect)
	}
}

func BenchmarkProcess12MP(b *testing.B) {
	data := testimg.JPEG(testimg.Scene(7, 4000, 3000), 90, testimg.EXIF{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Process(JPEG, data); err != nil {
			b.Fatal(err)
		}
	}
}

// paddedChunk is a RIFF chunk, without the padding byte when pad is false.
func paddedChunk(typ string, data []byte, pad bool) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(typ), uint32(len(data)))
	b = append(b, data...)
	if pad && len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

// animatedWebP wraps one frame's chunks in an animated WebP file whose
// slice has no spare capacity, as a file read from disk or the bag may have.
func animatedWebP(w, h int, frameChunks []byte) []byte {
	anmf := make([]byte, 16)
	put24(anmf[6:], w)
	put24(anmf[9:], h)
	vp8x := make([]byte, 10)
	vp8x[0] = 1 << 1 // animation
	put24(vp8x[4:], w)
	put24(vp8x[7:], h)
	body := append([]byte("WEBP"), paddedChunk("VP8X", vp8x, true)...)
	body = append(body, paddedChunk("ANIM", make([]byte, 6), true)...)
	body = append(body, paddedChunk("ANMF", append(anmf, frameChunks...), false)...)
	b := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
	b = append(b, body...)
	return b[:len(b):len(b)]
}

// The last chunk of an animation frame may lack its padding byte; that used
// to panic, which ended the whole program during an import.
func TestAnimatedWebPWithoutPadding(t *testing.T) {
	still := readFixture(t, "still_lossy.webp")
	if string(still[12:16]) != "VP8 " {
		t.Fatalf("fixture starts with %q", still[12:16])
	}
	vp8 := still[20 : 20+binary.LittleEndian.Uint32(still[16:])]
	if len(vp8)%2 == 0 {
		vp8 = append(bytes.Clone(vp8), 0) // trailing bytes are ignored
	}
	r, err := Process(WebP, animatedWebP(64, 48, paddedChunk("VP8 ", vp8, false)))
	if err != nil || r.Width != 64 || r.Height != 48 {
		t.Fatalf("a good frame without padding: %+v %v", r, err)
	}
	junk := animatedWebP(64, 48, paddedChunk("VP8 ", []byte("junk!"), false))
	if _, err := Process(WebP, junk); err == nil {
		t.Error("junk was decoded")
	}
	for n := range junk {
		Process(WebP, junk[:n:n])
	}
}

// A lossy frame with transparency needs its size in the rebuilt header.
func TestAnimatedWebPLossyAlpha(t *testing.T) {
	still := readFixture(t, "alpha_lossy.webp")
	want, err := Working(WebP, still)
	if err != nil {
		t.Fatal(err)
	}
	var chunks []byte
	for i := 12; i+8 <= len(still); {
		n := int(binary.LittleEndian.Uint32(still[i+4:]))
		if typ := string(still[i : i+4]); typ == "ALPH" || typ == "VP8 " {
			chunks = append(chunks, paddedChunk(typ, still[i+8:i+8+n], true)...)
		}
		i += 8 + n + n&1
	}
	got, err := Working(WebP, animatedWebP(64, 48, chunks))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != want.Bounds() || !bytes.Equal(got.Pix, want.Pix) {
		t.Error("the first frame differs from the same image as a still")
	}
}

// The fast decoder must give the standard library's picture, and leave to
// it what is damaged.
func TestJPEGDecoders(t *testing.T) {
	src := testimg.Scene(4, 200, 150)
	files := map[string][]byte{"baseline": testimg.JPEG(src, 90, testimg.EXIF{Orientation: 6})}
	for name, o := range map[string]jpegn.EncodeOptions{
		"progressive": {Quality: 88, Progressive: true},
		"444":         {Quality: 90, Subsampling: jpegn.Subsample444},
		"422":         {Quality: 90, Subsampling: jpegn.Subsample422},
		"grey":        {Quality: 90, Subsampling: jpegn.SubsampleGray},
	} {
		var buf bytes.Buffer
		if err := jpegn.Encode(&buf, src, &o); err != nil {
			t.Fatal(err)
		}
		files[name] = buf.Bytes()
	}
	for name, b := range files {
		if !jpegComplete(b) {
			t.Errorf("%s: taken for incomplete", name)
		}
		want, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(JPEG, b)
		if err != nil || got.Bounds() != want.Bounds() || reflect.TypeOf(got) != reflect.TypeOf(want) {
			t.Fatalf("%s: %T %v, want %T", name, got, err, want)
		}
		worst := 0
		for y := range want.Bounds().Dy() {
			for x := range want.Bounds().Dx() {
				w, g := color.RGBAModel.Convert(want.At(x, y)).(color.RGBA), color.RGBAModel.Convert(got.At(x, y)).(color.RGBA)
				for _, p := range [][2]uint8{{w.R, g.R}, {w.G, g.G}, {w.B, g.B}} {
					worst = max(worst, max(int(p[0])-int(p[1]), int(p[1])-int(p[0])))
				}
			}
		}
		if worst > 4 {
			t.Errorf("%s: a pixel differs by %d", name, worst)
		}
		// A file cut short is refused, as before, not made up.
		if _, err := Decode(JPEG, b[:len(b)*2/3]); err == nil {
			t.Errorf("%s: a truncated file was decoded", name)
		}
		for n := range len(b) {
			if n%37 == 0 {
				broken := bytes.Clone(b)
				broken[n] ^= 0x55
				Decode(JPEG, broken) // must not panic or hang
			}
		}
	}
}

func TestCaughtTurnsPanicsIntoErrors(t *testing.T) {
	err := func() (err error) {
		defer caught(&err)
		var b []byte
		_ = b[len(b)]
		return nil
	}()
	if !errors.Is(err, ErrDecoder) {
		t.Errorf("got %v", err)
	}
}
