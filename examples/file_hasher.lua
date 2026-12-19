-- Rekursiver SHA-256-Prüfsummen-Generator & Integritätsprüfer
--
-- Nutzung:
--   luago.exe examples\file_hasher.lua [dir]
--   luago.exe examples\file_hasher.lua [dir] --write manifest.json
--   luago.exe examples\file_hasher.lua [dir] --verify manifest.json
--   luago.exe examples\file_hasher.lua [dir] --json
--
-- Optionen:
--   --write <datei>   Schreibt ein JSON-Manifest mit allen SHA-256-Hashes
--   --verify <datei>  Prüft das Verzeichnis gegen ein vorhandenes Manifest (Exit 1 bei Abweichung)
--   --json            Gibt die Dateiliste als JSON auf stdout aus
--   -h, --help        Zeigt diese Hilfe an

local fs = require("fs")
local path = require("path")
local crypto = require("crypto")
local json = require("json")
local time = require("time")
local proc = require("process")

local SKIP_DIRS = {
	[".git"] = true,
	["dist"] = true,
	["node_modules"] = true,
}

local function print_usage()
	print("Nutzung: luago.exe examples\\file_hasher.lua [dir] [--write <json> | --verify <json>] [--json]")
end

local function parse_args(argv)
	local opts = {
		root = ".",
		write_path = nil,
		verify_path = nil,
		as_json = false,
		help = false,
	}
	local root_set = false
	local i = 1
	while i <= #argv do
		local a = argv[i]
		if a == "-h" or a == "--help" then
			opts.help = true
			return opts
		elseif a == "--json" then
			opts.as_json = true
		elseif a == "--write" then
			i = i + 1
			if not argv[i] then
				return nil, "Option --write benötigt einen Dateipfad"
			end
			opts.write_path = argv[i]
		elseif a == "--verify" then
			i = i + 1
			if not argv[i] then
				return nil, "Option --verify benötigt einen Dateipfad"
			end
			opts.verify_path = argv[i]
		elseif string.sub(a, 1, 1) == "-" then
			return nil, "Unbekannte Option: " .. a
		elseif not root_set then
			opts.root = a
			root_set = true
		else
			return nil, "Unerwartetes Argument: " .. a
		end
		i = i + 1
	end
	if opts.write_path and opts.verify_path then
		return nil, "--write und --verify können nicht kombiniert werden"
	end
	return opts
end

local function scan_dir(root, exclude_abs)
	local files = {}
	local names = {}
	local total_bytes = 0

	local ok, err = fs.walk(root, function(entry)
		if entry.is_dir then
			if entry.rel ~= "." and SKIP_DIRS[entry.name] then
				return false
			end
			return true
		end

		local entry_abs = path.abs(entry.path)
		if exclude_abs and entry_abs and string.lower(entry_abs) == string.lower(exclude_abs) then
			return true
		end

		local data, read_err = fs.read_file(entry.path)
		if not data then
			io.stderr:write("Warnung: Kann Datei nicht lesen: " .. entry.path .. " (" .. tostring(read_err) .. ")\n")
			return true
		end

		local rel = path.to_slash(entry.rel)
		files[rel] = {
			sha256 = crypto.sha256(data),
			size = #data,
		}
		names[#names + 1] = rel
		total_bytes = total_bytes + #data
		return true
	end)
	if not ok then
		return nil, err
	end

	table.sort(names)
	return files, nil, names, total_bytes
end

local opts, parse_err = parse_args(arg)
if not opts then
	io.stderr:write("Fehler: " .. tostring(parse_err) .. "\n")
	print_usage()
	proc.exit(2)
end
if opts.help then
	print_usage()
	proc.exit(0)
end

if not fs.is_dir(opts.root) then
	io.stderr:write("Fehler: Verzeichnis existiert nicht: " .. opts.root .. "\n")
	proc.exit(1)
end

local root_abs = path.abs(opts.root) or opts.root
local exclude_abs = nil
if opts.write_path then
	exclude_abs = path.abs(opts.write_path)
elseif opts.verify_path then
	exclude_abs = path.abs(opts.verify_path)
end

local sw = time.stopwatch()
local files, scan_err, names, total_bytes = scan_dir(root_abs, exclude_abs)
if not files then
	io.stderr:write("Scan-Fehler: " .. tostring(scan_err) .. "\n")
	proc.exit(1)
end
local elapsed_ms = sw:elapsed_ms()

local manifest = {
	generated_at = time.format_rfc3339(),
	root = path.to_slash(root_abs),
	file_count = #names,
	total_bytes = total_bytes,
	files = files,
}

if opts.write_path then
	local encoded, enc_err = json.encode(manifest, { pretty = true })
	if not encoded then
		io.stderr:write("JSON-Fehler: " .. tostring(enc_err) .. "\n")
		proc.exit(1)
	end
	local ok, werr = fs.write_file(opts.write_path, encoded .. "\n")
	if not ok then
		io.stderr:write("Schreibfehler: " .. tostring(werr) .. "\n")
		proc.exit(1)
	end
	print(string.format("Manifest geschrieben: %s (%d Dateien, %d Bytes, %.1f ms)",
		opts.write_path, #names, total_bytes, elapsed_ms))
	proc.exit(0)
end

if opts.verify_path then
	local raw, rerr = fs.read_file(opts.verify_path)
	if not raw then
		io.stderr:write("Kann Manifest nicht lesen: " .. tostring(rerr) .. "\n")
		proc.exit(1)
	end
	local expected, derr = json.decode(raw)
	if not expected or type(expected.files) ~= "table" then
		io.stderr:write("Ungültiges Manifest: " .. tostring(derr or "Feld 'files' fehlt") .. "\n")
		proc.exit(1)
	end

	local changed, missing, added = {}, {}, {}
	for rel, info in pairs(expected.files) do
		local cur = files[rel]
		if not cur then
			missing[#missing + 1] = rel
		elseif cur.sha256 ~= info.sha256 then
			changed[#changed + 1] = rel
		end
	end
	for rel in pairs(files) do
		if not expected.files[rel] then
			added[#added + 1] = rel
		end
	end
	table.sort(changed)
	table.sort(missing)
	table.sort(added)

	if #changed == 0 and #missing == 0 and #added == 0 then
		print(string.format("OK: Alle %d Dateien stimmen überein (%.1f ms).", #names, elapsed_ms))
		proc.exit(0)
	end

	for _, rel in ipairs(changed) do
		print("GEAENDERT  " .. rel)
	end
	for _, rel in ipairs(missing) do
		print("FEHLT      " .. rel)
	end
	for _, rel in ipairs(added) do
		print("NEU        " .. rel)
	end
	io.stderr:write(string.format("ABWEICHUNG: %d geändert, %d fehlt, %d neu (%.1f ms)\n",
		#changed, #missing, #added, elapsed_ms))
	proc.exit(1)
end

if opts.as_json then
	print(assert(json.encode(manifest, { pretty = true })))
	proc.exit(0)
end

for _, rel in ipairs(names) do
	print(string.format("%s  %s", files[rel].sha256, rel))
end
print(string.format("\n%d Dateien, %d Bytes in %.1f ms", #names, total_bytes, elapsed_ms))
