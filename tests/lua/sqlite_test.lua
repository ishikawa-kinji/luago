local sqlite = require("sqlite")
local buffer = require("buffer")
local async = require("async")
local fs = require("fs")
local path = require("path")

-- 1. In-memory DB: CRUD, params (varargs & table), BLOB, transaction, async
with(assert(sqlite.open(":memory:")), function(db)
	assert(db:is_open())
	assert(db:exec([[
		CREATE TABLE items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			price REAL NOT NULL,
			data BLOB
		)
	]]))

	local r1 = assert(db:exec("INSERT INTO items (name, price, data) VALUES (?, ?, ?)", "Apfel", 1.5, buffer.new("\001\002\003")))
	assert(r1.rows_affected == 1 and r1.last_insert_id == 1)

	local r2 = assert(db:exec("INSERT INTO items (name, price, data) VALUES (?, ?, ?)", { "Birne", 2.25, "raw" }))
	assert(r2.rows_affected == 1 and r2.last_insert_id == 2)

	local rows, cols = assert(db:query("SELECT id, name, price, data FROM items ORDER BY id"))
	assert(#cols == 4 and cols[2] == "name")
	assert(#rows == 2)
	assert(rows[1].name == "Apfel" and rows[1].price == 1.5 and rows[1].data == "\001\002\003")
	assert(rows[2].name == "Birne" and rows[2].price == 2.25)

	local one = assert(db:query_one("SELECT name FROM items WHERE id = ?", 2))
	assert(one.name == "Birne")
	local none, nerr = db:query_one("SELECT name FROM items WHERE id = ?", 999)
	assert(none == nil and nerr == nil)

	local cnt = assert(db:query_value("SELECT COUNT(*) FROM items"))
	assert(cnt == 2)

	-- Transaction commit with multi-return
	local a, b = db:transaction(function(tx)
		assert(tx:exec("INSERT INTO items (name, price) VALUES (?, ?)", "Kirsche", 3.0))
		return "committed", tx:query_value("SELECT COUNT(*) FROM items")
	end)
	assert(a == "committed" and b == 3)

	-- Transaction rollback on error
	local ok, err = pcall(function()
		db:transaction(function(tx)
			assert(tx:exec("INSERT INTO items (name, price) VALUES (?, ?)", "SollNichtBleiben", 9.9))
			error("rollback now")
		end)
	end)
	assert(not ok and string.find(tostring(err), "rollback now", 1, true))
	assert(db:query_value("SELECT COUNT(*) FROM items") == 3)

	-- Async operations
	async.run(function()
		local ar = async.await(db:exec_async("INSERT INTO items (name, price) VALUES (?, ?)", "Mango", 4.5))
		assert(ar.rows_affected == 1)
		local arows, acols = async.await(db:query_async("SELECT name FROM items WHERE price >= ? ORDER BY name", 3.0))
		assert(acols[1] == "name" and #arows == 2 and arows[1].name == "Kirsche" and arows[2].name == "Mango")
	end)
end)

-- 2. File-backed DB persistence
scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-sqlite-*"))
	defer(fs.remove_all, tmp)
	local db_path = path.join(tmp, "test.db")

	with(assert(sqlite.open(db_path)), function(db)
		assert(db:exec("CREATE TABLE kv (k TEXT PRIMARY KEY, v TEXT)"))
		assert(db:exec("INSERT INTO kv (k, v) VALUES (?, ?)", "hello", "world"))
	end)
	with(assert(sqlite.open(db_path)), function(db)
		assert(db:query_value("SELECT v FROM kv WHERE k = ?", "hello") == "world")
	end)
end)
