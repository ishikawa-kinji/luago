package canvas

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestCanvasPrimitivesAndAlpha(t *testing.T) {
	c := New(100, 80)
	c.Clear(color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if p := c.GetPixel(0, 0); p != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("clear pixel = %v", p)
	}

	// Solid rect
	c.curColor = color.RGBA{R: 200, G: 100, B: 50, A: 255}
	c.FillRect(10, 10, 20, 15)
	if p := c.GetPixel(15, 15); p != (color.RGBA{R: 200, G: 100, B: 50, A: 255}) {
		t.Fatalf("rect pixel = %v", p)
	}

	// Alpha blend over black
	c.Clear(color.RGBA{R: 0, G: 0, B: 0, A: 255})
	c.curColor = color.RGBA{R: 200, G: 0, B: 0, A: 128}
	c.FillRect(0, 0, 10, 10)
	blended := c.GetPixel(5, 5)
	if blended.R < 95 || blended.R > 105 || blended.G != 0 || blended.B != 0 {
		t.Fatalf("expected ~100 red after 50%% alpha blend, got %v", blended)
	}

	// Clip rect blocks outside writes
	c.Clear(color.RGBA{R: 0, G: 0, B: 0, A: 255})
	c.clip = c.img.Bounds().Inset(20)
	c.curColor = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	c.FillRect(0, 0, 100, 80)
	if p := c.GetPixel(5, 5); p.R != 0 {
		t.Fatalf("expected clipped pixel to stay black, got %v", p)
	}
	if p := c.GetPixel(50, 40); p.R != 255 {
		t.Fatalf("expected inside-clip pixel to be white, got %v", p)
	}
}

func TestCanvasTextAndBGRAAndPNG(t *testing.T) {
	c := New(160, 64)
	c.Clear(color.RGBA{R: 0, G: 0, B: 0, A: 255})
	c.curColor = color.RGBA{R: 255, G: 128, B: 0, A: 255}

	w, h := c.MeasureText("Hällo", 2)
	if w != 5*8*2 || h != 9*2 {
		t.Fatalf("MeasureText = (%d,%d), want (%d,%d)", w, h, 5*8*2, 9*2)
	}
	c.DrawText("Hällo", 4, 4, 2)

	// Verify CopyBGRA swaps R and B
	bgra := make([]byte, c.Width()*c.Height()*4)
	c.CopyBGRA(bgra)
	nonZero := false
	for i := 0; i+3 < len(bgra); i += 4 {
		if bgra[i+2] == 255 && bgra[i+1] == 128 && bgra[i] == 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatalf("expected orange text pixel in BGRA buffer")
	}

	// PNG round-trip
	raw, err := c.ToPNGBytes()
	if err != nil {
		t.Fatalf("ToPNGBytes failed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	if img.Bounds().Dx() != 160 || img.Bounds().Dy() != 64 {
		t.Fatalf("decoded size = %v, want 160x64", img.Bounds())
	}
}

func TestCanvasBlitAndHexColors(t *testing.T) {
	src := New(4, 4)
	src.Clear(color.RGBA{R: 10, G: 20, B: 30, A: 255})
	src.SetPixel(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})

	dst := New(8, 8)
	dst.Clear(color.RGBA{R: 0, G: 0, B: 0, A: 255})
	dst.DrawImage(src, 0, 0, 0, 0, 4, 4, 4, 4, true, false, 1.0)
	// With flipX, pixel (0,0) lands at (3,0)
	if p := dst.GetPixel(3, 0); p.R != 255 || p.G != 0 {
		t.Fatalf("flipped pixel = %v, want red", p)
	}

	for _, tc := range []struct {
		in   string
		want color.RGBA
	}{
		{"#f00", color.RGBA{255, 0, 0, 255}},
		{"#00ff00", color.RGBA{0, 255, 0, 255}},
		{"#0000ff80", color.RGBA{0, 0, 255, 128}},
	} {
		got, err := parseHexColor(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("parseHexColor(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
}
