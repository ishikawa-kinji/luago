local csv = require("csv")
local xml = require("xml")
local ini = require("ini")
local yaml = require("yaml")
local toml = require("toml")
local fs = require("fs")
local path = require("path")
local proc = require("process")
local buffer = require("buffer")

scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-formats-*"))
	defer(fs.remove_all, tmp)

	-- 1. CSV
	do
		local raw = "name;city;note\nAlice;Berlin;\"Hello; World\"\nBob;Muenchen;\"Line1\nLine2\"\n"
		local rows, headers = assert(csv.decode(raw, { delimiter = ";", headers = true }))
		assert(#headers == 3 and headers[1] == "name" and headers[3] == "note")
		assert(#rows == 2)
		assert(rows[1].name == "Alice" and rows[1].note == "Hello; World")
		assert(rows[2].city == "Muenchen" and rows[2].note == "Line1\nLine2")

		local arr = assert(csv.decode(buffer.new("a,b\n1,2\n")))
		assert(#arr == 2 and arr[2][1] == "1" and arr[2][2] == "2")

		local enc = assert(csv.encode(rows, { delimiter = ";", headers = { "name", "city" } }))
		local round = assert(csv.decode(enc, { delimiter = ";", headers = true }))
		assert(#round == 2 and round[1].city == "Berlin" and round[2].name == "Bob")

		local csv_path = path.join(tmp, "data.csv")
		assert(csv.write_file(csv_path, { { a = "1", b = "2" } }))
		local loaded = assert(csv.read_file(csv_path, { headers = true }))
		assert(loaded[1].a == "1" and loaded[1].b == "2")
	end

	-- 2. XML
	do
		local raw = [[<?xml version="1.0"?><catalog><book id="1"><title>Lua &amp; Go</title></book><book id="2"><title>Zero CGO</title></book></catalog>]]
		local root = assert(xml.decode(raw))
		assert(root.tag == "catalog" and #root.children == 2)
		local first = xml.find(root, "book")
		assert(first and first.attrs.id == "1")
		local titles = xml.find_all(root, "title")
		assert(#titles == 2 and titles[1].text == "Lua & Go" and titles[2].text == "Zero CGO")

		local enc = assert(xml.encode(root, { pretty = true, header = true }))
		assert(string.find(enc, "<?xml version=", 1, true))
		assert(string.find(enc, "Lua &amp; Go", 1, true))
		local root2 = assert(xml.decode(enc))
		assert(#xml.find_all(root2, "book") == 2)

		local xml_path = path.join(tmp, "doc.xml")
		assert(xml.write_file(xml_path, { tag = "ping", attrs = { ok = "true" } }))
		local loaded = assert(xml.read_file(xml_path))
		assert(loaded.tag == "ping" and loaded.attrs.ok == "true")

		local bad, err = xml.decode("<unclosed>")
		assert(bad == nil and type(err) == "string")
	end

	-- 3. INI & .env
	do
		local raw = [[
# global comment
title = Demo App

[server]
host = 127.0.0.1 ; inline comment
port = 8080
debug = true
ratio = 0.5
]]
		local cfg = assert(ini.decode(raw, { parse_types = true }))
		assert(cfg.title == "Demo App")
		assert(cfg.server.host == "127.0.0.1")
		assert(cfg.server.port == 8080)
		assert(cfg.server.debug == true)
		assert(cfg.server.ratio == 0.5)

		local enc = ini.encode(cfg)
		local cfg2 = assert(ini.decode(enc, { parse_types = true }))
		assert(cfg2.server.port == 8080 and cfg2.title == "Demo App")

		local ini_path = path.join(tmp, "app.ini")
		assert(ini.write_file(ini_path, { app = { name = "LuaGo #1" } }))
		local loaded = assert(ini.read_file(ini_path))
		assert(loaded.app.name == "LuaGo #1")

		local env_map = assert(ini.parse_dotenv([[
# comment
export LUAGO_TEST_A=hello
LUAGO_TEST_B="line1\nline2"
LUAGO_TEST_C='raw $val #notcomment'
]]))
		assert(env_map.LUAGO_TEST_A == "hello")
		assert(env_map.LUAGO_TEST_B == "line1\nline2")
		assert(env_map.LUAGO_TEST_C == "raw $val #notcomment")

		local env_key = "LUAGO_DOTENV_TEST_KEY_PHASE9"
		defer(proc.unsetenv, env_key)
		proc.setenv(env_key, "original")
		local env_path = path.join(tmp, ".env")
		assert(fs.write_file(env_path, env_key .. "=from_file\n"))
		assert(ini.load_dotenv(env_path, { override = false }))
		assert(proc.getenv(env_key) == "original")
		assert(ini.load_dotenv(env_path, { override = true }))
		assert(proc.getenv(env_key) == "from_file")
	end

	-- 4. YAML
	do
		local raw = [[
name: luago
version: 9
enabled: true
tags:
  - go
  - lua
nested:
  port: 8080
]]
		local data = assert(yaml.decode(raw))
		assert(data.name == "luago" and data.version == 9 and data.enabled == true)
		assert(#data.tags == 2 and data.tags[2] == "lua")
		assert(data.nested.port == 8080)

		local docs = assert(yaml.decode_all("a: 1\n---\na: 2\n"))
		assert(#docs == 2 and docs[1].a == 1 and docs[2].a == 2)

		local enc = assert(yaml.encode(data))
		local back = assert(yaml.decode(enc))
		assert(back.nested.port == 8080 and back.tags[1] == "go")

		local yaml_path = path.join(tmp, "cfg.yaml")
		assert(yaml.write_file(yaml_path, { ok = true, count = 3 }))
		local loaded = assert(yaml.read_file(yaml_path))
		assert(loaded.ok == true and loaded.count == 3)

		-- Circular reference rejected
		local cyc = {}
		cyc.self = cyc
		local bad, err = yaml.encode(cyc)
		assert(bad == nil and type(err) == "string")
	end

	-- 5. TOML
	do
		local raw = [=[
title = "LuaGo Config"
count = 42
pi = 3.14
enabled = true

[server]
host = "localhost"
port = 9000

[[items]]
name = "alpha"

[[items]]
name = "beta"
]=]
		local cfg = assert(toml.decode(raw))
		assert(cfg.title == "LuaGo Config" and cfg.count == 42 and cfg.enabled == true)
		assert(cfg.server.port == 9000)
		assert(#cfg.items == 2 and cfg.items[2].name == "beta")

		local enc = assert(toml.encode(cfg))
		local back = assert(toml.decode(enc))
		assert(back.server.host == "localhost" and back.items[1].name == "alpha")

		local toml_path = path.join(tmp, "cfg.toml")
		assert(toml.write_file(toml_path, { app = { name = "demo" } }))
		local loaded = assert(toml.read_file(toml_path))
		assert(loaded.app.name == "demo")

		local bad, err = toml.decode("= invalid toml")
		assert(bad == nil and type(err) == "string")
	end
end)
