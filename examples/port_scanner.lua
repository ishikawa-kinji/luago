-- Asynchroner TCP-Port- & Service-Health-Checker
--
-- Nutzung:
--   luago.exe examples\port_scanner.lua 127.0.0.1 80,443,8080-8085
--   luago.exe examples\port_scanner.lua 127.0.0.1 80,443 --timeout 300 --concurrency 16
--   luago.exe examples\port_scanner.lua --json 127.0.0.1 80,443
--   luago.exe examples\port_scanner.lua --self-test

local async = require("async")
local net = require("net")
local time = require("time")
local json = require("json")
local proc = require("process")

local function print_usage()
	print("Nutzung: luago.exe examples\\port_scanner.lua <host> <ports> [--timeout <ms>] [--concurrency <n>] [--json]")
	print("Beispiel: luago.exe examples\\port_scanner.lua 127.0.0.1 80,443,8080-8085")
end

local function parse_ports(spec)
	local ports = {}
	local seen = {}
	for token in string.gmatch(spec, "[^,]+") do
		local s, e = string.match(token, "^(%d+)-(%d+)$")
		if s and e then
			local ps, pe = tonumber(s), tonumber(e)
			if ps < 1 or pe > 65535 or ps > pe then
				return nil, "Ungültiger Portbereich: " .. token
			end
			for p = ps, pe do
				if not seen[p] then
					seen[p] = true
					ports[#ports + 1] = p
				end
			end
		else
			local p = tonumber(token)
			if not p or p < 1 or p > 65535 then
				return nil, "Ungültiger Port: " .. token
			end
			p = math.floor(p)
			if not seen[p] then
				seen[p] = true
				ports[#ports + 1] = p
			end
		end
	end
	if #ports == 0 then
		return nil, "Keine Ports angegeben"
	end
	table.sort(ports)
	return ports
end

local function parse_args(argv)
	local opts = {
		host = nil,
		port_spec = nil,
		timeout_ms = 400,
		concurrency = 16,
		as_json = false,
		self_test = false,
		help = false,
	}
	local positional = {}
	local i = 1
	while i <= #argv do
		local a = argv[i]
		if a == "-h" or a == "--help" then
			opts.help = true
			return opts
		elseif a == "--self-test" then
			opts.self_test = true
		elseif a == "--json" then
			opts.as_json = true
		elseif a == "--timeout" then
			i = i + 1
			local n = tonumber(argv[i])
			if not n or n < 1 then
				return nil, "Option --timeout erwartet Millisekunden >= 1"
			end
			opts.timeout_ms = math.floor(n)
		elseif a == "--concurrency" or a == "-c" then
			i = i + 1
			local n = tonumber(argv[i])
			if not n or n < 1 then
				return nil, "Option --concurrency erwartet eine Zahl >= 1"
			end
			opts.concurrency = math.floor(n)
		elseif string.sub(a, 1, 1) == "-" then
			return nil, "Unbekannte Option: " .. a
		else
			positional[#positional + 1] = a
		end
		i = i + 1
	end

	if not opts.self_test then
		opts.host = positional[1]
		opts.port_spec = positional[2]
		if not opts.host or not opts.port_spec then
			return nil, "Bitte <host> und <ports> angeben"
		end
	end
	return opts
end

local function scan_ports(host, ports, timeout_ms, concurrency)
	local results = {}
	local next_idx = 1
	local worker_count = math.min(concurrency, #ports)
	local total_sw = time.stopwatch()

	async.run(function()
		local workers = {}
		for w = 1, worker_count do
			workers[w] = async.spawn(function()
				while true do
					local idx = next_idx
					if idx > #ports then
						break
					end
					next_idx = idx + 1

					local port = ports[idx]
					local addr = net.join_host_port(host, port)
					local sw = time.stopwatch()
					local ok, conn = async.pawait(net.tcp_connect(addr, { timeout_ms = timeout_ms }))
					local latency_ms = math.floor(sw:elapsed_ms() * 10) / 10
					if ok and conn then
						conn:close()
						results[idx] = { port = port, open = true, latency_ms = latency_ms }
					else
						results[idx] = { port = port, open = false, latency_ms = latency_ms }
					end
				end
			end)
		end
		async.await(async.all(workers))
	end)

	return results, total_sw:elapsed_ms()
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

if opts.self_test then
	local ln = assert(net.tcp_listen("127.0.0.1:0"))
	local host, open_port_str = assert(net.split_host_port(ln:addr()))
	local open_port = assert(tonumber(open_port_str))

	-- Einen zweiten Port kurz reservieren und wieder schließen, damit er geschlossen ist
	local tmp_ln = assert(net.tcp_listen("127.0.0.1:0"))
	local _, closed_port_str = assert(net.split_host_port(tmp_ln:addr()))
	local closed_port = assert(tonumber(closed_port_str))
	tmp_ln:close()

	local res, elapsed = scan_ports(host, { open_port, closed_port }, 300, 4)
	ln:close()

	local open_ok, closed_ok = false, false
	for _, r in ipairs(res) do
		if r.port == open_port and r.open then open_ok = true end
		if r.port == closed_port and not r.open then closed_ok = true end
	end
	assert(open_ok, "Offener Test-Port wurde nicht erkannt")
	assert(closed_ok, "Geschlossener Test-Port wurde fälschlich als offen gemeldet")
	print(string.format("Self-Test OK: Port %d offen, Port %d geschlossen (%.1f ms)",
		open_port, closed_port, elapsed))
	proc.exit(0)
end

local ports, port_err = parse_ports(opts.port_spec)
if not ports then
	io.stderr:write("Fehler: " .. tostring(port_err) .. "\n")
	proc.exit(2)
end

local results, total_ms = scan_ports(opts.host, ports, opts.timeout_ms, opts.concurrency)
local open_ports = json.array()
for _, r in ipairs(results) do
	if r.open then
		open_ports[#open_ports + 1] = r
	end
end

if opts.as_json then
	print(assert(json.encode({
		host = opts.host,
		scanned = #ports,
		elapsed_ms = math.floor(total_ms * 10) / 10,
		open = open_ports,
		results = results,
	}, { pretty = true })))
	proc.exit(0)
end

print(string.format("Scan für %s (%d Ports, Timeout %d ms, Parallelität %d):",
	opts.host, #ports, opts.timeout_ms, math.min(opts.concurrency, #ports)))
for _, r in ipairs(results) do
	if r.open then
		print(string.format("  OFFEN       %-5d  (%.1f ms)", r.port, r.latency_ms))
	end
end
print(string.format("\nErgebnis: %d/%d offen in %.1f ms", #open_ports, #ports, total_ms))
