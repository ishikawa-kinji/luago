-- Natives GUI-Tool: Datei- & Hash-Inspektor mit Async-I/O & Byte-Histogramm (ui.canvas)
--
-- Start (ohne Konsolenfenster):
--   luagow.exe examples\ui_file_inspector.lua
--
-- Start mit Vorauswahl:
--   luago.exe examples\ui_file_inspector.lua README.md
--
-- Als eigenständige GUI-App bündeln:
--   luago.exe build examples\ui_file_inspector.lua --gui -o file_inspector.exe

local ui = require("ui")
local async = require("async")
local fs = require("fs")
local path = require("path")
local crypto = require("crypto")
local json = require("json")
local time = require("time")

local MAX_FILE_SIZE = 64 * 1024 * 1024 -- 64 MB Schutzgrenze für In-Memory-Hashing
local BUCKET_COUNT = 32

local current_report = nil
local buckets = {}
local max_bucket = 0
local busy = false

for i = 1, BUCKET_COUNT do
	buckets[i] = 0
end

local function format_bytes(n)
	if n < 1024 then
		return string.format("%d Bytes", n)
	elseif n < 1024 * 1024 then
		return string.format("%.2f KB (%d Bytes)", n / 1024, n)
	end
	return string.format("%.2f MB (%d Bytes)", n / (1024 * 1024), n)
end

local function compute_histogram(data)
	local counts = {}
	for i = 1, BUCKET_COUNT do
		counts[i] = 0
	end
	local len = #data
	-- Bei sehr großen Dateien gleichmäßig samplen, damit das UI sofort reagiert.
	local step = 1
	if len > 256 * 1024 then
		step = math.floor(len / (256 * 1024))
	end
	for i = 1, len, step do
		local b = string.byte(data, i)
		local idx = math.floor(b / (256 / BUCKET_COUNT)) + 1
		counts[idx] = counts[idx] + 1
	end
	local peak = 0
	for i = 1, BUCKET_COUNT do
		if counts[i] > peak then
			peak = counts[i]
		end
	end
	return counts, peak
end

local path_input = ui.input({
	placeholder = "Dateipfad wählen oder eingeben…",
	flex = 1,
})
local status_lbl = ui.label("Bereit. Wähle eine Datei zur Analyse.")
local progress_bar = ui.progress({ min = 0, max = 100, value = 0 })
local result_box = ui.textarea({
	readonly = true,
	flex = 1,
	text = "Noch keine Datei analysiert.\r\n",
})
local hist_canvas = ui.canvas({
	height = 128,
	on_draw = function(c, w, h)
		c:clear("#0f172a")
		c:set_color("#334155")
		c:set_line_width(1)
		c:stroke_rect(1, 1, w - 2, h - 2)

		c:set_color("#cbd5e1")
		c:draw_text("Byte-Verteilung (0x00 .. 0xFF, 32 Buckets)", 10, 8, 1)

		local pad_x = 12
		local top_y = 28
		local bot_y = h - 20
		local plot_w = math.max(1, w - pad_x * 2)
		local plot_h = math.max(1, bot_y - top_y)
		local slot_w = plot_w / BUCKET_COUNT

		if max_bucket <= 0 then
			c:set_color("#64748b")
			c:draw_text("Keine Daten geladen", 12, math.floor(top_y + plot_h / 2 - 4), 1)
			return
		end

		for i = 1, BUCKET_COUNT do
			local frac = buckets[i] / max_bucket
			local bar_h = math.floor(frac * plot_h + 0.5)
			local bx = math.floor(pad_x + (i - 1) * slot_w + 1)
			local bw = math.max(2, math.floor(slot_w - 2))
			local by = bot_y - bar_h
			if bar_h > 0 then
				c:set_color(i >= 5 and i <= 16 and "#38bdf8" or "#34d399")
				c:fill_rect(bx, by, bw, bar_h)
			end
		end

		c:set_color("#94a3b8")
		c:draw_text("0x00", pad_x, h - 14, 1)
		c:draw_text("0x80", math.floor(w / 2 - 14), h - 14, 1)
		c:draw_text("0xFF", w - pad_x - 32, h - 14, 1)
	end,
})

local win

local function format_report(r)
	return table.concat({
		"Datei:     " .. r.name,
		"Pfad:      " .. r.path,
		"Größe:     " .. format_bytes(r.size),
		"Geändert:  " .. r.modified,
		"Dauer:     " .. string.format("%.1f ms", r.elapsed_ms),
		"",
		"MD5:       " .. r.md5,
		"SHA-1:     " .. r.sha1,
		"SHA-256:   " .. r.sha256,
		"CRC32:     " .. r.crc32_hex .. string.format(" (%d)", r.crc32),
		"",
		"Tipp: Im Histogramm zeigen Textdateien typischerweise",
		"eine Spitze im Bereich 0x20..0x7F (blau), Binärdateien",
		"sind eher gleichmäßig über alle Buckets verteilt.",
	}, "\r\n")
end

local function analyze_file(file_path)
	if busy then
		return
	end
	if not file_path or file_path == "" then
		status_lbl:set_text("Bitte zuerst eine Datei auswählen.")
		return
	end
	if not fs.is_file(file_path) then
		ui.message_box("Datei nicht gefunden", "Pfad existiert nicht oder ist ein Ordner:\n" .. file_path, {
			owner = win,
			icon = "warning",
		})
		return
	end

	local st, serr = fs.stat(file_path)
	if not st then
		ui.message_box("Fehler", tostring(serr), { owner = win, icon = "error" })
		return
	end
	if st.size > MAX_FILE_SIZE then
		ui.message_box("Datei zu groß",
			"Dieses Beispiel liest Dateien bis 64 MB in den Speicher.\nGröße: " .. format_bytes(st.size),
			{ owner = win, icon = "warning" })
		return
	end

	busy = true
	status_lbl:set_text("Lese Datei asynchron…")
	progress_bar:set_value(25)

	async.spawn(function()
		local sw = time.stopwatch()
		local ok, data_or_err = async.pawait(fs.read_file_async(file_path))
		if not ok or not data_or_err then
			busy = false
			progress_bar:set_value(0)
			status_lbl:set_text("Fehler beim Lesen.")
			ui.message_box("Lesefehler", tostring(data_or_err), { owner = win, icon = "error" })
			return
		end

		local data = data_or_err
		progress_bar:set_value(65)
		status_lbl:set_text("Berechne Prüfsummen…")

		local crc = crypto.crc32(data)
		local report = {
			name = path.base(file_path),
			path = path.abs(file_path) or file_path,
			size = #data,
			modified = time.format_rfc3339(st.mod_time),
			md5 = crypto.md5(data),
			sha1 = crypto.sha1(data),
			sha256 = crypto.sha256(data),
			crc32 = crc,
			crc32_hex = string.format("%08x", crc),
			analyzed_at = time.format_rfc3339(),
		}

		buckets, max_bucket = compute_histogram(data)
		report.elapsed_ms = math.floor(sw:elapsed_ms() * 10) / 10
		current_report = report

		result_box:set_text(format_report(report))
		hist_canvas:redraw()
		progress_bar:set_value(100)
		status_lbl:set_text(string.format("Fertig: %s (%s, %.1f ms)",
			report.name, format_bytes(report.size), report.elapsed_ms))
		busy = false
	end)
end

win = ui.window({
	title = "LuaGo Datei- & Hash-Inspektor",
	width = 640,
	height = 520,
	content = ui.vbox({ padding = 10, spacing = 8 }, {
		ui.hbox({ spacing = 6 }, {
			path_input,
			ui.button("Datei wählen…", function()
				local p = ui.open_file_dialog({
					owner = win,
					title = "Datei zum Analysieren wählen",
					filters = {
						{ name = "Alle Dateien (*.*)", pattern = "*.*" },
						{ name = "Lua-Skripte (*.lua)", pattern = "*.lua" },
						{ name = "Text & JSON (*.txt;*.md;*.json)", pattern = "*.txt;*.md;*.json" },
					},
				})
				if p then
					path_input:set_text(p)
					analyze_file(p)
				end
			end),
			ui.button("Analysieren", function()
				analyze_file(path_input:text())
			end),
		}),
		status_lbl,
		progress_bar,
		result_box,
		hist_canvas,
		ui.hbox({ spacing = 6 }, {
			ui.button("Bericht als JSON speichern…", function()
				if not current_report then
					ui.message_box("Hinweis", "Bitte zuerst eine Datei analysieren.", {
						owner = win,
						icon = "info",
					})
					return
				end
				local dst = ui.save_file_dialog({
					owner = win,
					title = "Analyse-Bericht speichern",
					default_name = current_report.name .. ".hashes.json",
					default_ext = "json",
					filters = {
						{ name = "JSON-Dateien (*.json)", pattern = "*.json" },
						{ name = "Alle Dateien (*.*)", pattern = "*.*" },
					},
				})
				if dst then
					local payload = assert(json.encode(current_report, { pretty = true }))
					local ok, werr = fs.write_file(dst, payload .. "\n")
					if ok then
						status_lbl:set_text("Bericht gespeichert: " .. path.base(dst))
					else
						ui.message_box("Speicherfehler", tostring(werr), { owner = win, icon = "error" })
					end
				end
			end),
			ui.spacer(),
			ui.button("Schließen", function()
				win:close()
			end),
		}),
	}),
})

if arg[1] and arg[1] ~= "" then
	path_input:set_text(arg[1])
	analyze_file(arg[1])
end

assert(ui.run(win))
