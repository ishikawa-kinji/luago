//go:build windows

package window

import (
	"image/color"
	"testing"

	"luago/internal/modules/canvas"
)

func TestGPUKeyMapping(t *testing.T) {
	keys := []string{
		"a", "z", "0", "9",
		"left", "right", "up", "down",
		"space", "enter", "escape", "tab", "backspace",
		"shift", "ctrl", "alt", "f1", "f12",
	}
	for _, name := range keys {
		k, ok := nameToEbitenKey(name)
		if !ok {
			t.Fatalf("missing ebiten key mapping for %q", name)
		}
		if got := ebitenKeyToName(k); got != name {
			t.Fatalf("round-trip key %q -> %v -> %q", name, k, got)
		}
	}
}

func TestCanvasVersionIncrements(t *testing.T) {
	c := canvas.New(16, 16)
	v0 := c.Version()
	c.Clear(color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if c.Version() <= v0 {
		t.Fatalf("expected Version to increment after Clear")
	}
	v1 := c.Version()
	c.FillRect(0, 0, 4, 4)
	if c.Version() <= v1 {
		t.Fatalf("expected Version to increment after FillRect")
	}
}
