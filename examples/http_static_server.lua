-- Minimaler nebenläufiger HTTP/1.1-Server für statische Dateien + /api/status
--
-- Nutzung:
--   luago.exe examples\http_static_server.lua --port 8080 --dir docs
--   luago.exe examples\http_static_server.lua --host 127.0.0.1 --port 3000 --dir .
--   luago.exe examples\http_static_server.lua --self-test

local async = require("async")
local net = require("net")
local fs = require("fs")
local path = require("path")
local json = require("json")
local time = require("time")
local lg = require("luago")
local proc = require("process")

local MIME_TYPES = {
	[".html"] = "text/html; charset=utf-8",
	[".htm"]  = "text/html; charset=utf-8",
	[".css"]  = "text/css; charset=utf-8",
	[".js"]   = "application/javascript; charset=utf-8",
	[".json"] = "application/json; charset=utf-8",
	[".md"]   = "text/markdown; charset=utf-8",
	[".txt"]  = "text/plain; charset=utf-8",
	[".lua"]  = "text/plain; charset=utf-8",
	[".png"]  = "image/png",
	[".jpg"]  = "image/jpeg",
	[".jpeg"] = "image/jpeg",
	[".gif"]  = "image/gif",
	[".svg"]  = "image/svg+xml",
	[".ico"]  = "image/x-icon",
}

local function print_usage()
	print("Nutzung: luago.exe examples\\http_static_server.lua [--host <ip>] [--port <n>] [--dir <ordner>] [--self-test]")
end

local function parse_args(argv)
	local opts = {
		host = "127.0.0.1",
		port = 8080,
		dir = "docs",
		self_test = false,
		help = false,
	}
	local i = 1
	while i <= #argv do
		local a = argv[i]
		if a == "-h" or a == "--help" then
			opts.help = true
			return opts
		elseif a == "--self-test" then
			opts.self_test = true
		elseif a == "--host" then
			i = i + 1
			if not argv[i] then
				return nil, "Option --host benötigt eine Adresse"
			end
			opts.host = argv[i]
		elseif a == "--port" or a == "-p" then
			i = i + 1
			local n = tonumber(argv[i])
			if not n or n < 0 or n > 65535 then
				return nil, "Ungültiger Port: " .. tostring(argv[i])
			end
			opts.port = math.floor(n)
		elseif a == "--dir" or a == "-d" then
			i = i + 1
			if not argv[i] then
				return nil, "Option --dir benötigt einen Ordnerpfad"
			end
			opts.dir = argv[i]
		else
			return nil, "Unbekanntes Argument: " .. a
		end
		i = i + 1
	end
	return opts
end

local function url_decode(s)
	s = string.gsub(s, "%%(%x%x)", function(hex)
		return string.char(tonumber(hex, 16))
	end)
	return s
end

local function html_escape(s)
	s = string.gsub(s, "&", "&amp;")
	s = string.gsub(s, "<", "&lt;")
	s = string.gsub(s, ">", "&gt;")
	s = string.gsub(s, '"', "&quot;")
	return s
end

local function send_response(conn, status_code, reason, content_type, body, method)
	body = body or ""
	local hdr = table.concat({
		string.format("HTTP/1.1 %d %s", status_code, reason),
		"Content-Type: " .. content_type,
		"Content-Length: " .. tostring(#body),
		"Connection: close",
		"",
		"",
	}, "\r\n")
	if method == "HEAD" then
		async.await(conn:write(hdr))
	else
		async.await(conn:write(hdr .. body))
	end
end

local function is_within_root(root_abs, candidate_abs)
	local r = string.lower(path.to_slash(path.clean(root_abs)))
	local c = string.lower(path.to_slash(path.clean(candidate_abs)))
	if r == c then
		return true
	end
	if string.sub(r, -1) ~= "/" then
		r = r .. "/"
	end
	return string.sub(c, 1, #r) == r
end

local function build_dir_listing(url_path, disk_dir)
	local entries, err = fs.list_dir(disk_dir)
	if not entries then
		return nil, err
	end
	table.sort(entries, function(a, b)
		if a.is_dir ~= b.is_dir then
			return a.is_dir
		end
		return string.lower(a.name) < string.lower(b.name)
	end)

	local prefix = url_path
	if string.sub(prefix, -1) ~= "/" then
		prefix = prefix .. "/"
	end

	local lines = {
		"<!DOCTYPE html><html><head><meta charset='utf-8'>",
		"<title>Index von " .. html_escape(url_path) .. "</title>",
		"<style>body{font-family:sans-serif;max-width:720px;margin:2rem auto;padding:0 1rem}li{margin:.3rem 0}</style>",
		"</head><body><h1>Index von " .. html_escape(url_path) .. "</h1><ul>",
	}
	if url_path ~= "/" then
		lines[#lines + 1] = "<li><a href='..'>..</a></li>"
	end
	for _, e in ipairs(entries) do
		local suffix = e.is_dir and "/" or ""
		local href = prefix .. e.name .. suffix
		lines[#lines + 1] = string.format("<li><a href='%s'>%s%s</a></li>",
			html_escape(href), html_escape(e.name), suffix)
	end
	lines[#lines + 1] = "</ul></body></html>"
	return table.concat(lines, "\n")
end

local function handle_client(conn, root_abs, state)
	local ok, err = async.pawait(async.spawn(function()
		local req_line = async.await(conn:read_line({ timeout_ms = 5000 }))
		if not req_line or req_line == "" then
			return
		end
		req_line = string.gsub(req_line, "\r$", "")

		-- Restliche Header lesen bis Leerzeile
		while true do
			local hline = async.await(conn:read_line({ timeout_ms = 5000 }))
			if not hline then
				break
			end
			hline = string.gsub(hline, "\r$", "")
			if hline == "" then
				break
			end
		end

		local method, target = string.match(req_line, "^(%u+)%s+(%S+)%s+HTTP/%d%.%d$")
		if not method or not target then
			send_response(conn, 400, "Bad Request", "text/plain; charset=utf-8", "Ungültige HTTP-Anfrage\n", "GET")
			return
		end

		if method ~= "GET" and method ~= "HEAD" then
			send_response(conn, 405, "Method Not Allowed", "text/plain; charset=utf-8", "Nur GET/HEAD erlaubt\n", method)
			return
		end

		state.requests = state.requests + 1
		local raw_path = string.match(target, "^([^?#]+)") or "/"
		local rel_path = url_decode(raw_path)

		if rel_path == "/api/status" then
			local payload = assert(json.encode({
				status = "ok",
				luago_version = lg.version,
				uptime_sec = math.floor(state.started:elapsed_sec() * 100) / 100,
				time = time.format_rfc3339(),
				requests = state.requests,
			}, { pretty = true }))
			send_response(conn, 200, "OK", "application/json; charset=utf-8", payload .. "\n", method)
			return
		end

		if string.find(rel_path, "%z") then
			send_response(conn, 400, "Bad Request", "text/plain; charset=utf-8", "Ungültiger Pfad\n", method)
			return
		end
		for seg in string.gmatch(rel_path, "[^/]+") do
			if seg == ".." then
				send_response(conn, 400, "Bad Request", "text/plain; charset=utf-8", "Path-Traversal abgelehnt\n", method)
				return
			end
		end

		local trimmed = string.gsub(rel_path, "^/+", "")
		local full_path = trimmed == "" and root_abs or path.join(root_abs, path.from_slash(trimmed))
		local full_abs = path.abs(full_path)
		if not full_abs or not is_within_root(root_abs, full_abs) then
			send_response(conn, 400, "Bad Request", "text/plain; charset=utf-8", "Ungültiger Pfad\n", method)
			return
		end

		if fs.is_dir(full_abs) then
			local index_file = path.join(full_abs, "index.html")
			if fs.is_file(index_file) then
				full_abs = index_file
			else
				local html = build_dir_listing(rel_path, full_abs)
				if not html then
					send_response(conn, 500, "Internal Server Error", "text/plain; charset=utf-8", "Ordner nicht lesbar\n", method)
					return
				end
				send_response(conn, 200, "OK", "text/html; charset=utf-8", html, method)
				return
			end
		end

		if not fs.is_file(full_abs) then
			send_response(conn, 404, "Not Found", "text/plain; charset=utf-8", "404 Not Found: " .. rel_path .. "\n", method)
			return
		end

		local body, rerr = async.await(fs.read_file_async(full_abs))
		if not body then
			send_response(conn, 500, "Internal Server Error", "text/plain; charset=utf-8", tostring(rerr) .. "\n", method)
			return
		end
		local ext = string.lower(path.ext(full_abs) or "")
		local mime = MIME_TYPES[ext] or "application/octet-stream"
		send_response(conn, 200, "OK", mime, body, method)
	end))
	if not ok then
		io.stderr:write("Client-Fehler: " .. tostring(err) .. "\n")
	end
	conn:close()
end

local function http_get(addr, target)
	local cli = async.await(net.tcp_connect(addr, { timeout_ms = 2000 }))
	async.await(cli:write("GET " .. target .. " HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"))
	local chunks = {}
	while true do
		local ok, chunk = async.pawait(cli:read(4096, { timeout_ms = 2000 }))
		if not ok or not chunk or chunk == "" then
			break
		end
		chunks[#chunks + 1] = chunk
	end
	cli:close()
	local raw = table.concat(chunks)
	local head, body = string.match(raw, "^(.-)\r\n\r\n(.*)$")
	return head or "", body or ""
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

local root_dir = opts.dir
if not fs.is_dir(root_dir) then
	root_dir = "."
end
local root_abs = assert(path.abs(root_dir))
local state = {
	started = time.stopwatch(),
	requests = 0,
}

local bind_addr = opts.self_test and "127.0.0.1:0" or net.join_host_port(opts.host, opts.port)
local ln, lerr = net.tcp_listen(bind_addr)
if not ln then
	io.stderr:write("Fehler beim Binden an " .. bind_addr .. ": " .. tostring(lerr) .. "\n")
	proc.exit(1)
end

if opts.self_test then
	async.run(function()
		local srv_addr = ln:addr()
		local srv = async.spawn(function()
			for _ = 1, 2 do
				local conn = async.await(ln:accept({ timeout_ms = 3000 }))
				async.spawn(function()
					handle_client(conn, root_abs, state)
				end)
			end
		end)

		local h1, b1 = http_get(srv_addr, "/api/status")
		assert(string.find(h1, "200 OK", 1, true), "Erwartet 200 OK für /api/status, erhalten: " .. h1)
		local status = assert(json.decode(b1))
		assert(status.status == "ok", "Unerwarteter Status-Body: " .. b1)

		local h2, b2 = http_get(srv_addr, "/")
		assert(string.find(h2, "200 OK", 1, true), "Erwartet 200 OK für /, erhalten: " .. h2)
		assert(#b2 > 0, "Leerer Body für /")

		async.await(srv)
		print(string.format("Self-Test OK (%s): /api/status (ok, requests=%d) & / (%d Bytes)",
			srv_addr, status.requests, #b2))
	end)
	ln:close()
	proc.exit(0)
end

print(string.format("LuaGo HTTP-Server läuft auf http://%s/ (Ordner: %s)", ln:addr(), root_abs))
print("Status-Endpoint: http://" .. ln:addr() .. "/api/status  (Strg+C zum Beenden)")

async.run(function()
	while true do
		local conn, err = async.await(ln:accept())
		if not conn then
			io.stderr:write("Accept-Fehler: " .. tostring(err) .. "\n")
			break
		end
		async.spawn(function()
			handle_client(conn, root_abs, state)
		end)
	end
end)
ln:close()
