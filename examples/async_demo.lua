local async = require("async")

local function fetch_item(name, delay_ms)
	return async.spawn(function()
		print(string.format("[%s] start (%d ms)", name, delay_ms))
		async.await(async.sleep(delay_ms))
		print(string.format("[%s] fertig", name))
		return name .. " OK"
	end)
end

local start = os.clock()

async.run(function()
	local results = async.await(async.all({
		fetch_item("Task-A", 80),
		fetch_item("Task-B", 40),
		fetch_item("Task-C", 60),
	}))

	print("Alle Ergebnisse:", table.concat(results, " | "))

	local winner = async.await(async.race({
		fetch_item("Schnell", 20),
		fetch_item("Langsam", 100),
	}))
	print("Race-Gewinner:", winner)
end)

print(string.format("Gesamtdauer: %.3f s", os.clock() - start))
