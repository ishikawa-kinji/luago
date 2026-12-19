-- Headless 2D-Balkendiagramm-Generator (canvas -> PNG ohne GUI-Fenster)
--
-- Nutzung:
--   luago.exe examples\image_generator.lua -o report_chart.png
--   luago.exe examples\image_generator.lua --title "Build-Zeiten (s)" --data stats.json -o chart.png
--
-- JSON-Format für --data:
--   {
--     "title": "Meine Metriken",
--     "items": [
--       { "label": "API",  "value": 42, "color": "#38bdf8" },
--       { "label": "Auth", "value": 28, "color": "#34d399" }
--     ]
--   }

local canvas = require("canvas")
local json = require("json")
local fs = require("fs")
local time = require("time")
local proc = require("process")

local DEFAULT_PALETTE = {
	"#38bdf8",
	"#34d399",
	"#fbbf24",
	"#f472b6",
	"#a78bfa",
	"#fb7185",
}

local function print_usage()
	print("Nutzung: luago.exe examples\\image_generator.lua [-o <datei.png>] [--title <text>] [--data <stats.json>]")
end

local opts = {
	out_path = "report_chart.png",
	title = nil,
	data_path = nil,
}

local i = 1
while i <= #arg do
	local a = arg[i]
	if a == "-h" or a == "--help" then
		print_usage()
		proc.exit(0)
	elseif a == "-o" or a == "--out" then
		i = i + 1
		if not arg[i] then
			io.stderr:write("Option -o benötigt einen Dateipfad\n")
			proc.exit(2)
		end
		opts.out_path = arg[i]
	elseif a == "--title" then
		i = i + 1
		if not arg[i] then
			io.stderr:write("Option --title benötigt einen Text\n")
			proc.exit(2)
		end
		opts.title = arg[i]
	elseif a == "--data" then
		i = i + 1
		if not arg[i] then
			io.stderr:write("Option --data benötigt einen Dateipfad\n")
			proc.exit(2)
		end
		opts.data_path = arg[i]
	else
		io.stderr:write("Unbekanntes Argument: " .. a .. "\n")
		print_usage()
		proc.exit(2)
	end
	i = i + 1
end

local dataset = {
	title = "LuaGo Beispiel-Metriken (ms)",
	items = {
		{ label = "Stdlib",  value = 18, color = "#38bdf8" },
		{ label = "Async",   value = 34, color = "#34d399" },
		{ label = "Net",     value = 52, color = "#fbbf24" },
		{ label = "Crypto",  value = 26, color = "#a78bfa" },
		{ label = "Canvas",  value = 41, color = "#f472b6" },
		{ label = "Audio",   value = 63, color = "#fb7185" },
	},
}

if opts.data_path then
	local raw, rerr = fs.read_file(opts.data_path)
	if not raw then
		io.stderr:write("Kann Daten-Datei nicht lesen: " .. tostring(rerr) .. "\n")
		proc.exit(1)
	end
	local parsed, derr = json.decode(raw)
	if not parsed or type(parsed.items) ~= "table" or #parsed.items == 0 then
		io.stderr:write("Ungültiges JSON-Format: " .. tostring(derr or "'items' fehlt oder ist leer") .. "\n")
		proc.exit(1)
	end
	dataset = parsed
end

local title = opts.title or dataset.title or "Diagramm"
local items = dataset.items
local max_val = 0
for _, item in ipairs(items) do
	local v = tonumber(item.value) or 0
	if v > max_val then
		max_val = v
	end
end
if max_val <= 0 then
	max_val = 1
end

local W, H = 720, 420
local c = canvas.new(W, H)

-- Hintergrund & Karte
c:clear("#0f172a")
c:set_color("#1e293b")
c:fill_rounded_rect(18, 18, W - 36, H - 36, 12)
c:set_color("#334155")
c:set_line_width(2)
c:stroke_rect(18, 18, W - 36, H - 36)

-- Titel & Zeitstempel
c:set_color("#f8fafc")
c:draw_text(title, 42, 36, 2)
c:set_color("#94a3b8")
c:draw_text("Erzeugt: " .. time.format_rfc3339(), 42, 62, 1)

-- Diagrammbereich
local plot_x = 76
local plot_y = 98
local plot_w = W - 118
local plot_h = 248
local grid_steps = 4

c:set_line_width(1)
for s = 0, grid_steps do
	local frac = s / grid_steps
	local y = math.floor(plot_y + plot_h - frac * plot_h + 0.5)
	c:set_color(s == 0 and "#64748b" or "#334155")
	c:draw_line(plot_x, y, plot_x + plot_w, y)

	local tick_val = math.floor(max_val * frac + 0.5)
	local tick_str = tostring(tick_val)
	local tw = c:measure_text(tick_str, 1)
	c:set_color("#94a3b8")
	c:draw_text(tick_str, plot_x - tw - 10, y - 4, 1)
end

-- Balken
local count = #items
local slot_w = plot_w / count
local bar_w = math.max(16, math.floor(slot_w * 0.58))

for idx, item in ipairs(items) do
	local v = math.max(0, tonumber(item.value) or 0)
	local bar_h = math.floor((v / max_val) * (plot_h - 8) + 0.5)
	local bx = math.floor(plot_x + (idx - 0.5) * slot_w - bar_w / 2 + 0.5)
	local by = plot_y + plot_h - bar_h
	local color = item.color or DEFAULT_PALETTE[((idx - 1) % #DEFAULT_PALETTE) + 1]

	if bar_h > 0 then
		c:set_color(color)
		c:fill_rounded_rect(bx, by, bar_w, bar_h, math.min(6, math.floor(bar_h / 2)))
	end

	local val_str = tostring(item.value)
	local vw = c:measure_text(val_str, 1)
	c:set_color("#e2e8f0")
	c:draw_text(val_str, math.floor(bx + (bar_w - vw) / 2), by - 14, 1)

	local label = tostring(item.label or "")
	local lw = c:measure_text(label, 1)
	c:set_color("#cbd5e1")
	c:draw_text(label, math.floor(bx + (bar_w - lw) / 2), plot_y + plot_h + 12, 1)
end

local ok, err = c:save_png(opts.out_path)
if not ok then
	io.stderr:write("PNG-Export fehlgeschlagen: " .. tostring(err) .. "\n")
	proc.exit(1)
end

local st = fs.stat(opts.out_path)
local size_str = st and (tostring(st.size) .. " Bytes") or "?"
print(string.format("Diagramm gespeichert: %s (%dx%d px, %s)", opts.out_path, W, H, size_str))
