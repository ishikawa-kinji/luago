-- Interactive Native UI Demo (Win32 Common Controls + Dialogs + Custom ui.canvas Control)
local ui = require("ui")
local fs = require("fs")

local level = 45
local accent_colors = { "#38bdf8", "#34d399", "#fbbf24", "#f472b6" }
local accent_idx = 1

local status_lbl = ui.label("Bereit. Klicke auf die Anzeige unten oder nutze den Regler.")
local name_input = ui.input({ placeholder = "Dateiname oder Notiz...", flex = 1 })
local enabled_chk = ui.checkbox({ text = "Anzeige aktiv", checked = true })
local progress_bar = ui.progress({ min = 0, max = 100, value = level })
local log_box = ui.textarea({ readonly = true, flex = 1, text = "LuaGo UI Demo gestartet.\r\n" })

local function append_log(msg)
	local cur = log_box:text()
	log_box:set_text(cur .. msg .. "\r\n")
end

local gauge
gauge = ui.canvas({
	height = 90,
	on_draw = function(c, w, h)
		c:clear("#1e293b")
		c:set_color("#334155")
		c:set_line_width(2)
		c:stroke_rect(2, 2, w - 4, h - 4)

		if enabled_chk:checked() then
			local bar_w = math.floor((w - 20) * (level / 100))
			c:set_color(accent_colors[accent_idx])
			c:fill_rounded_rect(10, 26, bar_w, h - 40, 6)
		end

		c:set_color("#e2e8f0")
		c:draw_text(string.format("Pegel: %d%% (klicken zum Setzen)", level), 12, 8, 1)
	end,
	on_mouse_down = function(_btn, x, _y)
		if not enabled_chk:checked() then
			return
		end
		local w = gauge:size()
		local pct = math.floor(((x - 10) / math.max(1, w - 20)) * 100 + 0.5)
		if pct < 0 then pct = 0 elseif pct > 100 then pct = 100 end
		level = pct
		progress_bar:set_value(level)
		gauge:redraw()
		status_lbl:set_text("Pegel per Custom-Control gesetzt: " .. level .. "%")
	end,
})

local slider = ui.slider({
	min = 0,
	max = 100,
	value = level,
	on_change = function(v)
		level = v
		progress_bar:set_value(v)
		gauge:redraw()
	end,
})

enabled_chk:on("change", function(checked)
	slider:set_enabled(checked)
	gauge:redraw()
end)

local color_dd = ui.dropdown({
	items = { "Himmelblau", "Smaragd", "Bernstein", "Pink" },
	selected = 1,
	on_change = function(idx, name)
		accent_idx = idx
		gauge:redraw()
		append_log("Farbe: " .. name)
	end,
})

local win
win = ui.window({
	title = "LuaGo Natives UI & Custom-Control Demo",
	width = 560,
	height = 480,
	content = ui.vbox({ padding = 10, spacing = 8 }, {
		status_lbl,
		ui.hbox({ spacing = 6 }, {
			ui.label({ text = "Eingabe:", width = 65 }),
			name_input,
			ui.button("Prüfen", function()
				local ans = ui.message_box("Hallo", "Eingegebener Text: " .. name_input:text(), {
					owner = win,
					buttons = "ok_cancel",
					icon = "info",
				})
				append_log("MessageBox Ergebnis: " .. ans)
			end),
		}),
		ui.hbox({ spacing = 8 }, {
			enabled_chk,
			ui.label({ text = "Farbe:", width = 48 }),
			color_dd,
		}),
		slider,
		progress_bar,
		gauge,
		ui.separator("horizontal"),
		ui.hbox({ spacing = 6 }, {
			ui.button("Datei öffnen…", function()
				local p = ui.open_file_dialog({
					owner = win,
					title = "Text- oder Lua-Datei wählen",
					filters = {
						{ name = "Lua-Skripte (*.lua)", pattern = "*.lua" },
						{ name = "Alle Dateien (*.*)", pattern = "*.*" },
					},
				})
				if p then
					name_input:set_text(p)
					append_log("Geöffnet: " .. p)
				end
			end),
			ui.button("Speichern…", function()
				local p = ui.save_file_dialog({
					owner = win,
					title = "Log speichern",
					default_name = "luago_log.txt",
					default_ext = "txt",
					filters = {
						{ name = "Textdateien (*.txt)", pattern = "*.txt" },
						{ name = "Alle Dateien (*.*)", pattern = "*.*" },
					},
				})
				if p then
					local ok, err = fs.write_file(p, log_box:text())
					if ok then
						append_log("Gespeichert: " .. p)
					else
						ui.message_box("Fehler", tostring(err), { owner = win, icon = "error" })
					end
				end
			end),
			ui.button("Ordner…", function()
				local d = ui.select_folder_dialog({ owner = win, title = "Ordner auswählen" })
				if d then
					append_log("Ordner: " .. d)
				end
			end),
			ui.spacer(),
			ui.button("Schließen", function()
				win:close()
			end),
		}),
		log_box,
	}),
})

assert(ui.run(win))
