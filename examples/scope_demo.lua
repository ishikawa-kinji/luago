-- Praxisbeispiel für Go-artiges `scoped`/`defer` und Python-artiges `with`
--
-- Start:
--   luago.exe examples\scope_demo.lua

local scope = require("scope")
local fs = require("fs")
local path = require("path")
local async = require("async")
local net = require("net")

print("=== LuaGo Scope Demo (with & scoped/defer) ===")

-- 1. scoped + defer: garantiert sauberes Aufräumen in LIFO-Reihenfolge
local temp_dir_cm = scope.using(
	function()
		return assert(fs.temp_dir("", "luago-scope-demo-*"))
	end,
	function(dir)
		fs.remove_all(dir)
		print("[cleanup] Temp-Ordner entfernt:", dir)
	end
)

local content = with(temp_dir_cm, function(dir)
	return scoped(function(defer)
		local target = path.join(dir, "notiz.txt")

		local tok = defer(function()
			print("[skip] Dieser abgebrochene defer läuft nicht")
		end)
		tok:cancel()

		local wf = defer.close(assert(io.open(target, "w")))
		wf:write("Hallo aus scoped/defer!\n")
		wf:flush()
		print("[write] Datei geschrieben:", target)

		local rf = defer.close(assert(io.open(target, "r")))
		return rf:read("*a")
	end)
end)
print("[read]  Inhalt:", (string.gsub(content, "[\r\n]+", "")))

-- 2. with + async/await: echte TCP-Verbindungen ohne manuelles close()
local reply = async.run(function()
	return with(assert(net.tcp_listen("127.0.0.1:0")), function(ln)
		local srv = async.spawn(function()
			with(async.await(ln:accept({ timeout_ms = 1000 })), function(conn)
				local msg = async.await(conn:read_line({ timeout_ms = 1000 }))
				async.await(conn:write(string.upper(msg) .. "\n"))
			end)
		end)

		local res = with(async.await(net.tcp_connect(ln:addr(), { timeout_ms = 1000 })), function(cli)
			async.await(cli:write("hallo async with\n"))
			return async.await(cli:read_line({ timeout_ms = 1000 }))
		end)

		async.await(srv)
		return res
	end)
end)
print("[async] TCP-Antwort:", reply)
print("=== Fertig ohne offene Handles oder Temp-Dateien ===")
