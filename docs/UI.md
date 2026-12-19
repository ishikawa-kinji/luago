# LuaGo Natives UI (`require("ui")`)

Das `ui`-Modul bietet native Desktop-Oberflächen in **Pure Go (Zero-CGO)**. Aktuell ist das **Win32-Backend** (`user32`, `gdi32`, `comctl32`, `comdlg32`, `shell32`, `ole32`) umgesetzt; die Lua-API und das Box-Layout sind vollständig plattformunabhängig hinter einem Go-`Backend`-Interface gekapselt, sodass später ein **Linux/GTK-Backend** ohne Anpassung bestehender Lua-Skripte ergänzt werden kann.

## Fenster & Event-Loop
- `local win = ui.window({ title, width, height, padding, resizable, visible, content, on_close })`
- `ui.run(win)` — pumpt native UI-Events, zeichnet dirty `ui.canvas`-Custom-Controls und tickt kooperativ `loop.Step()` (`async` & `time.after`/`time.every`).
- `ui.backend()` → `"win32"` (bzw. `"unsupported"` auf Nicht-Windows-Plattformen).
- **Window-Methoden:** `set_content(root)`, `relayout()`, `title()`/`set_title(s)`, `size()`, `width()`, `height()`, `set_size(w, h)`, `show()`, `hide()`, `close()`, `is_open()`, `poll_events()`.

## Layout-Container
Statt fester Pixelkoordinaten nutzt `ui` flexibles Box-Layout (kompatibel mit GTK):
- `ui.vbox(opts [, children])` / `ui.hbox(opts [, children])` (`padding`, `spacing`, `align`, `flex`)
- `ui.spacer([size_or_opts])`, `ui.separator("horizontal" | "vertical")`

## Standard-Widgets
- `ui.label(text_or_opts)`
- `ui.button(text_or_opts [, on_click])`
- `ui.input({ text, placeholder, password, readonly, on_change })`
- `ui.textarea({ text, readonly, on_change })`
- `ui.checkbox({ text, checked, on_change })`
- `ui.slider({ min, max, value, on_change })`
- `ui.progress({ min, max, value })`
- `ui.dropdown({ items, selected, on_change })` (Alias: `ui.select`)
- `ui.listbox({ items, selected, on_change, on_double_click })`

Gemeinsame Widget-Methoden: `kind()`, `add(...)`, `text()`/`set_text(s)`, `checked()`/`set_checked(b)`, `value()`/`set_value(n)`, `items()`/`set_items(tbl)`, `selected()`/`set_selected(i)`, `enabled()`/`set_enabled(b)`, `visible()`/`set_visible(b)`, `size()`, `bounds()`, `on(event, fn)`.

## Custom-Controls (`ui.canvas`)
Bettet eine native Zeichenfläche mit derselben 2D-API wie `require("canvas")` direkt ins Layout ein (auf Win32 via `StretchDIBits`, später auf GTK via `GtkDrawingArea` + Cairo):

```lua
local gauge = ui.canvas({
	height = 90,
	on_draw = function(c, w, h)
		c:clear("#1e293b")
		c:set_color("#38bdf8")
		c:fill_rounded_rect(10, 20, math.floor(w * 0.6), h - 40, 6)
	end,
	on_mouse_down = function(btn, x, y) ... end,
})
```

Zusätzliche Methoden: `w:canvas()`, `w:invalidate()`, `w:redraw()`. Unterstützte Events: `draw`, `mouse_down`, `mouse_up`, `mouse_move`, `mouse_wheel`, `key_down`, `key_up`.

## Native Dialoge
- `ui.message_box(title, text [, { owner, buttons, icon }])` → `"ok"`, `"cancel"`, `"yes"`, `"no"`
  - `buttons`: `"ok"`, `"ok_cancel"`, `"yes_no"`, `"yes_no_cancel"`
  - `icon`: `"info"`, `"warning"`, `"error"`, `"question"`
- `ui.open_file_dialog({ owner, title, dir, default_name, default_ext, filters })` → `path | nil`
- `ui.save_file_dialog({ owner, title, dir, default_name, default_ext, filters })` → `path | nil`
- `ui.select_folder_dialog({ owner, title })` → `path | nil`

Beispiele findest du in `examples/ui_demo.lua` und `examples/ui_file_inspector.lua` (Start ohne Konsole via `.\luagow.exe examples\ui_demo.lua` oder gebündelt via `.\luago.exe build examples\ui_file_inspector.lua --gui`).
