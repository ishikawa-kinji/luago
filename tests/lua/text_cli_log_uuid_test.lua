local regex = require("regex")
local template = require("template")
local cli = require("cli")
local log = require("log")
local uuid = require("uuid")
local json = require("json")
local fs = require("fs")
local path = require("path")
local time = require("time")

-- 1. regex (RE2)
do
	local re = assert(regex.compile([[(?P<year>\d{4})-(?P<month>\d{2})-(?P<day>\d{2})]]))
	assert(re:match("Date: 2026-12-19"))
	assert(not re:match("no date"))

	local m, s, e = re:find("Date: 2026-12-19!")
	assert(m == "2026-12-19" and s == 7 and e == 16)

	local cap = re:captures("2026-12-19")
	assert(cap[1] == "2026-12-19" and cap[2] == "2026" and cap.year == "2026" and cap.month == "12" and cap.day == "19")

	local all = re:find_all("2025-01-01 and 2026-12-19")
	assert(#all == 2 and all[1] == "2025-01-01" and all[2] == "2026-12-19")

	local repl = re:replace("2026-12-19", "${day}.${month}.${year}")
	assert(repl == "19.12.2026")

	local repl_fn = re:replace("a=1 b=2", function(full) return full end)
	assert(repl_fn == "a=1 b=2")
	local doubled = assert(regex.replace([[(\d+)]], "x=3 y=7", function(_, d)
		return tostring(tonumber(d) * 2)
	end))
	assert(doubled == "x=6 y=14")

	local lit = assert(regex.replace_literal("a", "aba", "$1"))
	assert(lit == "$1b$1")

	local parts = assert(regex.split([[\s*,\s*]], "one, two , three"))
	assert(#parts == 3 and parts[2] == "two")

	assert(regex.quote_meta("a+b(c)?") == [[a\+b\(c\)\?]])

	local bad, err = regex.compile("[invalid")
	assert(bad == nil and type(err) == "string")
end

-- 2. template (text & html)
scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-p10-tpl-*"))
	defer(fs.remove_all, tmp)

	local out = assert(template.render("Hello {{upper .Name}}! Tags: {{join \", \" .Tags}} ({{default \"none\" .Empty}})", {
		Name = "luago",
		Tags = { "go", "lua" },
		Empty = "",
	}))
	assert(out == "Hello LUAGO! Tags: go, lua (none)", out)

	-- HTML escaping
	local safe = assert(template.render("<p>{{.Msg}}</p>", { Msg = "<script>alert(1)</script>" }, { html = true }))
	assert(string.find(safe, "&lt;script&gt;", 1, true), safe)

	-- Compiled template
	local ct = assert(template.compile("{{.A}}={{.B}}", { missing_key = "error" }))
	assert(assert(ct:render({ A = "x", B = 42 })) == "x=42")
	local bad, err = ct:render({ A = "onlyA" })
	assert(bad == nil and type(err) == "string")

	-- render_file
	local tf = path.join(tmp, "hello.tpl")
	assert(fs.write_file(tf, "File: {{.Val}}"))
	assert(assert(template.render_file(tf, { Val = "ok" })) == "File: ok")
end)

-- 3. cli (parse, usage, color, table, progress_bar)
do
	local spec = {
		name = "demo.lua",
		description = "Test CLI",
		flags = {
			{ name = "port", short = "p", type = "int", default = 8080, description = "HTTP Port" },
			{ name = "host", type = "string", required = true, description = "Host" },
			{ name = "verbose", short = "v", type = "bool", default = false, description = "Verbose" },
			{ name = "rate", type = "number", default = 1.5 },
		},
	}

	local parsed = assert(cli.parse({ "pos1", "--host=127.0.0.1", "-p", "9090", "-v", "pos2" }, spec))
	assert(parsed.help == false)
	assert(parsed.flags.port == 9090)
	assert(parsed.flags.host == "127.0.0.1")
	assert(parsed.flags.verbose == true)
	assert(parsed.flags.rate == 1.5)
	assert(#parsed.args == 2 and parsed.args[1] == "pos1" and parsed.args[2] == "pos2")

	local parsed_no = assert(cli.parse({ "--host", "localhost", "--verbose", "--no-verbose" }, spec))
	assert(parsed_no.flags.verbose == false)

	local parsed_help = assert(cli.parse({ "--help" }, spec))
	assert(parsed_help.help == true and string.find(parsed_help.usage, "HTTP Port", 1, true))

	local miss, merr = cli.parse({}, spec)
	assert(miss == nil and string.find(merr, "missing required flag: --host", 1, true))

	local colored = cli.color("OK", "bold,green")
	assert(cli.strip_ansi(colored) == "OK")

	local tbl = cli.table({ "Name", "Status" }, { { "A", colored }, { "Über", "ERR" } }, { border = "ascii" })
	assert(string.find(tbl, "+------", 1, true), tbl)

	local bar = cli.progress_bar(5, 10, 10)
	assert(string.find(bar, "50%", 1, true) and string.find(bar, "#####.....", 1, true), bar)
end

-- 4. log (text & JSON, level filtering, child logger)
scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-p10-log-*"))
	defer(fs.remove_all, tmp)

	local log_path = path.join(tmp, "app.jsonl")
	with(assert(log.new({ level = "info", format = "json", output = log_path, fields = { app = "test" } })), function(lg)
		lg:debug("should-not-appear")
		lg:info("started", { port = 8080 })
		local child = lg:with({ req_id = "abc" })
		child:warn("slow request", { ms = 123 })
	end)

	local raw = assert(fs.read_file(log_path))
	assert(not string.find(raw, "should-not-appear", 1, true))
	local lines = {}
	for line in string.gmatch(raw, "[^\r\n]+") do
		lines[#lines + 1] = line
	end
	assert(#lines == 2, "expected 2 log lines, got " .. #lines)
	local e1 = assert(json.decode(lines[1]))
	assert(e1.level == "info" and e1.msg == "started" and e1.app == "test" and e1.port == 8080)
	local e2 = assert(json.decode(lines[2]))
	assert(e2.level == "warn" and e2.req_id == "abc" and e2.ms == 123)
end)

-- 5. uuid (v4 & v7)
do
	local u1 = assert(uuid.v4())
	local u2 = assert(uuid.v4())
	assert(u1 ~= u2)
	assert(uuid.is_valid(u1) and uuid.version(u1) == 4)

	local v7a = assert(uuid.v7())
	time.sleep(2)
	local v7b = assert(uuid.v7())
	assert(uuid.is_valid(v7a) and uuid.version(v7a) == 7)
	assert(uuid.is_valid(v7b) and uuid.version(v7b) == 7)
	assert(v7a < v7b, "expected uuid.v7 to be lexicographically sortable: " .. v7a .. " vs " .. v7b)

	assert(not uuid.is_valid("not-a-uuid"))
	assert(uuid.version("not-a-uuid") == nil)
end
