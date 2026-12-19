local async = require("async")
local net = require("net")
local buffer = require("buffer")
local json = require("json")
local crypto = require("crypto")

-- Host/port helpers
local h, p = assert(net.split_host_port("127.0.0.1:8080"))
assert(h == "127.0.0.1" and p == "8080")
assert(net.join_host_port("127.0.0.1", 8080) == "127.0.0.1:8080")
assert(net.join_host_port("::1", "9000") == "[::1]:9000")

-- Helper: binary frame = [u32_be length][u32_be crc32][json payload]
local function encode_frame(obj)
	local payload = assert(json.encode(obj))
	local crc = crypto.crc32(payload)
	local buf = buffer.new()
	buf:write_u32_be(#payload):write_u32_be(crc):write(payload)
	return buf
end

local function read_frame(conn)
	local hdr = async.await(conn:read_exact(8))
	local hb = buffer.new(hdr)
	local length = hb:read_u32_be()
	local expected_crc = hb:read_u32_be()
	local payload = async.await(conn:read_exact(length))
	assert(crypto.crc32(payload) == expected_crc, "CRC32 mismatch on received frame")
	return assert(json.decode(payload))
end

-- === TCP multi-client echo with framed JSON+CRC32 protocol ===
async.run(function()
	local ln = assert(net.tcp_listen("127.0.0.1:0"))
	local addr = ln:addr()
	assert(string.find(tostring(ln), "tcp_listener", 1, true))

	local ok, err = true, nil
	local server = async.spawn(function()
		for _ = 1, 3 do
			local conn = async.await(ln:accept())
			async.spawn(function()
				assert(conn:set_nodelay(true))
				local msg = read_frame(conn)
				local reply = encode_frame({ echo = msg.text, id = msg.id })
				async.await(conn:write(reply))
				conn:close_write()
				conn:close()
			end)
		end
	end)

	local clients = {}
	for i = 1, 3 do
		clients[i] = async.spawn(function()
			local conn = async.await(net.tcp_connect(addr, { timeout_ms = 2000 }))
			assert(string.find(tostring(conn), "tcp_conn", 1, true))
			local frame = encode_frame({ id = i, text = "msg-" .. i })
			async.await(conn:write(frame))
			local reply = read_frame(conn)
			assert(reply.id == i and reply.echo == "msg-" .. i)
			conn:close()
			return reply.echo
		end)
	end

	local results = async.await(async.all(clients))
	async.await(server)
	assert(results[1] == "msg-1" and results[2] == "msg-2" and results[3] == "msg-3")

	-- Timeout test on read
	local t_server = async.spawn(function()
		local c = async.await(ln:accept())
		async.await(async.sleep(150))
		c:close()
	end)
	local tc = async.await(net.tcp_connect(addr))
	local rok, rerr = async.pawait(tc:read(16, { timeout_ms = 50 }))
	assert(rok == false and type(rerr) == "string")
	tc:close()
	async.await(t_server)

	-- Line-based TCP test
	local l_server = async.spawn(function()
		local c = async.await(ln:accept())
		local line = async.await(c:read_line())
		assert(line == "PING")
		async.await(c:write("PONG\r\n"))
		c:close()
	end)
	local lc = async.await(net.tcp_connect(addr))
	async.await(lc:write("PING\n"))
	assert(async.await(lc:read_line()) == "PONG")
	lc:close()
	async.await(l_server)

	ln:close()
	assert(ok, err)
end)

-- === UDP unconnected & connected ===
async.run(function()
	local srv = assert(net.udp_bind("127.0.0.1:0"))
	local srv_addr = srv:local_addr()
	assert(srv:remote_addr() == nil)
	assert(string.find(tostring(srv), "udp_socket", 1, true))

	local srv_task = async.spawn(function()
		for _ = 1, 2 do
			local data, from_addr = async.await(srv:recv_from(1024, { timeout_ms = 2000 }))
			async.await(srv:send_to("ACK:" .. data, from_addr))
		end
	end)

	-- Client 1: unconnected send_to / recv_from
	local c1 = assert(net.udp_bind("127.0.0.1:0"))
	local c1_task = async.spawn(function()
		async.await(c1:send_to(buffer.new("hello-udp"), srv_addr))
		local reply, from = async.await(c1:recv_from(1024, { timeout_ms = 2000 }))
		assert(reply == "ACK:hello-udp" and from == srv_addr)
		c1:close()
	end)

	-- Client 2: connected udp_connect send / recv
	local c2 = assert(net.udp_connect(srv_addr))
	assert(c2:remote_addr() == srv_addr)
	local c2_task = async.spawn(function()
		async.await(c2:send("conn-udp"))
		local reply = async.await(c2:recv(1024, { timeout_ms = 2000 }))
		assert(reply == "ACK:conn-udp")
		c2:close()
	end)

	async.await(async.all({ srv_task, c1_task, c2_task }))

	-- Timeout test on recv_from
	local uok, uerr = async.pawait(srv:recv_from(128, { timeout_ms = 50 }))
	assert(uok == false and type(uerr) == "string")

	srv:close()
end)
