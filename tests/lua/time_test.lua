local t = require("time")
local async = require("async")

-- Monotonic clock
local m1 = t.monotonic_ns()
t.sleep(15)
local m2 = t.monotonic_ns()
assert(m2 > m1, "monotonic_ns must increase")
assert(t.monotonic_ms() >= 0)
assert(t.monotonic_sec() >= 0)

-- Wall clock & RFC3339
local u = t.unix()
assert(u > 1700000000)
assert(t.unix_ms() >= u * 1000)
assert(t.unix_ns() >= t.unix_ms() * 1000000)
local formatted = t.format_rfc3339(1700000000)
assert(formatted == "2023-11-14T22:13:20Z", "unexpected RFC3339: " .. formatted)
assert(assert(t.parse_rfc3339(formatted)) == 1700000000)
local bad_t, bad_err = t.parse_rfc3339("not-a-date")
assert(bad_t == nil and type(bad_err) == "string")

-- Stopwatch
local sw = t.stopwatch()
assert(string.find(tostring(sw), "stopwatch", 1, true))
t.sleep(15)
assert(sw:elapsed_ms() >= 10)
local lap1 = sw:lap()
assert(lap1 > 0)
sw:reset()
assert(sw:elapsed_sec() < 0.5)

-- High resolution toggle
assert(t.set_high_resolution(true) == true)
assert(t.is_high_resolution() == true)
assert(t.set_high_resolution(false) == true)
assert(t.is_high_resolution() == false)

-- sleep_async
async.run(function()
	local s = t.stopwatch()
	async.await(t.sleep_async(25))
	assert(s:elapsed_ms() >= 15)
end)

-- time.after (fire + cancel)
local after_fired = false
local cancelled_fired = false
async.run(function()
	local th = t.after(20, function()
		after_fired = true
	end)
	assert(th:active() == true)
	assert(string.find(tostring(th), "timer (after, active)", 1, true))

	local tc = t.after(40, function()
		cancelled_fired = true
	end)
	tc:cancel()
	assert(tc:active() == false)
	async.await(t.sleep_async(60))
end)
assert(after_fired == true, "time.after should have fired")
assert(cancelled_fired == false, "cancelled time.after should not fire")

-- time.every (3 ticks then stop)
local ticks = 0
local saw_dt = false
async.run(function()
	local iv
	iv = t.every(15, function(dt, tick)
		assert(dt > 0 and tick == ticks + 1)
		ticks = tick
		saw_dt = true
		if ticks >= 3 then
			iv:stop()
		end
	end)
	assert(iv:active() == true)
	assert(string.find(tostring(iv), "timer (every, active)", 1, true))
end)
assert(ticks == 3 and saw_dt == true, "expected 3 ticks from time.every, got " .. tostring(ticks))
