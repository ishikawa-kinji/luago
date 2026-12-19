local lg = require("luago")
local ui = require("ui")
local async = require("async")
local t = require("time")

-- Dialog API exports (all platforms)
assert(type(ui.message_box) == "function")
assert(type(ui.open_file_dialog) == "function")
assert(type(ui.save_file_dialog) == "function")
assert(type(ui.select_folder_dialog) == "function")

if lg.os ~= "windows" then
	assert(ui.backend() == "unsupported")
	return
end

assert(ui.backend() == "win32")

local lbl = ui.label("Initial")
local btn = ui.button("Klick", function() end)
local inp = ui.input({ text = "abc", placeholder = "Text..." })
local ta = ui.textarea({ text = "line1\r\nline2", flex = 1 })
local chk = ui.checkbox({ text = "Aktiv", checked = true })
local sld = ui.slider({ min = 0, max = 100, value = 35 })
local prg = ui.progress({ min = 0, max = 100, value = 35 })
local dd = ui.dropdown({ items = { "Rot", "Gruen", "Blau" }, selected = 2 })
local lb = ui.listbox({ items = { "Eins", "Zwei", "Drei" }, selected = 1, height = 60 })
local sep = ui.separator("horizontal")

local drawn_flag = false
local custom = ui.canvas({
	height = 60,
	on_draw = function(c, w, h)
		drawn_flag = true
		c:clear("#224466")
		c:set_color("#ffaa00")
		c:fill_rect(0, 0, math.floor(w / 2), h)
	end,
})

local root = ui.vbox({ spacing = 6 }, {
	lbl,
	ui.hbox({ spacing = 6 }, { btn, inp, ui.spacer() }),
	chk,
	sld,
	prg,
	dd,
	lb,
	sep,
	custom,
	ta,
})

local win, werr = ui.window({
	title = "LuaGo UI Headless Test",
	width = 480,
	height = 520,
	visible = false,
	content = root,
})
assert(win ~= nil, "ui.window failed: " .. tostring(werr))

local ok, err = pcall(function()
	assert(win:is_open() == true)
	assert(string.find(tostring(win), "ui.window", 1, true))
	assert(tostring(btn) == "ui.button")

	-- Native Win32 round-trip checks
	assert(lbl:text() == "Initial")
	lbl:set_text("Updated")
	assert(lbl:text() == "Updated")

	assert(inp:text() == "abc")
	inp:set_text("xyz")
	assert(inp:text() == "xyz")

	assert(chk:checked() == true)
	chk:set_checked(false)
	assert(chk:checked() == false)

	assert(sld:value() == 35)
	sld:set_value(75)
	assert(sld:value() == 75)

	prg:set_value(80)
	assert(prg:value() == 80)

	local sel_idx, sel_txt = dd:selected()
	assert(sel_idx == 2 and sel_txt == "Gruen")
	dd:set_selected(3)
	sel_idx, sel_txt = dd:selected()
	assert(sel_idx == 3 and sel_txt == "Blau")
	dd:set_items({ "A", "B" })
	dd:set_selected(1)
	sel_idx, sel_txt = dd:selected()
	assert(sel_idx == 1 and sel_txt == "A")

	local lidx, ltxt = lb:selected()
	assert(lidx == 1 and ltxt == "Eins")
	lb:set_selected(3)
	lidx, ltxt = lb:selected()
	assert(lidx == 3 and ltxt == "Drei")

	btn:set_enabled(false)
	assert(btn:enabled() == false)
	btn:set_enabled(true)
	assert(btn:enabled() == true)

	-- Bounds computed
	local _, _, cw, ch = custom:bounds()
	assert(cw > 0 and ch == 60, "unexpected custom canvas bounds: " .. tostring(cw) .. "x" .. tostring(ch))

	-- Dynamic add
	local extra = ui.label("Dynamic")
	root:add(extra)
	local _, _, ew, eh = extra:bounds()
	assert(ew > 0 and eh > 0)

	-- Run loop with custom ui.canvas draw + async + time.after
	local async_done = false
	async.spawn(function()
		async.yield()
		async_done = true
	end)
	t.after(20, function()
		win:close()
	end)

	assert(ui.run(win))
	assert(drawn_flag == true, "ui.canvas on_draw did not run")
	assert(async_done == true, "async task did not run inside ui.run")
	local r, g, b = custom:canvas():get_pixel(2, 2)
	assert(r == 0xFF and g == 0xAA and b == 0x00, "custom canvas pixel mismatch")
	assert(win:is_open() == false)
end)

if win:is_open() then
	win:close()
end
assert(ok, err)
