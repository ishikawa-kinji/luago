-- Vorlage für eine Mehrdatei-LuaGo-App (läuft direkt UND als gebündelte .exe)
--
-- Direkt ausführen:
--   luago.exe examples\bundled_app\main.lua hallo welt
--
-- Eigenständige .exe erstellen:
--   luago.exe build examples\bundled_app\main.lua --dir examples\bundled_app -o bundled_app.exe
--   .\bundled_app.exe hallo welt

local lg = require("luago")
local fs = require("fs")
local path = require("path")

-- Im ungebündelten Modus den eigenen Projektordner in package.path ergänzen,
-- damit require("lib.format") unabhängig vom aktuellen Arbeitsverzeichnis klappt.
local script_dir = "."
if not lg.bundled then
	local script_path = path.abs(arg[0] or "main.lua") or (arg[0] or "main.lua")
	script_dir = path.dir(script_path)
	local pattern = path.to_slash(path.join(script_dir, "?.lua"))
	local init_pattern = path.to_slash(path.join(script_dir, "?", "init.lua"))
	package.path = pattern .. ";" .. init_pattern .. ";" .. package.path
end

local format = require("lib.format")

-- Best-Practice-Helfer: liest Assets transparent aus dem Bundle oder vom Dateisystem.
local function load_asset(rel_path)
	if lg.bundled then
		return lg.read_asset(rel_path)
	end
	return fs.read_file(path.join(script_dir, path.from_slash(rel_path)))
end

local banner, err = load_asset("assets/banner.txt")
if banner then
	print(banner)
else
	io.stderr:write("Hinweis: Banner-Asset nicht gefunden: " .. tostring(err) .. "\n")
end

local mode = lg.bundled and "gebündelt (standalone exe)" or "direkt (Dateisystem)"
local args_str = #arg > 0 and table.concat(arg, ", ") or "(keine)"

local info_lines = {
	"Modus:     " .. mode,
	"LuaGo:     " .. lg.version .. " (" .. lg.os .. "/" .. lg.arch .. ")",
	"Argumente: " .. args_str,
	"Beispiel:  " .. format.bytes(20480),
}

if lg.bundled then
	local assets = lg.list_assets()
	info_lines[#info_lines + 1] = "Assets:    " .. tostring(#assets) .. " eingebettete Datei(en)"
	for _, name in ipairs(assets) do
		info_lines[#info_lines + 1] = "  - " .. name
	end
end

print(format.box("Bundled App Status", info_lines))
