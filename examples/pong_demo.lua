-- Playable 2D Pong Demo in LuaGo (Win32 Software OR Ebitengine GPU via --gpu)
-- Start:     luago.exe examples\pong_demo.lua        (Win32)
--            luago.exe examples\pong_demo.lua --gpu  (Ebitengine GPU)
-- Steuerung: Links = W / S | Rechts = Pfeil Hoch / Runter | Pause = Space | Beenden = Escape

local window = require("window")
local audio = require("audio")

local use_gpu = false
if arg then
	for i = 1, #arg do
		if arg[i] == "--gpu" then
			use_gpu = true
			break
		end
	end
end

local backend = use_gpu and "gpu" or "win32"
local W, H = 800, 500
local win = assert(window.create({
	backend = backend,
	title = string.format("LuaGo Pong [%s] (W/S vs Pfeiltasten | Esc zum Beenden)", string.upper(backend)),
	width = W,
	height = H,
	resizable = false,
}))

-- Synthetisierte Retro-SFX (kein externes Asset noetig)
local sfx_hit = audio.tone(520, 45, { wave = "square", volume = 0.15 })
local sfx_wall = audio.tone(300, 35, { wave = "triangle", volume = 0.15 })
local sfx_score = audio.tone(180, 180, { wave = "sawtooth", volume = 0.18 })

local paddle_w, paddle_h = 14, 90
local paddle_speed = 380
local ball_r = 9

local state = {
	left_y = (H - paddle_h) / 2,
	right_y = (H - paddle_h) / 2,
	ball_x = W / 2,
	ball_y = H / 2,
	ball_vx = 300,
	ball_vy = 180,
	score_l = 0,
	score_r = 0,
	paused = false,
}

local function reset_ball(dir)
	state.ball_x = W / 2
	state.ball_y = H / 2
	state.ball_vx = 300 * dir
	state.ball_vy = (math.random(0, 1) == 0 and 1 or -1) * math.random(140, 240)
end

local function clamp(v, lo, hi)
	if v < lo then return lo end
	if v > hi then return hi end
	return v
end

assert(window.run(win, {
	on_event = function(ev)
		if ev.type == "key_down" and not ev["repeat"] then
			if ev.key == "escape" then
				win:close()
			elseif ev.key == "space" then
				state.paused = not state.paused
			end
		end
	end,

	on_update = function(dt)
		if state.paused then
			return
		end

		-- Linker Schlaeger (W/S)
		if win:is_key_down("w") then
			state.left_y = state.left_y - paddle_speed * dt
		end
		if win:is_key_down("s") then
			state.left_y = state.left_y + paddle_speed * dt
		end
		state.left_y = clamp(state.left_y, 8, H - paddle_h - 8)

		-- Rechter Schlaeger (Pfeiltasten)
		if win:is_key_down("up") then
			state.right_y = state.right_y - paddle_speed * dt
		end
		if win:is_key_down("down") then
			state.right_y = state.right_y + paddle_speed * dt
		end
		state.right_y = clamp(state.right_y, 8, H - paddle_h - 8)

		-- Ball bewegen
		state.ball_x = state.ball_x + state.ball_vx * dt
		state.ball_y = state.ball_y + state.ball_vy * dt

		-- Wandkollision oben/unten
		if state.ball_y - ball_r <= 0 then
			state.ball_y = ball_r
			state.ball_vy = -state.ball_vy
			sfx_wall:play()
		elseif state.ball_y + ball_r >= H then
			state.ball_y = H - ball_r
			state.ball_vy = -state.ball_vy
			sfx_wall:play()
		end

		-- Kollision linker Schlaeger
		if state.ball_vx < 0
			and state.ball_x - ball_r <= 24 + paddle_w
			and state.ball_x + ball_r >= 24
			and state.ball_y >= state.left_y - ball_r
			and state.ball_y <= state.left_y + paddle_h + ball_r then
			state.ball_x = 24 + paddle_w + ball_r
			state.ball_vx = -state.ball_vx * 1.04
			local rel = (state.ball_y - (state.left_y + paddle_h / 2)) / (paddle_h / 2)
			state.ball_vy = state.ball_vy + rel * 140
			sfx_hit:play({ pan = -0.6 })
		end

		-- Kollision rechter Schlaeger
		if state.ball_vx > 0
			and state.ball_x + ball_r >= W - 24 - paddle_w
			and state.ball_x - ball_r <= W - 24
			and state.ball_y >= state.right_y - ball_r
			and state.ball_y <= state.right_y + paddle_h + ball_r then
			state.ball_x = W - 24 - paddle_w - ball_r
			state.ball_vx = -state.ball_vx * 1.04
			local rel = (state.ball_y - (state.right_y + paddle_h / 2)) / (paddle_h / 2)
			state.ball_vy = state.ball_vy + rel * 140
			sfx_hit:play({ pan = 0.6 })
		end

		-- Tor
		if state.ball_x < -ball_r then
			state.score_r = state.score_r + 1
			sfx_score:play()
			reset_ball(1)
		elseif state.ball_x > W + ball_r then
			state.score_l = state.score_l + 1
			sfx_score:play()
			reset_ball(-1)
		end
	end,

	on_draw = function(c, _dt)
		c:clear("#121826")

		-- Mittellinie
		c:set_color("#2e3b55")
		for y = 12, H - 12, 28 do
			c:fill_rect(W / 2 - 2, y, 4, 16)
		end

		-- Schlaeger
		c:set_color("#38bdf8")
		c:fill_rounded_rect(24, math.floor(state.left_y), paddle_w, paddle_h, 4)
		c:set_color("#f472b6")
		c:fill_rounded_rect(W - 24 - paddle_w, math.floor(state.right_y), paddle_w, paddle_h, 4)

		-- Ball
		c:set_color("#fde047")
		c:fill_circle(math.floor(state.ball_x), math.floor(state.ball_y), ball_r)

		-- Punktestand
		c:set_color("#e2e8f0")
		c:draw_text(tostring(state.score_l), W / 2 - 70, 22, 4)
		c:draw_text(tostring(state.score_r), W / 2 + 40, 22, 4)

		if state.paused then
			c:set_color("#ffffff")
			local tw = c:measure_text("PAUSE", 4)
			c:draw_text("PAUSE", math.floor((W - tw) / 2), H / 2 - 20, 4)
		end
	end,
}, { fps = 60 }))
