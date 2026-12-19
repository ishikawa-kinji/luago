package ui

import (
	"testing"

	"luago/internal/modules/canvas"
)

func TestComputeLayoutVBoxAndFlex(t *testing.T) {
	header := &Widget{Kind: KindLabel, Height: 30, Visible: true}
	hidden := &Widget{Kind: KindLabel, Height: 50, Visible: false}
	body := &Widget{Kind: KindCanvas, Flex: 1, Visible: true, Canvas: canvas.New(10, 10)}
	footer := &Widget{Kind: KindButton, Height: 40, Visible: true}

	root := &Widget{
		Kind:     KindVBox,
		Padding:  10,
		Spacing:  10,
		Visible:  true,
		Children: []*Widget{header, hidden, body, footer},
	}

	ComputeLayout(root, 0, 0, 300, 260)

	// Inner height = 240; 3 visible items -> 2*10=20 spacing; fixed = 30+40=70; flex body = 150
	if header.Bounds != (Rect{10, 10, 280, 30}) {
		t.Fatalf("header bounds = %+v", header.Bounds)
	}
	if body.Bounds != (Rect{10, 50, 280, 150}) {
		t.Fatalf("body bounds = %+v", body.Bounds)
	}
	if footer.Bounds != (Rect{10, 210, 280, 40}) {
		t.Fatalf("footer bounds = %+v", footer.Bounds)
	}
	if body.Canvas.Width() != 280 || body.Canvas.Height() != 150 || !body.Dirty {
		t.Fatalf("expected canvas resized to 280x150 & dirty, got %dx%d dirty=%v",
			body.Canvas.Width(), body.Canvas.Height(), body.Dirty)
	}
}

func TestComputeLayoutHBoxAndAlign(t *testing.T) {
	a := &Widget{Kind: KindButton, Width: 80, Height: 30, Visible: true, Align: "center"}
	b := &Widget{Kind: KindSpacer, Flex: 1, Visible: true}
	c := &Widget{Kind: KindButton, Width: 100, Height: 30, Visible: true, Align: "end"}

	row := &Widget{
		Kind:     KindHBox,
		Padding:  5,
		Spacing:  5,
		Visible:  true,
		Children: []*Widget{a, b, c},
	}

	ComputeLayout(row, 0, 0, 400, 100)

	// Inner width = 390; spacing = 10; fixed = 180; spacer = 200
	if a.Bounds != (Rect{5, 35, 80, 30}) {
		t.Fatalf("a bounds = %+v", a.Bounds)
	}
	if b.Bounds != (Rect{90, 5, 200, 90}) {
		t.Fatalf("b bounds = %+v", b.Bounds)
	}
	if c.Bounds != (Rect{295, 65, 100, 30}) {
		t.Fatalf("c bounds = %+v", c.Bounds)
	}
}
