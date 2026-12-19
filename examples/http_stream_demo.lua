-- Praxisbeispiel für HTTP-Streaming (Ollama-kompatibles NDJSON & Server-Sent Events)
--
-- Lokaler Selbsttest (simuliert Ollama-NDJSON + SSE ohne externe Dienste):
--   luago.exe examples\http_stream_demo.lua
--
-- Echten lokalen Ollama-Server abfragen:
--   luago.exe examples\http_stream_demo.lua --ollama --model llama3 --prompt "Erkläre LuaGo in einem Satz."

local http = require("http")
local async = require("async")
local json = require("json")
local cli = require("cli")
local proc = require("process")

local parsed, perr, usage = cli.parse(arg, {
	name = "http_stream_demo.lua",
	description = "Demonstriert HTTP-Streaming mit read_line() (NDJSON/Ollama) und read_sse() (SSE).",
	flags = {
		{ name = "ollama", type = "bool", default = false, description = "Echte lokale Ollama-API abfragen" },
		{ name = "url", type = "string", default = "http://127.0.0.1:11434/api/generate", description = "Ollama Generate-URL" },
		{ name = "model", short = "m", type = "string", default = "llama3", description = "Ollama Modellname" },
		{ name = "prompt", short = "p", type = "string", default = "Sag Hallo in drei Worten.", description = "Prompt für Ollama" },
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

local function stream_ollama(url, model, prompt)
	with(async.await(http.post(url, nil, {
		json = { model = model, prompt = prompt, stream = true },
		stream = true,
		timeout_ms = 10000,
	})), function(resp)
		assert(resp.ok, "HTTP-Fehler: " .. tostring(resp.status_text))
		while true do
			local line = async.await(resp:read_line({ timeout_ms = 60000 }))
			if not line then
				break
			end
			local chunk = assert(json.decode(line))
			if chunk.response then
				io.write(chunk.response)
				io.flush()
			end
			if chunk.done then
				break
			end
		end
		print("")
	end)
end

if parsed.flags.ollama then
	async.run(function()
		print(cli.color("Streame von Ollama (" .. parsed.flags.model .. "):", "bold,cyan"))
		stream_ollama(parsed.flags.url, parsed.flags.model, parsed.flags.prompt)
	end)
	proc.exit(0)
end

-- Lokale Demo mit eigenem Streaming-Server (NDJSON + SSE)
async.run(function()
	local srv = assert(http.listen("127.0.0.1:0", function(req, res)
		if req.path == "/api/generate" then
			local body = assert(req:json())
			res:header("Content-Type", "application/x-ndjson")
			local tokens = { "LuaGo ", "streamt ", "NDJSON ", "für ", tostring(body.model), "!" }
			for i, tok in ipairs(tokens) do
				res:write_chunk(assert(json.encode({ response = tok, done = (i == #tokens) })) .. "\n")
				async.await(async.sleep(10))
			end
			return
		end
		if req.path == "/events" then
			res:send_sse({ id = "1", event = "status", data = "Starte Stream" })
			async.await(async.sleep(10))
			res:send_sse({ id = "2", event = "token", data = "Live-Daten" })
			async.await(async.sleep(10))
			res:send_sse("[DONE]")
			return
		end
		res:text("not found", 404)
	end))

	with(srv, function(s)
		print(cli.color("1) Simulierter Ollama-NDJSON-Stream (resp:read_line):", "bold,cyan"))
		io.write("   ")
		stream_ollama(s:url() .. "/api/generate", "demo-model", "test")

		print(cli.color("\n2) Server-Sent-Events-Stream (resp:read_sse):", "bold,cyan"))
		with(async.await(http.stream(s:url() .. "/events")), function(resp)
			assert(resp.ok)
			while true do
				local ev = async.await(resp:read_sse({ timeout_ms = 2000 }))
				if not ev then break end
				print(string.format("   [%s] id=%s data=%s", ev.event, ev.id, ev.data))
			end
		end)
	end)
end)
print(cli.color("\nStreaming-Demo erfolgreich beendet!", "bold,green"))
