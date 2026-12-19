local lg = require("luago")
if lg.os ~= "windows" then
	return
end

local window = require("window")
local async = require("async")
local t = require("time")

local win, werr = window.create({
	title = "LuaGo Headless Test",
	width = 320,
	height = 240,
	visible = false,
	resizable = false,
})
assert(win ~= nil, "window.create failed: " .. tostring(werr))

local ok, err = pcall(function()
	assert(win:backend() == "win32")
	assert(win:is_open() == true)
	local w, h = win:size()
	assert(w == 320 and h == 240, "expected 320x240 client area, got " .. tostring(w) .. "x" .. tostring(h))
	assert(win:title() == "LuaGo Headless Test")
	win:set_title("Renamed")
	assert(win:title() == "Renamed")
	assert(string.find(tostring(win), "window", 1, true))
	assert(win:is_key_down("a") == false)
	assert(win:is_mouse_down("left") == false)

	local cv = win:canvas()
	assert(cv:width() == 320 and cv:height() == 240)
	cv:clear("#112233")
	cv:set_color("#ffcc00")
	cv:fill_rect(10, 10, 50, 50)
	assert(win:present())

	local events = win:poll_events()
	assert(type(events) == "table")

	-- Run loop with async task + time.after ticking concurrently inside frame loop
	local frames = 0
	local async_done = false
	local timer_done = false

	async.spawn(function()
		async.yield()
		async_done = true
	end)
	t.after(5, function()
		timer_done = true
	end)

	local rok, rerr = window.run(win, {
		on_update = function(dt)
			assert(dt >= 0)
		end,
		on_draw = function(c, _dt)
			frames = frames + 1
			c:clear("#000000")
			c:set_color("#00ff88")
			c:fill_circle(160, 120, 20)
			if frames >= 5 and timer_done then
				win:close()
			elseif frames >= 30 then
				win:close()
			end
		end,
	}, { fps = 60 })

	assert(rok == true, "window.run failed: " .. tostring(rerr))
	assert(frames >= 5, "expected at least 5 frames")
	assert(async_done == true, "async task should have run inside window.run")
	assert(timer_done == true, "time.after should have fired inside window.run")
	assert(win:is_open() == false)
end)

if win:is_open() then
	win:close()
end
assert(ok, err)
