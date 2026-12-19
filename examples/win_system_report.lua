-- Windows-System- & Umgebungs-Inventar (Read-Only, keine Admin-Rechte nötig)
--
-- Nutzung:
--   luago.exe examples\win_system_report.lua
--   luago.exe examples\win_system_report.lua --json
--   luago.exe examples\win_system_report.lua --json -o report.json

local lg = require("luago")
local proc = require("process")
local fs = require("fs")
local json = require("json")
local time = require("time")

local function print_usage()
	print("Nutzung: luago.exe examples\\win_system_report.lua [--json] [-o <datei>]")
end

local opts = {
	as_json = false,
	out_path = nil,
}

local i = 1
while i <= #arg do
	local a = arg[i]
	if a == "-h" or a == "--help" then
		print_usage()
		proc.exit(0)
	elseif a == "--json" then
		opts.as_json = true
	elseif a == "-o" or a == "--out" then
		i = i + 1
		if not arg[i] then
			io.stderr:write("Option -o benötigt einen Dateipfad\n")
			proc.exit(2)
		end
		opts.out_path = arg[i]
	else
		io.stderr:write("Unbekanntes Argument: " .. a .. "\n")
		print_usage()
		proc.exit(2)
	end
	i = i + 1
end

local env_keys = {
	"COMPUTERNAME",
	"USERNAME",
	"USER",
	"OS",
	"NUMBER_OF_PROCESSORS",
	"USERPROFILE",
	"HOME",
	"TEMP",
	"SHELL",
}

local env_map = {}
for _, key in ipairs(env_keys) do
	local val = proc.getenv(key)
	if val and val ~= "" then
		env_map[key] = val
	end
end

local report = {
	generated_at = time.format_rfc3339(),
	runtime = {
		version = lg.version,
		os = lg.os,
		arch = lg.arch,
		go_version = lg.go_version,
		bundled = lg.bundled,
		pid = proc.pid(),
		cwd = fs.cwd(),
	},
	env = env_map,
}

if lg.os == "windows" then
	local reg = require("registry")
	local cv_key = [[SOFTWARE\Microsoft\Windows NT\CurrentVersion]]
	local cpu_key = [[HARDWARE\DESCRIPTION\System\CentralProcessor\0]]
	local run_key = [[Software\Microsoft\Windows\CurrentVersion\Run]]

	local function reg_get_opt(root, subkey, name)
		local val = reg.get(root, subkey, name)
		return val
	end

	report.windows = {
		product_name = reg_get_opt(reg.HKLM, cv_key, "ProductName"),
		display_version = reg_get_opt(reg.HKLM, cv_key, "DisplayVersion"),
		current_build = reg_get_opt(reg.HKLM, cv_key, "CurrentBuild"),
		ubr = reg_get_opt(reg.HKLM, cv_key, "UBR"),
		cpu_name = reg_get_opt(reg.HKLM, cpu_key, "ProcessorNameString"),
		cpu_mhz = reg_get_opt(reg.HKLM, cpu_key, "~MHz"),
	}

	local startup_names = json.array()
	local ok, values = pcall(function()
		return reg.list_values(reg.HKCU, run_key)
	end)
	if ok and type(values) == "table" then
		for _, name in ipairs(values) do
			startup_names[#startup_names + 1] = name
		end
		table.sort(startup_names)
	end
	report.windows.hkcu_run_entries = startup_names
end

local output
if opts.as_json then
	output = assert(json.encode(report, { pretty = true }))
else
	local lines = {
		"=== LuaGo System-Bericht ===",
		"Zeitpunkt:   " .. report.generated_at,
		"LuaGo:       " .. report.runtime.version .. " (" .. report.runtime.go_version .. ")",
		"Plattform:   " .. report.runtime.os .. "/" .. report.runtime.arch,
		"Arbeitsverz: " .. tostring(report.runtime.cwd),
		"PID:         " .. tostring(report.runtime.pid),
	}

	if report.windows then
		local w = report.windows
		lines[#lines + 1] = ""
		lines[#lines + 1] = "[Windows]"
		lines[#lines + 1] = "  System:    " .. tostring(w.product_name or "n/a")
		if w.display_version then
			lines[#lines + 1] = "  Release:   " .. tostring(w.display_version)
		end
		if w.current_build then
			local build = tostring(w.current_build)
			if w.ubr then
				build = build .. "." .. tostring(w.ubr)
			end
			lines[#lines + 1] = "  Build:     " .. build
		end
		if w.cpu_name then
			local cpu = tostring(w.cpu_name)
			if w.cpu_mhz then
				cpu = cpu .. string.format(" (%s MHz)", tostring(w.cpu_mhz))
			end
			lines[#lines + 1] = "  CPU:       " .. cpu
		end
		lines[#lines + 1] = "  Autostart: " .. tostring(#w.hkcu_run_entries) .. " HKCU-Einträge"
		for _, entry in ipairs(w.hkcu_run_entries) do
			lines[#lines + 1] = "    - " .. entry
		end
	end

	lines[#lines + 1] = ""
	lines[#lines + 1] = "[Umgebung]"
	for _, key in ipairs(env_keys) do
		if env_map[key] then
			lines[#lines + 1] = string.format("  %-22s %s", key .. ":", env_map[key])
		end
	end

	output = table.concat(lines, "\n")
end

if opts.out_path then
	local ok, err = fs.write_file(opts.out_path, output .. "\n")
	if not ok then
		io.stderr:write("Schreibfehler: " .. tostring(err) .. "\n")
		proc.exit(1)
	end
	print("Bericht geschrieben: " .. opts.out_path)
else
	print(output)
end
