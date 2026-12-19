local async = require("async")

-- 1. async.run single and multiple return values
local single = async.run(function(x)
	return x * 2
end, 21)
assert(single == 42)

local a, b, c = async.run(function()
	return 10, "hi", true
end)
assert(a == 10 and b == "hi" and c == true)

-- 2. spawn + await with shared Lua state mutations
local counter = 0
local total = async.run(function()
	local t1 = async.spawn(function()
		async.sleep(10)
		counter = counter + 1
		return 100
	end)
	local t2 = async.spawn(function()
		async.sleep(10)
		counter = counter + 1
		return 23
	end)
	return async.await(t1) + async.await(t2)
end)
assert(total == 123 and counter == 2)

-- 3. Real goroutine concurrency for async.sleep
local t0 = os.clock()
local res_all = async.run(function()
	local tasks = {}
	for i = 1, 5 do
		tasks[i] = async.spawn(function()
			async.await(async.sleep(60))
			return i * 10
		end)
	end
	return async.await(async.all(tasks))
end)
local elapsed = os.clock() - t0
assert(#res_all == 5)
assert(res_all[1] == 10 and res_all[5] == 50)
assert(elapsed < 0.25, "expected parallel sleeps (<0.25s), got " .. tostring(elapsed) .. "s")

-- 4. async.pawait catches rejections, task errors, and preserves multi-return
async.run(function()
	local ok1, v1, v2 = async.pawait(async.resolve("a", "b"))
	assert(ok1 == true and v1 == "a" and v2 == "b")

	local ok2, v_plain = async.pawait(123)
	assert(ok2 == true and v_plain == 123)

	local ok3, err3 = async.pawait(async.reject("nope"))
	assert(ok3 == false and err3 == "nope")

	local bad_task = async.spawn(function()
		async.await(async.sleep(5))
		error("task_boom")
	end)
	local ok4, err4 = async.pawait(bad_task)
	assert(ok4 == false and string.find(err4, "task_boom", 1, true))
end)

-- 5. async.await error propagation out of async.run
local run_ok, run_err = pcall(async.run, function()
	async.await(async.reject("fatal_reason"))
end)
assert(not run_ok and string.find(tostring(run_err), "fatal_reason", 1, true))

-- 6. async.yield cooperative interleaving
local log = {}
async.run(function()
	local tA = async.spawn(function()
		table.insert(log, "A1")
		async.yield()
		table.insert(log, "A2")
	end)
	local tB = async.spawn(function()
		table.insert(log, "B1")
		async.yield()
		table.insert(log, "B2")
	end)
	async.await(tA)
	async.await(tB)
end)
assert(table.concat(log, ",") == "A1,B1,A2,B2", "unexpected interleaving: " .. table.concat(log, ","))

-- 7. async.all order preservation, empty table, mixed values, rejection
async.run(function()
	local empty = async.await(async.all({}))
	assert(type(empty) == "table" and #empty == 0)

	local ordered = async.await(async.all({
		async.spawn(function()
			async.await(async.sleep(40))
			return "slow"
		end),
		async.spawn(function()
			async.await(async.sleep(5))
			return "fast"
		end),
		"immediate",
	}))
	assert(ordered[1] == "slow" and ordered[2] == "fast" and ordered[3] == "immediate")

	local ok, err = async.pawait(async.all({
		async.sleep(20),
		async.reject("all_failed"),
	}))
	assert(not ok and err == "all_failed")
end)

-- 8. async.race
async.run(function()
	local winner = async.await(async.race({
		async.spawn(function()
			async.await(async.sleep(80))
			return "slow"
		end),
		async.spawn(function()
			async.await(async.sleep(10))
			return "fast"
		end),
	}))
	assert(winner == "fast", "expected fast winner, got " .. tostring(winner))

	local ok, err = async.pawait(async.race({
		async.spawn(function()
			async.await(async.sleep(80))
			return "late"
		end),
		async.reject("quick_fail"),
	}))
	assert(not ok and err == "quick_fail")

	local imm = async.await(async.race({ async.sleep(50), 99 }))
	assert(imm == 99)

	assert(not pcall(async.race, {}))
end)

-- 9. async.defer, promise:status(), tostring(promise)
async.run(function()
	local p, resolve, reject = async.defer()
	assert(p:status() == "pending")
	assert(tostring(p) == "promise (pending)")
	async.spawn(function()
		async.await(async.sleep(10))
		resolve("done", 7)
	end)
	local r1, r2 = async.await(p)
	assert(r1 == "done" and r2 == 7)
	assert(p:status() == "fulfilled")
	assert(tostring(p) == "promise (fulfilled)")

	local p2, _, rej2 = async.defer()
	rej2("cancelled")
	assert(p2:status() == "rejected")
	assert(tostring(p2) == "promise (rejected)")
end)

-- 10. Detached spawned task finishes before async.run returns
local bg_done = false
async.run(function()
	async.spawn(function()
		async.await(async.sleep(20))
		bg_done = true
	end)
	return "main_done"
end)
assert(bg_done == true, "detached background task did not finish before async.run exited")

-- 11. Guardrails
local pending_p = async.defer()
assert(not pcall(async.await, pending_p)) -- main thread
assert(not pcall(async.yield))            -- main thread
async.run(function()
	assert(not pcall(async.run, function() end))
end)

-- Deadlock detection when awaiting permanently pending promise
local dl_ok, dl_err = pcall(async.run, function()
	local stuck = async.defer()
	async.await(stuck)
end)
assert(not dl_ok and string.find(tostring(dl_err), "deadlock", 1, true),
	"expected deadlock error, got: " .. tostring(dl_err))
