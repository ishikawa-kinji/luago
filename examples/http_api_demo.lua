-- Integriertes Praxisbeispiel für Phase 10:
-- Kombiniert http (Server + Client), cli, log, regex, template, uuid, scope & async
--
-- Nutzung:
--   luago.exe examples\http_api_demo.lua --self-test
--   luago.exe examples\http_api_demo.lua --port 8080

local http = require("http")
local cli = require("cli")
local log = require("log")
local regex = require("regex")
local template = require("template")
local uuid = require("uuid")
local async = require("async")
local proc = require("process")

local parsed, perr, usage = cli.parse(arg, {
	name = "http_api_demo.lua",
	description = "Kleine REST- & HTML-API-Demo mit allen Phase-10-Modulen.",
	flags = {
		{ name = "port", short = "p", type = "int", default = 8080, description = "TCP-Port" },
		{ name = "self-test", type = "bool", default = false, description = "Startet kurz lokal, testet GET/POST und beendet sich" },
		{ name = "json-logs", type = "bool", default = false, description = "Logs als JSON ausgeben" },
	},
})
if not parsed then
	io.stderr:write("Fehler: " .. perr .. "\n\n" .. usage)
	proc.exit(2)
end
if parsed.help then
	print(usage)
	proc.exit(0)
end

log.set_format(parsed.flags["json-logs"] and "json" or "text")
log.set_level("info")

local item_route = assert(regex.compile([[^/api/items/(?P<id>[0-9a-fA-F-]+)$]]))
local html_page = assert(template.compile([[<!DOCTYPE html>
<html lang="de"><head><meta charset="utf-8"><title>{{.Title}}</title></head>
<body>
  <h1>{{.Title}}</h1>
  <ul>{{range .Items}}<li><strong>{{.Name}}</strong> ({{.ID}})</li>{{end}}</ul>
</body></html>]], { html = true }))

local items = {}
local function add_item(name)
	local item = { id = uuid.v7(), name = name }
	items[#items + 1] = item
	return item
end
add_item("Erster Eintrag")

local function find_item(id)
	for _, it in ipairs(items) do
		if it.id == id then
			return it
		end
	end
	return nil
end

local function handler(req, res)
	local req_id = uuid.v4()
	local rlog = log.new({ level = "info", format = parsed.flags["json-logs"] and "json" or "text", fields = { req_id = string.sub(req_id, 1, 8) } })
	rlog:info("http request", { method = req.method, path = req.path })

	if req.path == "/" and req.method == "GET" then
		local view_items = {}
		for _, it in ipairs(items) do
			view_items[#view_items + 1] = { ID = it.id, Name = it.name }
		end
		local html, herr = html_page:render({ Title = "LuaGo Phase-10 API", Items = view_items })
		if not html then
			res:text(herr, 500)
			return
		end
		res:html(html)
		return
	end

	if req.path == "/api/items" and req.method == "GET" then
		res:json({ count = #items, items = items })
		return
	end

	if req.path == "/api/items" and req.method == "POST" then
		local payload, jerr = req:json()
		if not payload or type(payload.name) ~= "string" or payload.name == "" then
			res:json({ error = jerr or "Feld 'name' erforderlich" }, 400)
			return
		end
		local created = add_item(payload.name)
		res:json(created, 201)
		return
	end

	local cap = item_route:captures(req.path)
	if cap and req.method == "GET" then
		local found = find_item(cap.id)
		if not found then
			res:json({ error = "not found" }, 404)
			return
		end
		res:json(found)
		return
	end

	res:json({ error = "route not found" }, 404)
end

if parsed.flags["self-test"] then
	async.run(function()
		with(assert(http.listen("127.0.0.1:0", handler)), function(srv)
			local base = srv:url()
			local r_post = async.await(http.post(base .. "/api/items", nil, { json = { name = "Phase 10 Live" } }))
			assert(r_post.status == 201)
			local created = assert(r_post:json())

			local r_one = async.await(http.get(base .. "/api/items/" .. created.id))
			assert(r_one.status == 200 and assert(r_one:json()).name == "Phase 10 Live")

			local r_list = async.await(http.get(base .. "/api/items"))
			local list = assert(r_list:json())

			local r_html = async.await(http.get(base .. "/"))
			assert(r_html.status == 200 and string.find(r_html.body, "Phase 10 Live", 1, true))

			local rows = {}
			for _, it in ipairs(list.items) do
				rows[#rows + 1] = { it.id, it.name, cli.color("OK", "green") }
			end
			print("\n" .. cli.table({ "UUIDv7", "Name", "Status" }, rows, { border = "ascii" }))
			print(cli.color("Self-Test erfolgreich abgeschlossen!", "bold,green"))
		end)
	end)
	proc.exit(0)
end

local bind = "127.0.0.1:" .. tostring(parsed.flags.port)
async.run(function()
	local srv = assert(http.listen(bind, handler))
	print(cli.color("LuaGo API-Server läuft auf " .. srv:url(), "bold,cyan"))
	async.await(srv:wait())
end)
