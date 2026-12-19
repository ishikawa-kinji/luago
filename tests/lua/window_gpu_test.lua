local lg = require("luago")
if lg.os ~= "windows" then
	return
end

local window = require("window")

assert(type(window.run_gpu) == "function")

local win = assert(window.create({
	backend = "gpu",
	title = "LuaGo GPU Test",
	width = 640,
	height = 480,
	vsync = true,
	resizable = true,
}))

assert(win:backend() == "gpu")
assert(win:is_open() == true)
local w, h = win:size()
assert(w == 640 and h == 480)
assert(win:width() == 640 and win:height() == 480)
assert(win:title() == "LuaGo GPU Test")
win:set_title("Updated GPU Title")
assert(win:title() == "Updated GPU Title")
assert(win:is_vsync() == true)
win:set_vsync(false)
assert(win:is_vsync() == false)
assert(win:is_fullscreen() == false)
assert(win:is_key_down("space") == false)
assert(win:is_key_just_pressed("enter") == false)
assert(win:is_mouse_down("left") == false)
local mx, my = win:mouse_pos()
assert(mx == 0 and my == 0)
assert(type(win:gamepads()) == "table")
assert(string.find(tostring(win), "window (gpu,", 1, true))

assert(win:close())
assert(win:is_open() == false)
