local scope = require("scope")
local fs = require("fs")
local path = require("path")
local async = require("async")
local net = require("net")

-- 1. Globals & module identity
assert(type(with) == "function", "global with missing")
assert(type(scoped) == "function", "global scoped missing")
assert(with == scope.with, "with ~= scope.with")
assert(scoped == scope.scoped, "scoped ~= scope.scoped")
assert(type(scope.using) == "function", "scope.using missing")

-- 2. scoped + defer: LIFO order & embedded nils in args/returns
do
	local order = {}
	local a, b, c = scoped(function(defer)
		defer(function(x, y, z)
			assert(x == 1 and y == nil and z == 3)
			order[#order + 1] = "first"
		end, 1, nil, 3)
		defer(function()
			order[#order + 1] = "second"
		end)
		local tok = defer(function()
			order[#order + 1] = "canceled"
		end)
		assert(defer.count() == 3)
		tok:cancel()
		assert(defer.count() == 2)
		defer(function()
			order[#order + 1] = "third"
		end)
		assert(defer.count() == 3)
		return 10, nil, 30
	end)
	assert(a == 10 and b == nil and c == 30)
	assert(table.concat(order, ",") == "third,second,first", table.concat(order, ","))
end

-- 3. defer.close with real file handle
do
	local tmp = assert(fs.temp_dir("", "luago-scope-*"))
	local target = path.join(tmp, "hello.txt")
	local ok, err = pcall(function()
		scoped(function(defer)
			defer(fs.remove_all, tmp)
			local f = defer.close(assert(io.open(target, "w")))
			f:write("hallo defer")
		end)
		assert(not fs.exists(tmp), "temp dir should have been removed by defer")
	end)
	if fs.exists(tmp) then fs.remove_all(tmp) end
	assert(ok, err)
end

-- 4. Error handling rules for scoped/defer
do
	local log = {}
	local ok, err = pcall(function()
		scoped(function(defer)
			defer(function()
				log[#log + 1] = "d1"
				error("cleanup boom")
			end)
			defer(function()
				log[#log + 1] = "d2"
			end)
			error("body boom")
		end)
	end)
	assert(not ok and string.find(tostring(err), "body boom", 1, true), tostring(err))
	assert(table.concat(log, ",") == "d2,d1")
end

do
	local log = {}
	local ok, err = pcall(function()
		scoped(function(defer)
			defer(function()
				log[#log + 1] = "d1"
			end)
			defer(function()
				log[#log + 1] = "d2"
				error("only cleanup boom")
			end)
			return "ok"
		end)
	end)
	assert(not ok and string.find(tostring(err), "only cleanup boom", 1, true), tostring(err))
	assert(table.concat(log, ",") == "d2,d1")
end

-- 5. Nested scoped blocks
do
	local log = {}
	local res = scoped(function(outer)
		outer(function() log[#log + 1] = "outer" end)
		return scoped(function(inner)
			inner(function() log[#log + 1] = "inner" end)
			return "nested-ok"
		end)
	end)
	assert(res == "nested-ok")
	assert(table.concat(log, ",") == "inner,outer")
end

-- 6. with: multiple closeable handles in LIFO order + multi-return
do
	local closed = {}
	local function make_res(name)
		return {
			name = name,
			close = function()
				closed[#closed + 1] = name
			end,
		}
	end
	local x, y, z = with(make_res("r1"), make_res("r2"), function(a, b)
		assert(a.name == "r1" and b.name == "r2")
		return "ok", nil, 42
	end)
	assert(x == "ok" and y == nil and z == 42)
	assert(table.concat(closed, ",") == "r2,r1")
end

-- 7. with: nil resource error message
do
	local ok, err = pcall(function()
		with(nil, function() end)
	end)
	assert(not ok and string.find(tostring(err), "did you forget assert", 1, true), tostring(err))
end

-- 8. with: __enter/__exit protocol & error suppression
do
	local events = {}
	local cm = {
		__enter = function()
			events[#events + 1] = "enter"
			return "bound-value"
		end,
		__exit = function(_, err)
			events[#events + 1] = "exit:" .. tostring(err ~= nil)
			return true -- suppress error
		end,
	}
	local res = with(cm, function(val)
		assert(val == "bound-value")
		events[#events + 1] = "body"
		error("suppressed boom")
	end)
	assert(res == nil)
	assert(table.concat(events, ",") == "enter,body,exit:true", table.concat(events, ","))
end

-- 9. with: enter/exit failure on 2nd resource unwinds 1st resource
do
	local events = {}
	local cm1 = {
		enter = function()
			events[#events + 1] = "enter1"
			return 1
		end,
		exit = function(_, err)
			events[#events + 1] = "exit1:" .. tostring(err ~= nil)
		end,
	}
	local cm2 = {
		enter = function()
			events[#events + 1] = "enter2"
			error("enter2 failed")
		end,
		exit = function()
			events[#events + 1] = "exit2-should-not-run"
		end,
	}
	local ok, err = pcall(function()
		with(cm1, cm2, function()
			events[#events + 1] = "body-should-not-run"
		end)
	end)
	assert(not ok and string.find(tostring(err), "enter2 failed", 1, true))
	assert(table.concat(events, ",") == "enter1,enter2,exit1:true", table.concat(events, ","))
end

-- 10. with: explicit { value, cleanup } pair & scope.using
do
	local cleaned = nil
	local got = with({ "hello", function(v, err)
		cleaned = v .. ":" .. tostring(err)
	end }, function(v)
		return string.upper(v)
	end)
	assert(got == "HELLO" and cleaned == "hello:nil")

	local created_dir
	local tmp_cm = scope.using(
		function()
			created_dir = assert(fs.temp_dir("", "luago-using-*"))
			return created_dir
		end,
		function(dir)
			fs.remove_all(dir)
		end
	)
	local content = with(tmp_cm, function(dir)
		local p = path.join(dir, "t.txt")
		assert(fs.write_file(p, "using-ok"))
		return assert(fs.read_file(p))
	end)
	assert(content == "using-ok")
	assert(not fs.exists(created_dir))
end

-- 11. Async compatibility: scoped/defer with async.await in body AND cleanup
do
	local events = {}
	local out = async.run(function()
		return scoped(function(defer)
			defer(function()
				async.await(async.sleep(5))
				events[#events + 1] = "defer-async"
			end)
			async.await(async.sleep(5))
			events[#events + 1] = "body-async"
			return "async-ok"
		end)
	end)
	assert(out == "async-ok")
	assert(table.concat(events, ",") == "body-async,defer-async", table.concat(events, ","))
end

-- 12. Async compatibility: with + real TCP listener & connection
do
	local reply = async.run(function()
		return with(assert(net.tcp_listen("127.0.0.1:0")), function(ln)
			local srv = async.spawn(function()
				return with(async.await(ln:accept({ timeout_ms = 1000 })), function(conn)
					local line = async.await(conn:read_line({ timeout_ms = 1000 }))
					async.await(conn:write("ECHO:" .. line .. "\n"))
				end)
			end)
			local got = with(async.await(net.tcp_connect(ln:addr(), { timeout_ms = 1000 })), function(cli)
				async.await(cli:write("hello\n"))
				return async.await(cli:read_line({ timeout_ms = 1000 }))
			end)
			async.await(srv)
			return got
		end)
	end)
	assert(reply == "ECHO:hello", tostring(reply))
end

-- 13. Async compatibility: error in with body still runs async __exit & propagates error
do
	local exited = false
	local ok, err = pcall(function()
		async.run(function()
			local cm = scope.using(
				function()
					async.await(async.sleep(2))
					return "async-res"
				end,
				function(v, e)
					async.await(async.sleep(2))
					exited = (v == "async-res" and string.find(tostring(e), "async boom", 1, true) ~= nil)
				end
			)
			with(cm, function()
				async.await(async.sleep(2))
				error("async boom")
			end)
		end)
	end)
	assert(not ok and string.find(tostring(err), "async boom", 1, true), tostring(err))
	assert(exited, "expected async __exit to run with error")
end
