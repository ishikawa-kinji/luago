-- Integriertes Praxisbeispiel für Phase 10:
-- Parst Server-Logs mit `regex`, zeigt Statistik mit `cli.table` & `progress_bar`
-- und rendert einen HTML-Report über `template` (`html = true`).
--
-- Nutzung:
--   luago.exe examples\report_template_demo.lua
--   luago.exe examples\report_template_demo.lua -o report.html

local regex = require("regex")
local template = require("template")
local cli = require("cli")
local log = require("log")
local fs = require("fs")
local proc = require("process")

local parsed, perr, usage = cli.parse(arg, {
	name = "report_template_demo.lua",
	description = "Analysiert Logzeilen per Regex und erzeugt einen HTML-Report.",
	flags = {
		{ name = "output", short = "o", type = "string", description = "Optionaler Ausgabepfad für HTML-Report" },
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

local sample_logs = [[
2026-12-19T12:00:01Z GET /api/items 200 12ms
2026-12-19T12:00:02Z POST /api/items 201 28ms
2026-12-19T12:00:03Z GET /missing 404 4ms
2026-12-19T12:00:04Z GET /api/items 200 9ms
2026-12-19T12:00:05Z GET /crash 500 84ms
2026-12-19T12:00:06Z GET /api/items 200 11ms
]]

local line_re = assert(regex.compile([[^(?P<time>\S+)\s+(?P<method>[A-Z]+)\s+(?P<path>\S+)\s+(?P<status>\d{3})\s+(?P<ms>\d+)ms$]]))

local entries = {}
local total_ok = 0
local total_err = 0

for line in string.gmatch(sample_logs, "[^\r\n]+") do
	local c = line_re:captures(line)
	if c then
		local status = tonumber(c.status)
		local ms = tonumber(c.ms)
		if status >= 200 and status < 400 then
			total_ok = total_ok + 1
		else
			total_err = total_err + 1
		end
		entries[#entries + 1] = {
			Time = c.time,
			Method = c.method,
			Path = c.path,
			Status = status,
			MS = ms,
		}
	end
end

local rows = {}
for _, e in ipairs(entries) do
	local status_str = e.Status < 400 and cli.color(tostring(e.Status), "green") or cli.color(tostring(e.Status), "red")
	rows[#rows + 1] = { e.Method, e.Path, status_str, tostring(e.MS) .. " ms" }
end

print(cli.table({ "Methode", "Pfad", "Status", "Dauer" }, rows, { border = "ascii" }))
print("Erfolgsquote: " .. cli.progress_bar(total_ok, #entries, 20))

local html_tpl = [[<!DOCTYPE html>
<html lang="de"><head><meta charset="utf-8"><title>{{.Title}}</title></head>
<body>
  <h1>{{.Title}}</h1>
  <p>OK: {{.Ok}} | Fehler: {{.Err}} | Gesamt: {{.Total}}</p>
  <table border="1" cellpadding="4">
    <tr><th>Zeit</th><th>Methode</th><th>Pfad</th><th>Status</th><th>Dauer</th></tr>
    {{range .Entries}}<tr><td>{{.Time}}</td><td>{{.Method}}</td><td>{{.Path}}</td><td>{{.Status}}</td><td>{{.MS}} ms</td></tr>
    {{end}}
  </table>
</body></html>]]

local html = assert(template.render(html_tpl, {
	Title = "LuaGo Log-Report",
	Ok = total_ok,
	Err = total_err,
	Total = #entries,
	Entries = entries,
}, { html = true }))

if parsed.flags.output then
	assert(fs.write_file(parsed.flags.output, html))
	log.info("HTML-Report gespeichert", { path = parsed.flags.output, bytes = #html })
else
	log.info("HTML-Report erzeugt", { bytes = #html })
end
