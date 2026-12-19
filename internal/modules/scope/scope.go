package scope

import (
	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

// scopeLuaSrc implements scoped/defer, with, and using purely in Lua so that
// coroutine.yield() (async.await) works seamlessly inside both the body and
// cleanup callbacks when running on an eventloop task coroutine.
const scopeLuaSrc = `
local is_task_thread = ...

local function pack(...)
	return { n = select("#", ...), ... }
end

local function pcall_yieldable(fn, args, n)
	if is_task_thread() then
		local async = require("async")
		local p = async.spawn(function()
			return fn(unpack(args, 1, n))
		end)
		return pack(async.pawait(p))
	end
	return pack(pcall(fn, unpack(args, 1, n)))
end

local function has_method(obj, name)
	if obj == nil then
		return nil
	end
	local t = type(obj)
	if t ~= "table" and t ~= "userdata" then
		return nil
	end
	local ok, val = pcall(function()
		return obj[name]
	end)
	if ok and type(val) == "function" then
		return val
	end
	return nil
end

local function scoped(fn, ...)
	if type(fn) ~= "function" then
		error("scoped: expected function as argument #1", 2)
	end

	local cleanups = {}

	local function push_cleanup(cleanup_fn, args, argc)
		local entry = {
			fn = cleanup_fn,
			args = args,
			argc = argc,
			canceled = false,
		}
		cleanups[#cleanups + 1] = entry
		return {
			cancel = function()
				entry.canceled = true
			end,
		}
	end

	local defer_tbl = {}
	setmetatable(defer_tbl, {
		__call = function(_, cleanup_fn, ...)
			if type(cleanup_fn) ~= "function" then
				error("defer: expected function as argument #1", 2)
			end
			local args = pack(...)
			return push_cleanup(cleanup_fn, args, args.n)
		end,
	})

	defer_tbl.close = function(handle)
		if handle == nil then
			error("defer.close: resource is nil (did you forget assert()?)", 2)
		end
		local close_fn = has_method(handle, "close")
		if close_fn then
			push_cleanup(close_fn, { handle }, 1)
			return handle
		end
		local exit_fn = has_method(handle, "__exit") or has_method(handle, "exit")
		if exit_fn then
			push_cleanup(exit_fn, { handle, nil }, 2)
			return handle
		end
		error("defer.close: resource has no close() or __exit/exit method", 2)
	end

	defer_tbl.count = function()
		local active = 0
		for i = 1, #cleanups do
			if not cleanups[i].canceled then
				active = active + 1
			end
		end
		return active
	end

	local call_args = pack(defer_tbl, ...)
	local res = pcall_yieldable(fn, call_args, call_args.n)

	local cleanup_err = nil
	for i = #cleanups, 1, -1 do
		local entry = cleanups[i]
		if not entry.canceled then
			local cr = pcall_yieldable(entry.fn, entry.args, entry.argc)
			if not cr[1] and cleanup_err == nil then
				cleanup_err = cr[2]
			end
		end
	end

	if not res[1] then
		error(res[2], 0)
	end
	if cleanup_err ~= nil then
		error(cleanup_err, 0)
	end
	return unpack(res, 2, res.n)
end

local function unwind_entered(entered, active_err)
	local cleanup_err = nil
	local suppressed = false

	for i = #entered, 1, -1 do
		local entry = entered[i]
		local cr
		if entry.kind == "cm" then
			cr = pcall_yieldable(entry.fn, { entry.obj, active_err }, 2)
			if cr[1] then
				if active_err ~= nil and cr[2] == true then
					active_err = nil
					suppressed = true
				end
			elseif cleanup_err == nil then
				cleanup_err = cr[2]
			end
		elseif entry.kind == "close" then
			cr = pcall_yieldable(entry.fn, { entry.obj }, 1)
			if not cr[1] and cleanup_err == nil then
				cleanup_err = cr[2]
			end
		elseif entry.kind == "pair" then
			cr = pcall_yieldable(entry.fn, { entry.obj, active_err }, 2)
			if not cr[1] and cleanup_err == nil then
				cleanup_err = cr[2]
			end
		end
	end

	return active_err, cleanup_err, suppressed
end

local function with(...)
	local n = select("#", ...)
	if n < 2 then
		error("with: expected at least one resource and a callback function", 2)
	end
	local args = pack(...)
	local fn = args[n]
	if type(fn) ~= "function" then
		error("with: expected callback function as last argument", 2)
	end

	local entered = {}
	local bound = { n = n - 1 }

	for i = 1, n - 1 do
		local r = args[i]
		if r == nil then
			local err_msg = "with: resource #" .. tostring(i) .. " is nil (did you forget assert()?)"
			unwind_entered(entered, err_msg)
			error(err_msg, 2)
		end

		local enter_fn = has_method(r, "__enter") or has_method(r, "enter")
		local exit_fn = has_method(r, "__exit") or has_method(r, "exit")

		if enter_fn or exit_fn then
			if enter_fn then
				local er = pcall_yieldable(enter_fn, { r }, 1)
				if not er[1] then
					unwind_entered(entered, er[2])
					error(er[2], 0)
				end
				if er.n >= 2 then
					bound[i] = er[2]
				else
					bound[i] = r
				end
			else
				bound[i] = r
			end
			if exit_fn then
				entered[#entered + 1] = { kind = "cm", obj = r, fn = exit_fn }
			end
		else
			local close_fn = has_method(r, "close")
			if close_fn then
				bound[i] = r
				entered[#entered + 1] = { kind = "close", obj = r, fn = close_fn }
			elseif type(r) == "table" and type(r[2]) == "function" then
				bound[i] = r[1]
				entered[#entered + 1] = { kind = "pair", obj = r[1], fn = r[2] }
			else
				local err_msg = "with: resource #" .. tostring(i) .. " has no close() or __enter/__exit"
				unwind_entered(entered, err_msg)
				error(err_msg, 2)
			end
		end
	end

	local body_res = pcall_yieldable(fn, bound, bound.n)
	local active_err = nil
	if not body_res[1] then
		active_err = body_res[2]
	end

	local final_err, cleanup_err, suppressed = unwind_entered(entered, active_err)

	if final_err ~= nil then
		error(final_err, 0)
	end
	if cleanup_err ~= nil then
		error(cleanup_err, 0)
	end
	if suppressed then
		return nil
	end
	return unpack(body_res, 2, body_res.n)
end

local function using(enter_fn, exit_fn)
	if type(enter_fn) ~= "function" then
		error("scope.using: expected enter function as argument #1", 2)
	end
	if exit_fn ~= nil and type(exit_fn) ~= "function" then
		error("scope.using: expected exit function or nil as argument #2", 2)
	end
	local cm = {}
	cm.__enter = function(self)
		local val = enter_fn()
		self._value = val
		return val
	end
	cm.__exit = function(self, err)
		if exit_fn then
			return exit_fn(self._value, err)
		end
		return false
	end
	return cm
end

return {
	with = with,
	scoped = scoped,
	using = using,
}
`

// Open builds the `scope` module table bound to loop and registers global
// aliases `with` and `scoped`.
func Open(L *lua.LState, loop *eventloop.Loop) *lua.LTable {
	isTaskFn := L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LBool(loop != nil && loop.IsTaskThread(L)))
		return 1
	})

	chunk, err := L.LoadString(scopeLuaSrc)
	if err != nil {
		L.RaiseError("failed to compile scope module: %v", err)
	}
	L.Push(chunk)
	L.Push(isTaskFn)
	L.Call(1, 1)

	mod := L.CheckTable(-1)
	L.Pop(1)

	L.SetGlobal("with", mod.RawGetString("with"))
	L.SetGlobal("scoped", mod.RawGetString("scoped"))
	return mod
}

// Loader returns a Lua module loader for `require("scope")` bound to loop.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		L.Push(Open(L, loop))
		return 1
	}
}
