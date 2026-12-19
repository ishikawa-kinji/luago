local path = require("path")
local fs = require("fs")
local async = require("async")

-- path module
assert(type(path.sep) == "string" and #path.sep == 1)
assert(type(path.list_sep) == "string" and #path.list_sep == 1)

local joined = path.join("a", "b", "c.txt")
assert(path.base(joined) == "c.txt")
assert(path.ext(joined) == ".txt")
assert(path.dir(joined) == path.join("a", "b"))
assert(path.clean(path.join("a", "b", "..", "c")) == path.join("a", "c"))
assert(path.to_slash(joined) == "a/b/c.txt")
assert(path.from_slash("a/b/c.txt") == joined)

local d, f = path.split(path.join("dir", "file.lua"))
assert(f == "file.lua" and #d > 0)

local abs = assert(path.abs("."))
assert(path.is_abs(abs) == true)
assert(path.is_abs("relative/file") == false)
local rel = assert(path.rel(abs, path.join(abs, "sub", "x.lua")))
assert(rel == path.join("sub", "x.lua"))

assert(path.match("*.lua", "main.lua") == true)
assert(path.match("*.lua", "main.go") == false)

-- fs module (isolated temp directory)
local tmp = assert(fs.temp_dir("", "luago-fs-test-*"))
local ok, err = pcall(function()
	assert(fs.exists(tmp) == true)
	assert(fs.is_dir(tmp) == true)
	assert(fs.is_file(tmp) == false)

	-- mkdir & mkdir_all
	local sub = path.join(tmp, "sub")
	assert(fs.mkdir(sub))
	local deep = path.join(tmp, "a", "b", "c")
	assert(fs.mkdir_all(deep))
	assert(fs.is_dir(deep) == true)

	-- write_file, read_file, append_file
	local file1 = path.join(sub, "hello.txt")
	assert(fs.write_file(file1, "hello"))
	assert(fs.append_file(file1, " world"))
	assert(fs.read_file(file1) == "hello world")
	assert(fs.exists(file1) == true)
	assert(fs.is_file(file1) == true)
	assert(fs.is_dir(file1) == false)

	-- stat & lstat
	local st = assert(fs.stat(file1))
	assert(st.name == "hello.txt")
	assert(st.size == 11)
	assert(st.is_file == true and st.is_dir == false)
	assert(type(st.mod_time) == "number" and st.mod_time > 0)
	local lst = assert(fs.lstat(file1))
	assert(lst.size == 11)

	-- copy_file & rename
	local file2 = path.join(sub, "copy.txt")
	local copied = assert(fs.copy_file(file1, file2))
	assert(copied == 11)
	assert(fs.read_file(file2) == "hello world")

	local file3 = path.join(sub, "renamed.txt")
	assert(fs.rename(file2, file3))
	assert(fs.exists(file2) == false)
	assert(fs.exists(file3) == true)

	-- list_dir
	local entries = assert(fs.list_dir(sub))
	assert(#entries == 2)
	local names = {}
	for _, e in ipairs(entries) do
		names[e.name] = e
	end
	assert(names["hello.txt"] and names["hello.txt"].is_file)
	assert(names["renamed.txt"] and names["renamed.txt"].size == 11)

	-- glob
	local matches = assert(fs.glob(path.join(sub, "*.txt")))
	assert(#matches == 2)

	-- walk (collect mode)
	local all_walk = assert(fs.walk(tmp))
	assert(#all_walk >= 6)

	-- walk (callback mode with SkipDir)
	local seen_skip = {}
	assert(fs.walk(tmp, function(e)
		table.insert(seen_skip, e.name)
		if e.name == "a" and e.is_dir then
			return false -- skip subtree a/b/c
		end
	end))
	for _, name in ipairs(seen_skip) do
		assert(name ~= "b" and name ~= "c", "walk should have skipped dir a")
	end

	-- temp_file
	local tf = assert(fs.temp_file(tmp, "t-*.tmp"))
	assert(fs.exists(tf))
	assert(fs.remove(tf))
	assert(fs.exists(tf) == false)

	-- cwd check
	local cwd = assert(fs.cwd())
	assert(type(cwd) == "string" and #cwd > 0)

	-- missing file error convention
	local missing_data, missing_err = fs.read_file(path.join(tmp, "does_not_exist.txt"))
	assert(missing_data == nil and type(missing_err) == "string")

	-- async variants
	local async_file = path.join(tmp, "async.txt")
	local async_copy = path.join(tmp, "async_copy.txt")
	async.run(function()
		assert(async.await(fs.write_file_async(async_file, "async-1")) == true)
		assert(async.await(fs.append_file_async(async_file, "-ok")) == true)
		assert(async.await(fs.read_file_async(async_file)) == "async-1-ok")

		local ast = async.await(fs.stat_async(async_file))
		assert(ast.size == 10 and ast.is_file == true)

		local acopied = async.await(fs.copy_file_async(async_file, async_copy))
		assert(acopied == 10)
		assert(async.await(fs.read_file_async(async_copy)) == "async-1-ok")

		local dir_list = async.await(fs.list_dir_async(sub))
		assert(#dir_list == 2)

		assert(async.await(fs.remove_all_async(async_copy)) == true)
		assert(fs.exists(async_copy) == false)

		local aok, aerr = async.pawait(fs.read_file_async(path.join(tmp, "no_such_async.txt")))
		assert(aok == false and type(aerr) == "string")
	end)
end)

fs.remove_all(tmp)
assert(ok, err)
assert(fs.exists(tmp) == false)
