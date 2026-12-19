-- Praxisbeispiel für Phase 9: Daten-, Config-, Kompressions- & Archiv-Module
--
-- Start:
--   luago.exe examples\formats_archive_demo.lua

local csv = require("csv")
local xml = require("xml")
local ini = require("ini")
local yaml = require("yaml")
local toml = require("toml")
local compress = require("compress")
local archive = require("archive")
local fs = require("fs")
local path = require("path")

print("=== LuaGo Formats & Archives Demo ===")

scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-formats-demo-*"))
	defer(fs.remove_all, tmp)

	-- 1. Config-Formate (YAML, TOML, INI)
	local cfg = assert(yaml.decode([[
service:
  name: demo-api
  port: 8080
features:
  - csv
  - zstd
]]))
	local toml_text = assert(toml.encode(cfg))
	local ini_text = ini.encode({ server = { name = cfg.service.name, port = cfg.service.port } })
	print("TOML Config:\n" .. toml_text)

	-- 2. CSV -> XML Konvertierung
	local csv_raw = "id;name;role\n1;Alice;Admin\n2;Bob;User\n"
	local rows = assert(csv.decode(csv_raw, { delimiter = ";", headers = true }))
	local children = {}
	for _, r in ipairs(rows) do
		children[#children + 1] = {
			tag = "user",
			attrs = { id = r.id },
			children = {
				{ tag = "name", text = r.name },
				{ tag = "role", text = r.role },
			},
		}
	end
	local xml_text = assert(xml.encode({ tag = "users", children = children }, { pretty = true, header = true }))
	print("XML Export:\n" .. xml_text)

	-- 3. Zstd-Kompression
	local big = string.rep(xml_text, 20)
	local packed = assert(compress.zstd_compress(big, "default"))
	print(string.format("Zstd: %d Bytes -> %d Bytes (%.1f%%)", #big, #packed, (#packed / #big) * 100))

	-- 4. ZIP-Backup mit `with(...)` erstellen und prüfen
	local zip_path = path.join(tmp, "backup.zip")
	with(assert(archive.create_zip(zip_path)), function(zw)
		assert(zw:add_bytes("config.toml", toml_text))
		assert(zw:add_bytes("config.ini", ini_text))
		assert(zw:add_bytes("users.xml", xml_text))
		assert(zw:add_bytes("users.xml.zst", packed))
	end)
	with(assert(archive.open_zip(zip_path)), function(zr)
		local entries = assert(zr:list())
		print(string.format("ZIP enthält %d Dateien:", #entries))
		for _, e in ipairs(entries) do
			print(string.format("  - %-16s %d -> %d Bytes", e.name, e.size, e.compressed_size))
		end
	end)

	-- 5. TAR.GZ Archiv
	local tgz_path = path.join(tmp, "backup.tar.gz")
	assert(archive.tar_create(tgz_path, {
		["config.toml"] = toml_text,
		["users.xml"] = xml_text,
	}))
	print("TAR.GZ erstellt:", (assert(fs.stat(tgz_path))).size, "Bytes")
end)

print("=== Demo erfolgreich beendet ===")
