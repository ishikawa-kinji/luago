package canvas

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

// TypeName is the Lua userdata metatable name for Canvas instances.
const TypeName = "luago.canvas"

// Canvas is a pure Go RGBA software 2D drawing surface.
type Canvas struct {
	img       *image.RGBA
	width     int
	height    int
	clip      image.Rectangle
	curColor  color.RGBA
	lineWidth int
	version   uint64
}

// New creates a new transparent Canvas of the given dimensions.
func New(width, height int) *Canvas {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	rect := image.Rect(0, 0, width, height)
	return &Canvas{
		img:       image.NewRGBA(rect),
		width:     width,
		height:    height,
		clip:      rect,
		curColor:  color.RGBA{R: 255, G: 255, B: 255, A: 255},
		lineWidth: 1,
	}
}

func fromImage(src image.Image) *Canvas {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	c := New(w, h)
	draw.Draw(c.img, c.img.Bounds(), src, b.Min, draw.Src)
	return c
}

// Width returns the canvas width in pixels.
func (c *Canvas) Width() int { return c.width }

// Height returns the canvas height in pixels.
func (c *Canvas) Height() int { return c.height }

// Version returns a monotonically increasing mutation counter for texture caching.
func (c *Canvas) Version() uint64 { return c.version }

// RGBA returns the underlying RGBA image buffer.
func (c *Canvas) RGBA() *image.RGBA { return c.img }

// Resize resizes the canvas, preserving overlapping top-left pixel contents.
func (c *Canvas) Resize(width, height int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if width == c.width && height == c.height {
		return
	}
	newRect := image.Rect(0, 0, width, height)
	newImg := image.NewRGBA(newRect)
	overlap := c.img.Bounds().Intersect(newRect)
	if !overlap.Empty() {
		draw.Draw(newImg, overlap, c.img, overlap.Min, draw.Src)
	}
	c.img = newImg
	c.width = width
	c.height = height
	c.clip = newRect
	c.version++
}

// CopyBGRA copies the RGBA pixels into dst in BGRA order (for Win32 top-down DIBs).
func (c *Canvas) CopyBGRA(dst []byte) {
	src := c.img.Pix
	n := len(src)
	if len(dst) < n {
		n = len(dst)
	}
	for i := 0; i+3 < n; i += 4 {
		dst[i] = src[i+2]   // B
		dst[i+1] = src[i+1] // G
		dst[i+2] = src[i]   // R
		dst[i+3] = src[i+3] // A
	}
}

func (c *Canvas) blendPixel(x, y int, col color.RGBA) {
	if x < c.clip.Min.X || x >= c.clip.Max.X || y < c.clip.Min.Y || y >= c.clip.Max.Y {
		return
	}
	off := y*c.img.Stride + x*4
	if col.A == 255 {
		c.img.Pix[off] = col.R
		c.img.Pix[off+1] = col.G
		c.img.Pix[off+2] = col.B
		c.img.Pix[off+3] = 255
		return
	}
	if col.A == 0 {
		return
	}
	sa := float64(col.A) / 255.0
	da := float64(c.img.Pix[off+3]) / 255.0
	outA := sa + da*(1.0-sa)
	if outA <= 0 {
		return
	}
	c.img.Pix[off] = uint8((float64(col.R)*sa + float64(c.img.Pix[off])*da*(1.0-sa)) / outA)
	c.img.Pix[off+1] = uint8((float64(col.G)*sa + float64(c.img.Pix[off+1])*da*(1.0-sa)) / outA)
	c.img.Pix[off+2] = uint8((float64(col.B)*sa + float64(c.img.Pix[off+2])*da*(1.0-sa)) / outA)
	c.img.Pix[off+3] = uint8(outA * 255.0)
}

func (c *Canvas) Clear(col color.RGBA) {
	c.version++
	for y := 0; y < c.height; y++ {
		off := y * c.img.Stride
		for x := 0; x < c.width; x++ {
			c.img.Pix[off] = col.R
			c.img.Pix[off+1] = col.G
			c.img.Pix[off+2] = col.B
			c.img.Pix[off+3] = col.A
			off += 4
		}
	}
}

func (c *Canvas) SetPixel(x, y int, col color.RGBA) {
	c.blendPixel(x, y, col)
	c.version++
}

func (c *Canvas) GetPixel(x, y int) color.RGBA {
	if x < 0 || x >= c.width || y < 0 || y >= c.height {
		return color.RGBA{}
	}
	off := y*c.img.Stride + x*4
	return color.RGBA{
		R: c.img.Pix[off],
		G: c.img.Pix[off+1],
		B: c.img.Pix[off+2],
		A: c.img.Pix[off+3],
	}
}

func (c *Canvas) FillRect(x, y, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	c.version++
	r := image.Rect(x, y, x+w, y+h).Intersect(c.clip)
	if r.Empty() {
		return
	}
	col := c.curColor
	if col.A == 255 {
		for py := r.Min.Y; py < r.Max.Y; py++ {
			off := py*c.img.Stride + r.Min.X*4
			for px := r.Min.X; px < r.Max.X; px++ {
				c.img.Pix[off] = col.R
				c.img.Pix[off+1] = col.G
				c.img.Pix[off+2] = col.B
				c.img.Pix[off+3] = 255
				off += 4
			}
		}
		return
	}
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			c.blendPixel(px, py, col)
		}
	}
}

func (c *Canvas) StrokeRect(x, y, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	t := c.lineWidth
	if t < 1 {
		t = 1
	}
	c.FillRect(x, y, w, t)
	c.FillRect(x, y+h-t, w, t)
	c.FillRect(x, y+t, t, h-2*t)
	c.FillRect(x+w-t, y+t, t, h-2*t)
}

func (c *Canvas) FillRoundedRect(x, y, w, h, radius int) {
	if w <= 0 || h <= 0 {
		return
	}
	c.version++
	if radius <= 0 {
		c.FillRect(x, y, w, h)
		return
	}
	maxR := w / 2
	if h/2 < maxR {
		maxR = h / 2
	}
	if radius > maxR {
		radius = maxR
	}
	// Center bands
	c.FillRect(x+radius, y, w-2*radius, h)
	c.FillRect(x, y+radius, radius, h-2*radius)
	c.FillRect(x+w-radius, y+radius, radius, h-2*radius)

	r2 := radius * radius
	col := c.curColor
	for dy := 0; dy < radius; dy++ {
		for dx := 0; dx < radius; dx++ {
			ox := radius - 1 - dx
			oy := radius - 1 - dy
			if ox*ox+oy*oy <= r2 {
				c.blendPixel(x+dx, y+dy, col)
				c.blendPixel(x+w-1-dx, y+dy, col)
				c.blendPixel(x+dx, y+h-1-dy, col)
				c.blendPixel(x+w-1-dx, y+h-1-dy, col)
			}
		}
	}
}

func (c *Canvas) FillCircle(cx, cy, r int) {
	if r < 0 {
		return
	}
	c.version++
	if r == 0 {
		c.blendPixel(cx, cy, c.curColor)
		return
	}
	r2 := r * r
	col := c.curColor
	minY := cy - r
	maxY := cy + r
	if minY < c.clip.Min.Y {
		minY = c.clip.Min.Y
	}
	if maxY >= c.clip.Max.Y {
		maxY = c.clip.Max.Y - 1
	}
	for y := minY; y <= maxY; y++ {
		dy := y - cy
		dxMax := int(math.Sqrt(float64(r2 - dy*dy)))
		x0 := cx - dxMax
		x1 := cx + dxMax
		if x0 < c.clip.Min.X {
			x0 = c.clip.Min.X
		}
		if x1 >= c.clip.Max.X {
			x1 = c.clip.Max.X - 1
		}
		for x := x0; x <= x1; x++ {
			c.blendPixel(x, y, col)
		}
	}
}

func (c *Canvas) StrokeCircle(cx, cy, r int) {
	c.version++
	if r <= 0 {
		c.blendPixel(cx, cy, c.curColor)
		return
	}
	col := c.curColor
	x := r
	y := 0
	err := 1 - x
	for x >= y {
		c.blendPixel(cx+x, cy+y, col)
		c.blendPixel(cx+y, cy+x, col)
		c.blendPixel(cx-y, cy+x, col)
		c.blendPixel(cx-x, cy+y, col)
		c.blendPixel(cx-x, cy-y, col)
		c.blendPixel(cx-y, cy-x, col)
		c.blendPixel(cx+y, cy-x, col)
		c.blendPixel(cx+x, cy-y, col)
		y++
		if err < 0 {
			err += 2*y + 1
		} else {
			x--
			err += 2*(y-x) + 1
		}
	}
}

func (c *Canvas) plotBrush(x, y int) {
	if c.lineWidth <= 1 {
		c.blendPixel(x, y, c.curColor)
		return
	}
	half := c.lineWidth / 2
	c.FillRect(x-half, y-half, c.lineWidth, c.lineWidth)
}

func (c *Canvas) DrawLine(x1, y1, x2, y2 int) {
	c.version++
	dx := x2 - x1
	if dx < 0 {
		dx = -dx
	}
	dy := y2 - y1
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x1 < x2 {
		sx = 1
	}
	sy := -1
	if y1 < y2 {
		sy = 1
	}
	err := dx - dy
	for {
		c.plotBrush(x1, y1)
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

func edgeFunc(ax, ay, bx, by, px, py float64) float64 {
	return (px-ax)*(by-ay) - (py-ay)*(bx-ax)
}

func (c *Canvas) FillTriangle(x1, y1, x2, y2, x3, y3 float64) {
	c.version++
	minX := int(math.Floor(math.Min(x1, math.Min(x2, x3))))
	maxX := int(math.Ceil(math.Max(x1, math.Max(x2, x3))))
	minY := int(math.Floor(math.Min(y1, math.Min(y2, y3))))
	maxY := int(math.Ceil(math.Max(y1, math.Max(y2, y3))))

	if minX < c.clip.Min.X {
		minX = c.clip.Min.X
	}
	if maxX >= c.clip.Max.X {
		maxX = c.clip.Max.X - 1
	}
	if minY < c.clip.Min.Y {
		minY = c.clip.Min.Y
	}
	if maxY >= c.clip.Max.Y {
		maxY = c.clip.Max.Y - 1
	}

	area := edgeFunc(x1, y1, x2, y2, x3, y3)
	if area == 0 {
		return
	}
	col := c.curColor
	for py := minY; py <= maxY; py++ {
		fy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fx := float64(px) + 0.5
			w0 := edgeFunc(x2, y2, x3, y3, fx, fy)
			w1 := edgeFunc(x3, y3, x1, y1, fx, fy)
			w2 := edgeFunc(x1, y1, x2, y2, fx, fy)
			if area > 0 {
				if w0 >= 0 && w1 >= 0 && w2 >= 0 {
					c.blendPixel(px, py, col)
				}
			} else {
				if w0 <= 0 && w1 <= 0 && w2 <= 0 {
					c.blendPixel(px, py, col)
				}
			}
		}
	}
}

func (c *Canvas) StrokePolygon(pts [][2]float64) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts); i++ {
		a := pts[i]
		b := pts[(i+1)%len(pts)]
		c.DrawLine(int(math.Round(a[0])), int(math.Round(a[1])), int(math.Round(b[0])), int(math.Round(b[1])))
	}
}

func (c *Canvas) FillPolygon(pts [][2]float64) {
	if len(pts) < 3 {
		return
	}
	c.version++
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	yStart := int(math.Floor(minY))
	yEnd := int(math.Ceil(maxY))
	if yStart < c.clip.Min.Y {
		yStart = c.clip.Min.Y
	}
	if yEnd >= c.clip.Max.Y {
		yEnd = c.clip.Max.Y - 1
	}

	col := c.curColor
	var nodes []float64
	for y := yStart; y <= yEnd; y++ {
		fy := float64(y) + 0.5
		nodes = nodes[:0]
		j := len(pts) - 1
		for i := 0; i < len(pts); i++ {
			yi, yj := pts[i][1], pts[j][1]
			xi, xj := pts[i][0], pts[j][0]
			if (yi < fy && yj >= fy) || (yj < fy && yi >= fy) {
				x := xi + (fy-yi)/(yj-yi)*(xj-xi)
				nodes = append(nodes, x)
			}
			j = i
		}
		sort.Float64s(nodes)
		for i := 0; i+1 < len(nodes); i += 2 {
			x0 := int(math.Ceil(nodes[i]))
			x1 := int(math.Floor(nodes[i+1]))
			if x0 < c.clip.Min.X {
				x0 = c.clip.Min.X
			}
			if x1 >= c.clip.Max.X {
				x1 = c.clip.Max.X - 1
			}
			for x := x0; x <= x1; x++ {
				c.blendPixel(x, y, col)
			}
		}
	}
}

func (c *Canvas) MeasureText(text string, scale int) (int, int) {
	if scale < 1 {
		scale = 1
	}
	if text == "" {
		return 0, 0
	}
	lines := strings.Split(text, "\n")
	maxCols := 0
	for _, line := range lines {
		cols := len([]rune(line))
		if cols > maxCols {
			maxCols = cols
		}
	}
	return maxCols * 8 * scale, len(lines) * 9 * scale
}

func (c *Canvas) DrawText(text string, x, y, scale int) {
	c.version++
	if scale < 1 {
		scale = 1
	}
	cx := x
	cy := y
	col := c.curColor
	for _, r := range text {
		if r == '\n' {
			cx = x
			cy += 9 * scale
			continue
		}
		if r == '\r' {
			continue
		}
		g := glyph8x8(r)
		for row := 0; row < 8; row++ {
			bits := g[row]
			if bits == 0 {
				continue
			}
			for colIdx := 0; colIdx < 8; colIdx++ {
				if (bits & (0x80 >> uint(colIdx))) != 0 {
					if scale == 1 {
						c.blendPixel(cx+colIdx, cy+row, col)
					} else {
						px0 := cx + colIdx*scale
						py0 := cy + row*scale
						for sy := 0; sy < scale; sy++ {
							for sx := 0; sx < scale; sx++ {
								c.blendPixel(px0+sx, py0+sy, col)
							}
						}
					}
				}
			}
		}
		cx += 8 * scale
	}
}

func (c *Canvas) DrawImage(src *Canvas, dx, dy, sx, sy, sw, sh, dw, dh int, flipX, flipY bool, alpha float64) {
	if src == nil || sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 || alpha <= 0 {
		return
	}
	c.version++
	if alpha > 1 {
		alpha = 1
	}
	for y := 0; y < dh; y++ {
		ty := dy + y
		if ty < c.clip.Min.Y || ty >= c.clip.Max.Y {
			continue
		}
		srcY := sy + (y*sh)/dh
		if flipY {
			srcY = sy + sh - 1 - (y*sh)/dh
		}
		if srcY < 0 || srcY >= src.height {
			continue
		}
		for x := 0; x < dw; x++ {
			tx := dx + x
			if tx < c.clip.Min.X || tx >= c.clip.Max.X {
				continue
			}
			srcX := sx + (x*sw)/dw
			if flipX {
				srcX = sx + sw - 1 - (x*sw)/dw
			}
			if srcX < 0 || srcX >= src.width {
				continue
			}
			p := src.GetPixel(srcX, srcY)
			if alpha < 1.0 {
				p.A = uint8(float64(p.A) * alpha)
			}
			c.blendPixel(tx, ty, p)
		}
	}
}

func (c *Canvas) ToPNGBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (c *Canvas) SavePNG(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	encErr := png.Encode(f, c.img)
	closeErr := f.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

// --- Color helpers ---

func clampByte(n float64) uint8 {
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return uint8(n)
}

func parseHexColor(s string) (color.RGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3:
		r, err1 := strconv.ParseUint(strings.Repeat(s[0:1], 2), 16, 8)
		g, err2 := strconv.ParseUint(strings.Repeat(s[1:2], 2), 16, 8)
		b, err3 := strconv.ParseUint(strings.Repeat(s[2:3], 2), 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return color.RGBA{}, fmt.Errorf("invalid hex color '#%s'", s)
		}
		return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
	case 6:
		r, err1 := strconv.ParseUint(s[0:2], 16, 8)
		g, err2 := strconv.ParseUint(s[2:4], 16, 8)
		b, err3 := strconv.ParseUint(s[4:6], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return color.RGBA{}, fmt.Errorf("invalid hex color '#%s'", s)
		}
		return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
	case 8:
		r, err1 := strconv.ParseUint(s[0:2], 16, 8)
		g, err2 := strconv.ParseUint(s[2:4], 16, 8)
		b, err3 := strconv.ParseUint(s[4:6], 16, 8)
		a, err4 := strconv.ParseUint(s[6:8], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return color.RGBA{}, fmt.Errorf("invalid hex color '#%s'", s)
		}
		return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(a)}, nil
	default:
		return color.RGBA{}, fmt.Errorf("invalid hex color '#%s'", s)
	}
}

func colorToTable(L *lua.LState, col color.RGBA) *lua.LTable {
	tbl := L.CreateTable(4, 0)
	tbl.RawSetInt(1, lua.LNumber(col.R))
	tbl.RawSetInt(2, lua.LNumber(col.G))
	tbl.RawSetInt(3, lua.LNumber(col.B))
	tbl.RawSetInt(4, lua.LNumber(col.A))
	return tbl
}

func parseColor(L *lua.LState, idx int) color.RGBA {
	if L.GetTop() < idx {
		L.ArgError(idx, "color expected")
	}
	switch v := L.Get(idx).(type) {
	case lua.LString:
		col, err := parseHexColor(string(v))
		if err != nil {
			L.ArgError(idx, err.Error())
		}
		return col
	case *lua.LTable:
		r := clampByte(float64(lua.LVAsNumber(v.RawGetInt(1))))
		g := clampByte(float64(lua.LVAsNumber(v.RawGetInt(2))))
		b := clampByte(float64(lua.LVAsNumber(v.RawGetInt(3))))
		a := uint8(255)
		if av := v.RawGetInt(4); av != lua.LNil {
			a = clampByte(float64(lua.LVAsNumber(av)))
		}
		return color.RGBA{R: r, G: g, B: b, A: a}
	case lua.LNumber:
		r := clampByte(float64(v))
		g := clampByte(float64(L.CheckNumber(idx + 1)))
		b := clampByte(float64(L.CheckNumber(idx + 2)))
		a := uint8(255)
		if L.GetTop() >= idx+3 && L.Get(idx+3) != lua.LNil {
			a = clampByte(float64(L.CheckNumber(idx + 3)))
		}
		return color.RGBA{R: r, G: g, B: b, A: a}
	default:
		L.ArgError(idx, "color expected (r,g,b[,a], '#hex', or table)")
		return color.RGBA{}
	}
}

func parsePoints(L *lua.LState, idx int) [][2]float64 {
	tbl := L.CheckTable(idx)
	n := tbl.Len()
	if n >= 1 {
		if _, isTbl := tbl.RawGetInt(1).(*lua.LTable); isTbl {
			pts := make([][2]float64, 0, n)
			for i := 1; i <= n; i++ {
				pt, ok := tbl.RawGetInt(i).(*lua.LTable)
				if !ok {
					L.ArgError(idx, "polygon point table expected")
				}
				pts = append(pts, [2]float64{
					float64(lua.LVAsNumber(pt.RawGetInt(1))),
					float64(lua.LVAsNumber(pt.RawGetInt(2))),
				})
			}
			return pts
		}
	}
	pts := make([][2]float64, 0, n/2)
	for i := 1; i+1 <= n; i += 2 {
		pts = append(pts, [2]float64{
			float64(lua.LVAsNumber(tbl.RawGetInt(i))),
			float64(lua.LVAsNumber(tbl.RawGetInt(i + 1))),
		})
	}
	return pts
}

// --- Lua API ---

// ParseColor parses a Lua color value (r,g,b[,a], '#hex', or table) at idx.
func ParseColor(L *lua.LState, idx int) color.RGBA {
	return parseColor(L, idx)
}

// ParsePoints parses a Lua polygon point array (nested {x,y} or flat x,y) at idx.
func ParsePoints(L *lua.LState, idx int) [][2]float64 {
	return parsePoints(L, idx)
}

// EnsureMetatable registers the canvas userdata metatable on L if not already registered.
func EnsureMetatable(L *lua.LState) {
	if L.GetTypeMetatable(TypeName) != lua.LNil {
		return
	}
	mt := L.NewTypeMetatable(TypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		c := Check(L, 1)
		L.Push(lua.LString(fmt.Sprintf("canvas (%dx%d)", c.width, c.height)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"width": func(L *lua.LState) int {
			L.Push(lua.LNumber(Check(L, 1).width))
			return 1
		},
		"height": func(L *lua.LState) int {
			L.Push(lua.LNumber(Check(L, 1).height))
			return 1
		},
		"size": func(L *lua.LState) int {
			c := Check(L, 1)
			L.Push(lua.LNumber(c.width))
			L.Push(lua.LNumber(c.height))
			return 2
		},
		"resize": func(L *lua.LState) int {
			c := Check(L, 1)
			c.Resize(L.CheckInt(2), L.CheckInt(3))
			L.Push(L.Get(1))
			return 1
		},
		"get_pixel": func(L *lua.LState) int {
			c := Check(L, 1)
			p := c.GetPixel(L.CheckInt(2), L.CheckInt(3))
			L.Push(lua.LNumber(p.R))
			L.Push(lua.LNumber(p.G))
			L.Push(lua.LNumber(p.B))
			L.Push(lua.LNumber(p.A))
			return 4
		},
		"set_pixel": func(L *lua.LState) int {
			c := Check(L, 1)
			x := L.CheckInt(2)
			y := L.CheckInt(3)
			col := c.curColor
			if L.GetTop() >= 4 && L.Get(4) != lua.LNil {
				col = parseColor(L, 4)
			}
			c.SetPixel(x, y, col)
			return 0
		},
		"set_color": func(L *lua.LState) int {
			c := Check(L, 1)
			c.curColor = parseColor(L, 2)
			return 0
		},
		"set_line_width": func(L *lua.LState) int {
			c := Check(L, 1)
			w := L.CheckInt(2)
			if w < 1 {
				w = 1
			}
			c.lineWidth = w
			return 0
		},
		"set_clip": func(L *lua.LState) int {
			c := Check(L, 1)
			x := L.CheckInt(2)
			y := L.CheckInt(3)
			w := L.CheckInt(4)
			h := L.CheckInt(5)
			c.clip = image.Rect(x, y, x+w, y+h).Intersect(image.Rect(0, 0, c.width, c.height))
			return 0
		},
		"reset_clip": func(L *lua.LState) int {
			c := Check(L, 1)
			c.clip = image.Rect(0, 0, c.width, c.height)
			return 0
		},
		"clear": func(L *lua.LState) int {
			c := Check(L, 1)
			col := color.RGBA{R: 0, G: 0, B: 0, A: 255}
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				col = parseColor(L, 2)
			}
			c.Clear(col)
			return 0
		},
		"fill_rect": func(L *lua.LState) int {
			c := Check(L, 1)
			c.FillRect(L.CheckInt(2), L.CheckInt(3), L.CheckInt(4), L.CheckInt(5))
			return 0
		},
		"stroke_rect": func(L *lua.LState) int {
			c := Check(L, 1)
			c.StrokeRect(L.CheckInt(2), L.CheckInt(3), L.CheckInt(4), L.CheckInt(5))
			return 0
		},
		"fill_rounded_rect": func(L *lua.LState) int {
			c := Check(L, 1)
			c.FillRoundedRect(L.CheckInt(2), L.CheckInt(3), L.CheckInt(4), L.CheckInt(5), L.CheckInt(6))
			return 0
		},
		"fill_circle": func(L *lua.LState) int {
			c := Check(L, 1)
			c.FillCircle(L.CheckInt(2), L.CheckInt(3), L.CheckInt(4))
			return 0
		},
		"stroke_circle": func(L *lua.LState) int {
			c := Check(L, 1)
			c.StrokeCircle(L.CheckInt(2), L.CheckInt(3), L.CheckInt(4))
			return 0
		},
		"draw_line": func(L *lua.LState) int {
			c := Check(L, 1)
			c.DrawLine(L.CheckInt(2), L.CheckInt(3), L.CheckInt(4), L.CheckInt(5))
			return 0
		},
		"fill_triangle": func(L *lua.LState) int {
			c := Check(L, 1)
			c.FillTriangle(
				float64(L.CheckNumber(2)), float64(L.CheckNumber(3)),
				float64(L.CheckNumber(4)), float64(L.CheckNumber(5)),
				float64(L.CheckNumber(6)), float64(L.CheckNumber(7)),
			)
			return 0
		},
		"stroke_polygon": func(L *lua.LState) int {
			c := Check(L, 1)
			c.StrokePolygon(parsePoints(L, 2))
			return 0
		},
		"fill_polygon": func(L *lua.LState) int {
			c := Check(L, 1)
			c.FillPolygon(parsePoints(L, 2))
			return 0
		},
		"draw_text": func(L *lua.LState) int {
			c := Check(L, 1)
			text := L.CheckString(2)
			x := L.CheckInt(3)
			y := L.CheckInt(4)
			scale := L.OptInt(5, 1)
			c.DrawText(text, x, y, scale)
			return 0
		},
		"measure_text": func(L *lua.LState) int {
			c := Check(L, 1)
			w, h := c.MeasureText(L.CheckString(2), L.OptInt(3, 1))
			L.Push(lua.LNumber(w))
			L.Push(lua.LNumber(h))
			return 2
		},
		"draw_image": func(L *lua.LState) int {
			dst := Check(L, 1)
			src := Check(L, 2)
			dx := L.CheckInt(3)
			dy := L.CheckInt(4)
			sx, sy, sw, sh := 0, 0, src.width, src.height
			dw, dh := src.width, src.height
			flipX, flipY := false, false
			alpha := 1.0
			if L.GetTop() >= 5 && L.Get(5) != lua.LNil {
				opts := L.CheckTable(5)
				if v := opts.RawGetString("sx"); v != lua.LNil {
					sx = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("sy"); v != lua.LNil {
					sy = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("sw"); v != lua.LNil {
					sw = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("sh"); v != lua.LNil {
					sh = int(lua.LVAsNumber(v))
				}
				dw, dh = sw, sh
				if v := opts.RawGetString("w"); v != lua.LNil {
					dw = int(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("h"); v != lua.LNil {
					dh = int(lua.LVAsNumber(v))
				}
				flipX = lua.LVAsBool(opts.RawGetString("flip_x"))
				flipY = lua.LVAsBool(opts.RawGetString("flip_y"))
				if v := opts.RawGetString("alpha"); v != lua.LNil {
					alpha = float64(lua.LVAsNumber(v))
				}
			}
			dst.DrawImage(src, dx, dy, sx, sy, sw, sh, dw, dh, flipX, flipY, alpha)
			return 0
		},
		"save_png": func(L *lua.LState) int {
			c := Check(L, 1)
			if err := c.SavePNG(L.CheckString(2)); err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(lua.LTrue)
			return 1
		},
		"to_png_bytes": func(L *lua.LState) int {
			c := Check(L, 1)
			data, err := c.ToPNGBytes()
			if err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(lua.LString(string(data)))
			return 1
		},
	})
	mt.RawSetString("__index", index)
}

// Wrap wraps a *Canvas as a Lua userdata on L.
func Wrap(L *lua.LState, c *Canvas) *lua.LUserData {
	EnsureMetatable(L)
	ud := L.NewUserData()
	ud.Value = c
	L.SetMetatable(ud, L.GetTypeMetatable(TypeName))
	return ud
}

// Check extracts a *Canvas from the Lua stack at idx.
func Check(L *lua.LState, idx int) *Canvas {
	ud := L.CheckUserData(idx)
	if c, ok := ud.Value.(*Canvas); ok {
		return c
	}
	L.ArgError(idx, "canvas expected")
	return nil
}

// Loader returns the Lua module loader for `require("canvas")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		EnsureMetatable(L)

		mod := L.NewTable()
		L.SetField(mod, "new", L.NewFunction(func(L *lua.LState) int {
			w := L.CheckInt(1)
			h := L.CheckInt(2)
			if w <= 0 || h <= 0 {
				L.ArgError(1, "canvas dimensions must be positive")
			}
			L.Push(Wrap(L, New(w, h)))
			return 1
		}))
		L.SetField(mod, "load_image", L.NewFunction(func(L *lua.LState) int {
			f, err := os.Open(L.CheckString(1))
			if err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			defer f.Close()
			img, _, err := image.Decode(f)
			if err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(Wrap(L, fromImage(img)))
			return 1
		}))
		L.SetField(mod, "load_image_bytes", L.NewFunction(func(L *lua.LState) int {
			raw, ok := buffer.AsBytes(L.CheckAny(1))
			if !ok {
				L.ArgError(1, "string or buffer expected")
			}
			img, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(Wrap(L, fromImage(img)))
			return 1
		}))
		L.SetField(mod, "rgb", L.NewFunction(func(L *lua.LState) int {
			col := color.RGBA{
				R: clampByte(float64(L.CheckNumber(1))),
				G: clampByte(float64(L.CheckNumber(2))),
				B: clampByte(float64(L.CheckNumber(3))),
				A: 255,
			}
			L.Push(colorToTable(L, col))
			return 1
		}))
		L.SetField(mod, "rgba", L.NewFunction(func(L *lua.LState) int {
			col := color.RGBA{
				R: clampByte(float64(L.CheckNumber(1))),
				G: clampByte(float64(L.CheckNumber(2))),
				B: clampByte(float64(L.CheckNumber(3))),
				A: clampByte(float64(L.CheckNumber(4))),
			}
			L.Push(colorToTable(L, col))
			return 1
		}))
		L.SetField(mod, "hex", L.NewFunction(func(L *lua.LState) int {
			col, err := parseHexColor(L.CheckString(1))
			if err != nil {
				L.ArgError(1, err.Error())
			}
			L.Push(colorToTable(L, col))
			return 1
		}))

		L.Push(mod)
		return 1
	}
}
