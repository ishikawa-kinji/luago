//go:build windows

package window

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/canvas"
)

const gpuCanvasTypeName = "luago.gpu_canvas"

type cachedTexture struct {
	img     *ebiten.Image
	version uint64
}

type gpuCanvas struct {
	screen     *ebiten.Image
	target     *ebiten.Image
	width      int
	height     int
	clip       image.Rectangle
	clipEmpty  bool
	curColor   color.RGBA
	lineWidth  float32
	texCache   map[*canvas.Canvas]cachedTexture
	glyphCache map[rune]*ebiten.Image
}

func newGPUCanvas(width, height int) *gpuCanvas {
	return &gpuCanvas{
		width:      width,
		height:     height,
		clip:       image.Rect(0, 0, width, height),
		curColor:   color.RGBA{R: 255, G: 255, B: 255, A: 255},
		lineWidth:  1,
		texCache:   make(map[*canvas.Canvas]cachedTexture),
		glyphCache: make(map[rune]*ebiten.Image),
	}
}

func (g *gpuCanvas) beginFrame(screen *ebiten.Image) {
	b := screen.Bounds()
	g.screen = screen
	g.width = b.Dx()
	g.height = b.Dy()
	g.clip = b
	g.clipEmpty = false
	g.target = screen
}

func (g *gpuCanvas) colorScale(col color.RGBA) ebiten.ColorScale {
	var cs ebiten.ColorScale
	cs.ScaleWithColor(col)
	return cs
}

func (g *gpuCanvas) getOrUploadTexture(src *canvas.Canvas) *ebiten.Image {
	if cached, ok := g.texCache[src]; ok && cached.version == src.Version() {
		return cached.img
	}
	if old, ok := g.texCache[src]; ok {
		old.img.Deallocate()
	}
	img := ebiten.NewImageFromImage(src.RGBA())
	g.texCache[src] = cachedTexture{img: img, version: src.Version()}
	return img
}

func (g *gpuCanvas) getOrCreateGlyph(r rune) *ebiten.Image {
	if img, ok := g.glyphCache[r]; ok {
		return img
	}
	bits := canvas.Glyph8x8(r)
	rgba := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for row := 0; row < 8; row++ {
		b := bits[row]
		if b == 0 {
			continue
		}
		for col := 0; col < 8; col++ {
			if (b & (0x80 >> uint(col))) != 0 {
				rgba.SetRGBA(col, row, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	img := ebiten.NewImageFromImage(rgba)
	g.glyphCache[r] = img
	return img
}

func (g *gpuCanvas) dispose() {
	for _, ct := range g.texCache {
		ct.img.Deallocate()
	}
	g.texCache = make(map[*canvas.Canvas]cachedTexture)
	for _, gi := range g.glyphCache {
		gi.Deallocate()
	}
	g.glyphCache = make(map[rune]*ebiten.Image)
}

func (g *gpuCanvas) measureText(text string, scale int) (int, int) {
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

func (g *gpuCanvas) drawRoundedRect(x, y, w, h, radius float32) {
	if g.target == nil || g.clipEmpty || w <= 0 || h <= 0 {
		return
	}
	if radius <= 0 {
		vector.FillRect(g.target, x, y, w, h, g.curColor, true)
		return
	}
	maxR := w / 2
	if h/2 < maxR {
		maxR = h / 2
	}
	if radius > maxR {
		radius = maxR
	}
	vector.FillRect(g.target, x+radius, y, w-2*radius, h, g.curColor, false)
	vector.FillRect(g.target, x, y+radius, radius, h-2*radius, g.curColor, false)
	vector.FillRect(g.target, x+w-radius, y+radius, radius, h-2*radius, g.curColor, false)
	vector.FillCircle(g.target, x+radius, y+radius, radius, g.curColor, true)
	vector.FillCircle(g.target, x+w-radius, y+radius, radius, g.curColor, true)
	vector.FillCircle(g.target, x+radius, y+h-radius, radius, g.curColor, true)
	vector.FillCircle(g.target, x+w-radius, y+h-radius, radius, g.curColor, true)
}

func checkGPUCanvas(L *lua.LState, idx int) *gpuCanvas {
	ud := L.CheckUserData(idx)
	if gc, ok := ud.Value.(*gpuCanvas); ok {
		return gc
	}
	L.ArgError(idx, "gpu_canvas expected")
	return nil
}

func registerGPUCanvasMT(L *lua.LState) {
	if L.GetTypeMetatable(gpuCanvasTypeName) != lua.LNil {
		return
	}
	mt := L.NewTypeMetatable(gpuCanvasTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		gc := checkGPUCanvas(L, 1)
		L.Push(lua.LString(fmt.Sprintf("gpu_canvas (%dx%d)", gc.width, gc.height)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"width": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkGPUCanvas(L, 1).width))
			return 1
		},
		"height": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkGPUCanvas(L, 1).height))
			return 1
		},
		"size": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			L.Push(lua.LNumber(gc.width))
			L.Push(lua.LNumber(gc.height))
			return 2
		},
		"set_color": func(L *lua.LState) int {
			checkGPUCanvas(L, 1).curColor = canvas.ParseColor(L, 2)
			return 0
		},
		"set_line_width": func(L *lua.LState) int {
			w := float32(L.CheckNumber(2))
			if w < 1 {
				w = 1
			}
			checkGPUCanvas(L, 1).lineWidth = w
			return 0
		},
		"set_clip": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.screen == nil {
				return 0
			}
			x, y, w, h := L.CheckInt(2), L.CheckInt(3), L.CheckInt(4), L.CheckInt(5)
			r := image.Rect(x, y, x+w, y+h).Intersect(gc.screen.Bounds())
			gc.clip = r
			if r.Empty() {
				gc.clipEmpty = true
				gc.target = nil
			} else {
				gc.clipEmpty = false
				gc.target = gc.screen.SubImage(r).(*ebiten.Image)
			}
			return 0
		},
		"reset_clip": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.screen == nil {
				return 0
			}
			gc.clip = gc.screen.Bounds()
			gc.clipEmpty = false
			gc.target = gc.screen
			return 0
		},
		"clear": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			col := color.RGBA{R: 0, G: 0, B: 0, A: 255}
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				col = canvas.ParseColor(L, 2)
			}
			gc.target.Fill(col)
			return 0
		},
		"set_pixel": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			x := float32(L.CheckNumber(2))
			y := float32(L.CheckNumber(3))
			col := gc.curColor
			if L.GetTop() >= 4 && L.Get(4) != lua.LNil {
				col = canvas.ParseColor(L, 4)
			}
			vector.FillRect(gc.target, x, y, 1, 1, col, false)
			return 0
		},
		"fill_rect": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			vector.FillRect(
				gc.target,
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				float32(L.CheckNumber(5)),
				gc.curColor,
				false,
			)
			return 0
		},
		"stroke_rect": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			vector.StrokeRect(
				gc.target,
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				float32(L.CheckNumber(5)),
				gc.lineWidth,
				gc.curColor,
				false,
			)
			return 0
		},
		"fill_rounded_rect": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			gc.drawRoundedRect(
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				float32(L.CheckNumber(5)),
				float32(L.CheckNumber(6)),
			)
			return 0
		},
		"fill_circle": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			vector.FillCircle(
				gc.target,
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				gc.curColor,
				true,
			)
			return 0
		},
		"stroke_circle": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			vector.StrokeCircle(
				gc.target,
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				gc.lineWidth,
				gc.curColor,
				true,
			)
			return 0
		},
		"draw_line": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			vector.StrokeLine(
				gc.target,
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				float32(L.CheckNumber(5)),
				gc.lineWidth,
				gc.curColor,
				true,
			)
			return 0
		},
		"fill_triangle": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			var p vector.Path
			p.MoveTo(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)))
			p.LineTo(float32(L.CheckNumber(4)), float32(L.CheckNumber(5)))
			p.LineTo(float32(L.CheckNumber(6)), float32(L.CheckNumber(7)))
			p.Close()
			vector.FillPath(gc.target, &p, &vector.FillOptions{
				FillRule: vector.FillRuleEvenOdd,
			}, &vector.DrawPathOptions{
				AntiAlias:  true,
				ColorScale: gc.colorScale(gc.curColor),
			})
			return 0
		},
		"fill_polygon": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			pts := canvas.ParsePoints(L, 2)
			if len(pts) < 3 {
				return 0
			}
			var p vector.Path
			p.MoveTo(float32(pts[0][0]), float32(pts[0][1]))
			for _, pt := range pts[1:] {
				p.LineTo(float32(pt[0]), float32(pt[1]))
			}
			p.Close()
			vector.FillPath(gc.target, &p, &vector.FillOptions{
				FillRule: vector.FillRuleEvenOdd,
			}, &vector.DrawPathOptions{
				AntiAlias:  true,
				ColorScale: gc.colorScale(gc.curColor),
			})
			return 0
		},
		"stroke_polygon": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			pts := canvas.ParsePoints(L, 2)
			if len(pts) < 2 {
				return 0
			}
			var p vector.Path
			p.MoveTo(float32(pts[0][0]), float32(pts[0][1]))
			for _, pt := range pts[1:] {
				p.LineTo(float32(pt[0]), float32(pt[1]))
			}
			p.Close()
			vector.StrokePath(gc.target, &p, &vector.StrokeOptions{
				Width: gc.lineWidth,
			}, &vector.DrawPathOptions{
				AntiAlias:  true,
				ColorScale: gc.colorScale(gc.curColor),
			})
			return 0
		},
		"draw_text": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			text := L.CheckString(2)
			x0 := float64(L.CheckNumber(3))
			y0 := float64(L.CheckNumber(4))
			scale := L.OptInt(5, 1)
			if scale < 1 {
				scale = 1
			}
			fs := float64(scale)
			cx, cy := x0, y0
			cs := gc.colorScale(gc.curColor)
			for _, r := range text {
				if r == '\n' {
					cx = x0
					cy += 9 * fs
					continue
				}
				if r == '\r' {
					continue
				}
				gi := gc.getOrCreateGlyph(r)
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Scale(fs, fs)
				op.GeoM.Translate(cx, cy)
				op.ColorScale = cs
				gc.target.DrawImage(gi, op)
				cx += 8 * fs
			}
			return 0
		},
		"measure_text": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			w, h := gc.measureText(L.CheckString(2), L.OptInt(3, 1))
			L.Push(lua.LNumber(w))
			L.Push(lua.LNumber(h))
			return 2
		},
		"draw_image": func(L *lua.LState) int {
			gc := checkGPUCanvas(L, 1)
			if gc.target == nil || gc.clipEmpty {
				return 0
			}
			src := canvas.Check(L, 2)
			dx := float64(L.CheckNumber(3))
			dy := float64(L.CheckNumber(4))

			tex := gc.getOrUploadTexture(src)
			sx, sy, sw, sh := 0, 0, src.Width(), src.Height()
			scaleX, scaleY := 1.0, 1.0
			hasW, hasH := false, false
			dw, dh := float64(sw), float64(sh)
			flipX, flipY := false, false
			rotation := 0.0
			originX, originY := 0.0, 0.0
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
				if v := opts.RawGetString("w"); v != lua.LNil {
					dw = float64(lua.LVAsNumber(v))
					hasW = true
				}
				if v := opts.RawGetString("h"); v != lua.LNil {
					dh = float64(lua.LVAsNumber(v))
					hasH = true
				}
				if v := opts.RawGetString("scale_x"); v != lua.LNil {
					scaleX = float64(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("scale_y"); v != lua.LNil {
					scaleY = float64(lua.LVAsNumber(v))
				}
				flipX = lua.LVAsBool(opts.RawGetString("flip_x"))
				flipY = lua.LVAsBool(opts.RawGetString("flip_y"))
				if v := opts.RawGetString("rotation"); v != lua.LNil {
					rotation = float64(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("origin_x"); v != lua.LNil {
					originX = float64(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("origin_y"); v != lua.LNil {
					originY = float64(lua.LVAsNumber(v))
				}
				if v := opts.RawGetString("alpha"); v != lua.LNil {
					alpha = float64(lua.LVAsNumber(v))
				}
			}

			if sw <= 0 || sh <= 0 || alpha <= 0 {
				return 0
			}
			if alpha > 1 {
				alpha = 1
			}
			subRect := image.Rect(sx, sy, sx+sw, sy+sh).Intersect(tex.Bounds())
			if subRect.Empty() {
				return 0
			}
			sub := tex.SubImage(subRect).(*ebiten.Image)

			if hasW && sw > 0 {
				scaleX = dw / float64(sw)
			}
			if hasH && sh > 0 {
				scaleY = dh / float64(sh)
			}

			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(-originX, -originY)
			if flipX {
				op.GeoM.Scale(-scaleX, scaleY)
				if !hasW && originX == 0 {
					op.GeoM.Translate(float64(sw)*scaleX, 0)
				} else if hasW && originX == 0 {
					op.GeoM.Translate(dw, 0)
				}
			} else if flipY {
				op.GeoM.Scale(scaleX, -scaleY)
				if !hasH && originY == 0 {
					op.GeoM.Translate(0, float64(sh)*scaleY)
				} else if hasH && originY == 0 {
					op.GeoM.Translate(0, dh)
				}
			} else {
				op.GeoM.Scale(scaleX, scaleY)
			}
			if rotation != 0 {
				op.GeoM.Rotate(rotation)
			}
			op.GeoM.Translate(dx, dy)
			if alpha < 1.0 {
				op.ColorScale.ScaleAlpha(float32(alpha))
			}
			gc.target.DrawImage(sub, op)
			return 0
		},
	})
	mt.RawSetString("__index", index)
}
