-- Paralleler Subprozess-Task-Runner (Worker-Pool mit Concurrency-Limit & Timeouts)
--
-- Nutzung:
--   luago.exe examples\parallel_runner.lua
--   luago.exe examples\parallel_runner.lua --concurrency 3 --tasks tasks.json
--
-- JSON-Format für --tasks:
--   [
--     { "name": "Task A", "cmd": "echo Hallo", "timeout_ms": 5000 },
--     { "name": "Task B", "cmd": "echo Welt" }
--   ]

local async = require("async")
local proc = require("process")
local time = require("time")
local json = require("json")
local fs = require("fs")
local lg = require("luago")

local function print_usage()
	print("Nutzung: luago.exe examples\\parallel_runner.lua [--concurrency <n>] [--tasks <tasks.json>]")
end

local function parse_args(argv)
	local opts = {
		concurrency = 2,
		tasks_file = nil,
		help = false,
	}
	local i = 1
	while i <= #argv do
		local a = argv[i]
		if a == "-h" or a == "--help" then
			opts.help = true
			return opts
		elseif a == "--concurrency" or a == "-c" then
			i = i + 1
			local n = tonumber(argv[i])
			if not n or n < 1 then
				return nil, "Option --concurrency erwartet eine Zahl >= 1"
			end
			opts.concurrency = math.floor(n)
		elseif a == "--tasks" or a == "-t" then
			i = i + 1
			if not argv[i] then
				return nil, "Option --tasks erwartet einen Dateipfad"
			end
			opts.tasks_file = argv[i]
		else
			return nil, "Unbekanntes Argument: " .. a
		end
		i = i + 1
	end
	return opts
end

local function default_tasks()
	if lg.os == "windows" then
		return {
			{ name = "echo-1", cmd = "echo Aufgabe 1 fertig", timeout_ms = 5000 },
			{ name = "echo-2", cmd = "echo Aufgabe 2 fertig", timeout_ms = 5000 },
			{ name = "whoami", cmd = "whoami", timeout_ms = 5000 },
			{ name = "ver",    cmd = "ver", timeout_ms = 5000 },
		}
	end
	return {
		{ name = "echo-1", cmd = "echo Aufgabe 1 fertig", timeout_ms = 5000 },
		{ name = "echo-2", cmd = "echo Aufgabe 2 fertig", timeout_ms = 5000 },
		{ name = "uname",  cmd = "uname -s", timeout_ms = 5000 },
		{ name = "date",   cmd = "date", timeout_ms = 5000 },
	}
end

local function first_line(text)
	if not text or text == "" then
		return ""
	end
	local line = string.match(text, "([^\r\n]+)") or ""
	line = string.gsub(line, "^%s+", "")
	line = string.gsub(line, "%s+$", "")
	if #line > 60 then
		return string.sub(line, 1, 57) .. "..."
	end
	return line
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

local tasks
if opts.tasks_file then
	local raw, rerr = fs.read_file(opts.tasks_file)
	if not raw then
		io.stderr:write("Kann Task-Datei nicht lesen: " .. tostring(rerr) .. "\n")
		proc.exit(1)
	end
	local decoded, derr = json.decode(raw)
	if not decoded or type(decoded) ~= "table" then
		io.stderr:write("Ungültige Task-JSON: " .. tostring(derr or "Array erwartet") .. "\n")
		proc.exit(1)
	end
	tasks = decoded
else
	tasks = default_tasks()
end

if #tasks == 0 then
	print("Keine Aufgaben vorhanden.")
	proc.exit(0)
end

local worker_count = math.min(opts.concurrency, #tasks)
print(string.format("Starte %d Aufgabe(n) mit Parallelität %d...", #tasks, worker_count))

local total_sw = time.stopwatch()
local results = {}
local next_idx = 1

local failed = 0

async.run(function()
	local workers = {}
	for w = 1, worker_count do
		workers[w] = async.spawn(function()
			while true do
				local idx = next_idx
				if idx > #tasks then
					break
				end
				next_idx = idx + 1

				local task = tasks[idx]
				local name = task.name or ("task-" .. idx)
				local timeout_ms = task.timeout_ms or 10000
				local sw = time.stopwatch()

				local ok, res_or_err = async.pawait(proc.exec_async(task.cmd, {
					shell = true,
					timeout_ms = timeout_ms,
				}))
				local elapsed_ms = sw:elapsed_ms()

				if ok then
					local r = res_or_err
					local status = "OK"
					if r.timed_out then
						status = "TIMEOUT"
						failed = failed + 1
					elseif not r.ok then
						status = "FEHLER"
						failed = failed + 1
					end
					results[idx] = {
						name = name,
						status = status,
						exit_code = r.exit_code,
						elapsed_ms = elapsed_ms,
						preview = first_line(r.stdout ~= "" and r.stdout or r.stderr),
					}
				else
					failed = failed + 1
					results[idx] = {
						name = name,
						status = "FEHLER",
						exit_code = -1,
						elapsed_ms = elapsed_ms,
						preview = first_line(tostring(res_or_err)),
					}
				end
			end
		end)
	end

	async.await(async.all(workers))
end)

print("")
print(string.format("%-16s %-8s %5s %9s  %s", "Task", "Status", "Exit", "Dauer", "Ausgabe"))
print(string.rep("-", 78))
for i = 1, #tasks do
	local r = results[i]
	print(string.format("%-16s %-8s %5d %7.1fms  %s",
		r.name, r.status, r.exit_code, r.elapsed_ms, r.preview))
end
print(string.rep("-", 78))
print(string.format("Gesamt: %d/%d erfolgreich in %.1f ms",
	#tasks - failed, #tasks, total_sw:elapsed_ms()))

if failed > 0 then
	proc.exit(1)
end
