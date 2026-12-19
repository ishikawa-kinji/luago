# LuaGo Zeit, 2D-Canvas & Win32-Fenster (`time`, `canvas`, `window`)

Alle drei Module sind in **Pure Go (Zero-CGO)** umgesetzt.

---

## `require("time")`
Hochauflösende monotone Zeit, Stoppuhr, Sleep und Event-Loop-gekoppelte Timer.
- **Monotone Zeit:** `monotonic_ns()`, `monotonic_ms()`, `monotonic_sec()`
- **Wall-Clock:** `unix()`, `unix_ms()`, `unix_ns()`, `format_rfc3339([unix_sec])`, `parse_rfc3339(str)`
- **Sleep:** `sleep(ms)` (blockierend), `sleep_async(ms)` (Event-Loop-Promise)
- **Stoppuhr:** `local sw = time.stopwatch()` → `elapsed_ns()`, `elapsed_ms()`, `elapsed_sec()`, `lap()`, `reset()`
- **Abbrechbare Timer (auf dem Event-Loop):**
  - `local t = time.after(ms, fn)` → `t:cancel()`, `t:active()`
  - `local iv = time.every(ms, function(dt_sec, tick) ... end)` → `iv:stop()`, `iv:active()`
  - Laufen sowohl in `async.run(...)` als auch pro Frame in `window.run(...)`.
- **Windows-Feinauflösung (`winmm.dll`):** `time.set_high_resolution(true|false)`, `time.is_high_resolution()` (wird während `window.run(...)` automatisch aktiviert und danach wiederhergestellt).

---

## `require("canvas")`
Backend-unabhängige 2D-Zeichenfläche (Software-Renderer; identische API wird auch vom Ebitengine-GPU-Backend genutzt).
- **Erzeugen & Bilder:** `canvas.new(w, h)`, `canvas.load_image(path)` (PNG/JPEG/GIF), `canvas.load_image_bytes(str_or_buf)`
- **Farben:** `canvas.rgb(r, g, b)`, `canvas.rgba(r, g, b, a)`, `canvas.hex("#RGB|#RRGGBB|#RRGGBBAA")` (Farbparameter akzeptieren `r, g, b [, a]`, Hex-String oder `{ r, g, b [, a] }`)
- **Canvas-Methoden:**
  - `width()`, `height()`, `size()`, `resize(w, h)`
  - `get_pixel(x, y)`, `set_pixel(x, y [, color])`, `set_color(...)`, `set_line_width(px)`
  - `set_clip(x, y, w, h)`, `reset_clip()`
  - `clear([color])`, `fill_rect`, `stroke_rect`, `fill_rounded_rect`, `fill_circle`, `stroke_circle`, `draw_line`, `fill_triangle`, `fill_polygon`, `stroke_polygon`
  - `draw_text(text, x, y [, scale])`, `measure_text(text [, scale])` (8×8-Bitmap-Font inkl. ASCII + `ÄÖÜäöüß`)
  - `draw_image(src, dx, dy [, { sx, sy, sw, sh, w, h, flip_x, flip_y, alpha }])`
  - `save_png(path)`, `to_png_bytes()`

---

## `require("window")` *(Win32, Zero-CGO; Stubs auf anderen Plattformen)*
- **Erstellen:** `window.create({ title, width, height, x, y, resizable, visible })` → `Window | nil, err`
- **Frame-Loop:** `window.run(win, { on_event, on_update, on_draw } [, { fps = 60 }])`
  - Pumpt Win32-Events, tickt `loop.Step()` (für `async` & `time.after`/`time.every`), aktiviert 1-ms-Timer-Auflösung und blittet den Backbuffer per `StretchDIBits`.
- **Dialog:** `window.message_box(title, text [, "ok"|"ok_cancel"|"yes_no"|"yes_no_cancel"])`
- **Window-Methoden (Win32):** `backend()` (`"win32"`), `canvas()`, `present()`, `poll_events()`, `is_open()`, `close()`, `title()`, `set_title(str)`, `size()`, `width()`, `height()`, `set_size(w, h)`, `set_pos(x, y)`, `show()`, `hide()`, `is_key_down(key)`, `mouse_pos()`, `is_mouse_down(button)`
- **Event-Typen:** `close`, `resize`, `key_down`, `key_up`, `text`, `mouse_move`, `mouse_down`, `mouse_up`, `mouse_wheel`, `focus`, `blur`, `gamepad_connected`, `gamepad_disconnected`

## GPU-Spiel-Modus (Phase 6b — Ebitengine)
Derselbe Code läuft GPU-beschleunigt über Ebitengine (`ebiten/v2`, ohne `ebiten/v2/audio` — LuaGos `oto/v3`-Audio bleibt konfliktfrei):

```lua
local win = window.create({ backend = "gpu", title = "Mein Spiel", width = 800, height = 600, vsync = true })
window.run(win, { on_event = ..., on_update = ..., on_draw = ... })
-- oder kurz:
window.run_gpu({ title = "Mein Spiel", width = 800, height = 600 }, { on_event = ..., on_update = ..., on_draw = ... })
```

- **Identische `canvas`-API** im `on_draw(c, dt)`-Callback (Formen, `vector`-Antialiasing, Clipping, GPU-Glyph-Cache für ASCII + `ÄÖÜäöüß`, Textur-Cache via `Canvas.Version()`).
- **Zusätzliche GPU-Optionen in `c:draw_image(img, dx, dy, opts)`:** `rotation` (Radiant), `origin_x`/`origin_y`, `scale_x`/`scale_y`, `sx`/`sy`/`sw`/`sh`, `w`/`h`, `flip_x`/`flip_y`, `alpha`.
- **Zusätzliche Window-Methoden (`backend() == "gpu"`):** `set_fullscreen`/`is_fullscreen`, `set_vsync`/`is_vsync`, `fps()`, `tps()`, `is_key_just_pressed(key)`, `gamepads()`, `gamepad_name(id)`, `gamepad_axis(id, axis)`, `gamepad_button(id, btn)`.
- **Pong-Demo testen:** `luago.exe examples\pong_demo.lua` (Win32) vs. `luago.exe examples\pong_demo.lua --gpu` (Ebitengine).
