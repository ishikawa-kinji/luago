local http = require("http")
local async = require("async")
local fs = require("fs")
local path = require("path")
local json = require("json")

-- 1. URL helpers
do
	local u = assert(http.parse_url("https://user:pass@example.com:8443/api/v1?a=1&b=hello%20world#top"))
	assert(u.scheme == "https")
	assert(u.hostname == "example.com")
	assert(u.port == "8443")
	assert(u.path == "/api/v1")
	assert(u.query.a == "1" and u.query.b == "hello world")
	assert(u.fragment == "top")

	local q = http.encode_query({ foo = "bar baz", x = "1" })
	local dq = assert(http.decode_query(q))
	assert(dq.foo == "bar baz" and dq.x == "1")
end

-- 2. Async HTTP server + client round-trip (completely local 127.0.0.1:0)
scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-http-*"))
	defer(fs.remove_all, tmp)

	async.run(function()
		local srv = assert(http.listen("127.0.0.1:0", function(req, res)
			if req.path == "/hello" then
				res:header("X-LuaGo", "phase10"):json({
					method = req.method,
					name = req.query.name or "world",
					hdr = req.headers["x-client"],
				})
				return
			end
			if req.path == "/echo-json" then
				local data = assert(req:json())
				res:json({ received = data, ok = true }, 201)
				return
			end
			if req.path == "/echo-form" then
				res:json({ ct = req.headers["content-type"], body = req.body })
				return
			end
			if req.path == "/echo-multipart" then
				res:json({ ct = req.headers["content-type"], has_file = string.find(req.body, "sample.txt", 1, true) ~= nil, has_val = string.find(req.body, "demo-val", 1, true) ~= nil })
				return
			end
			if req.path == "/slow" then
				async.await(async.sleep(15))
				res:text("slow:" .. (req.query.id or "?"))
				return
			end
			if req.path == "/redir" then
				res:redirect("/target", 302)
				return
			end
			if req.path == "/target" then
				res:text("landed")
				return
			end
			if req.path == "/auth" then
				res:json({ auth = req.headers["authorization"] or "" })
				return
			end
			if req.path == "/boom" then
				error("handler exploded")
			end
			if req.path == "/stream-ndjson" then
				local req_data = assert(req:json())
				res:header("Content-Type", "application/x-ndjson")
				local tokens = { "Hallo ", req_data.name or "Welt", "!" }
				for i, tok in ipairs(tokens) do
					local line = assert(json.encode({ response = tok, done = (i == #tokens) }))
					res:write_chunk(line .. "\n")
					async.await(async.sleep(5))
				end
				return
			end
			if req.path == "/stream-sse" then
				res:send_sse({ id = "1", event = "token", data = "line1\nline2", retry = 1500 })
				async.await(async.sleep(5))
				res:send_sse("[DONE]")
				return
			end
			res:text("not found", 404)
		end))

		with(srv, function(s)
			local base = s:url()

			-- GET with query & header
			local r1 = async.await(http.get(base .. "/hello", {
				query = { name = "LuaGo" },
				headers = { ["X-Client"] = "unit-test" },
			}))
			assert(r1.status == 200 and r1.ok == true)
			assert(r1.headers["x-luago"] == "phase10")
			local j1 = assert(r1:json())
			assert(j1.name == "LuaGo" and j1.hdr == "unit-test")

			-- POST JSON
			local r2 = async.await(http.post(base .. "/echo-json", nil, {
				json = { count = 7, tags = { "a", "b" } },
			}))
			assert(r2.status == 201 and r2.ok == true)
			local j2 = assert(r2:json())
			assert(j2.ok == true and j2.received.count == 7 and j2.received.tags[2] == "b")

			-- POST form
			local r3 = async.await(http.post(base .. "/echo-form", nil, {
				form = { user = "alice" },
			}))
			assert(r3.status == 200)
			local j3 = assert(r3:json())
			assert(string.find(j3.ct, "application/x-www-form-urlencoded", 1, true))
			assert(string.find(j3.body, "user=alice", 1, true))

			-- POST multipart
			local r4 = async.await(http.post(base .. "/echo-multipart", nil, {
				multipart = {
					note = "demo-val",
					upload = { filename = "sample.txt", content = "hello multipart", content_type = "text/plain" },
				},
			}))
			assert(r4.status == 200)
			local j4 = assert(r4:json())
			assert(string.find(j4.ct, "multipart/form-data", 1, true))
			assert(j4.has_file == true and j4.has_val == true)

			-- Parallel async requests
			local slow_results = async.await(async.all({
				http.get(base .. "/slow?id=1"),
				http.get(base .. "/slow?id=2"),
				http.get(base .. "/slow?id=3"),
			}))
			assert(slow_results[1].body == "slow:1")
			assert(slow_results[2].body == "slow:2")
			assert(slow_results[3].body == "slow:3")

			-- Redirects
			local r_follow = async.await(http.get(base .. "/redir"))
			assert(r_follow.status == 200 and r_follow.body == "landed")
			local r_no_follow = async.await(http.get(base .. "/redir", { follow_redirects = false }))
			assert(r_no_follow.status == 302 and r_no_follow.headers["location"] == "/target")

			-- save_to download
			local dl_path = path.join(tmp, "downloaded.txt")
			local r_dl = async.await(http.get(base .. "/target", { save_to = dl_path }))
			assert(r_dl.status == 200 and r_dl.bytes_written == 6)
			assert(assert(fs.read_file(dl_path)) == "landed")

			-- basic_auth & bearer
			local r_basic = async.await(http.get(base .. "/auth", { basic_auth = { user = "u", pass = "p" } }))
			assert(string.find(assert(r_basic:json()).auth, "Basic ", 1, true))
			local r_bearer = async.await(http.get(base .. "/auth", { bearer = "secret-tok" }))
			assert(assert(r_bearer:json()).auth == "Bearer secret-tok")

			-- Handler error returns 500 without crashing server
			local r_err = async.await(http.get(base .. "/boom"))
			assert(r_err.status == 500 and string.find(r_err.body, "handler exploded", 1, true))
			local r_still_up = async.await(http.get(base .. "/target"))
			assert(r_still_up.status == 200 and r_still_up.body == "landed")

			-- Streaming: NDJSON (Ollama-style read_line)
			local collected = {}
			local done_seen = false
			with(async.await(http.post(base .. "/stream-ndjson", nil, {
				json = { name = "Ollama" },
				stream = true,
			})), function(resp)
				assert(resp.ok and resp.status == 200)
				while true do
					local line = async.await(resp:read_line({ timeout_ms = 2000 }))
					if not line then break end
					local chunk = assert(json.decode(line))
					collected[#collected + 1] = chunk.response
					if chunk.done then done_seen = true end
				end
			end)
			assert(done_seen and table.concat(collected) == "Hallo Ollama!", table.concat(collected))

			-- Streaming: SSE (read_sse)
			local events = {}
			with(async.await(http.stream(base .. "/stream-sse")), function(resp)
				assert(resp.ok and string.find(resp.headers["content-type"], "text/event-stream", 1, true))
				while true do
					local ev = async.await(resp:read_sse({ timeout_ms = 2000 }))
					if not ev then break end
					events[#events + 1] = ev
				end
			end)
			assert(#events == 2)
			assert(events[1].id == "1" and events[1].event == "token" and events[1].data == "line1\nline2" and events[1].retry == 1500)
			assert(events[2].event == "message" and events[2].data == "[DONE]")

			-- Streaming: read(max_bytes) + read_all()
			with(async.await(http.stream(base .. "/target")), function(resp)
				local first = async.await(resp:read(3))
				local rest = async.await(resp:read_all())
				assert(first .. rest == "landed", first .. rest)
			end)
		end)
	end)
end)
