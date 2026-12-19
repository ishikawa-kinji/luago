local compress = require("compress")
local archive = require("archive")
local buffer = require("buffer")
local fs = require("fs")
local path = require("path")

local sample = string.rep("LuaGo Pure-Go Compression & Archive Test 12345!\n", 40)

-- 1. compress: gzip, zlib, deflate, zstd (including buffer input)
do
	local gz = assert(compress.gzip(sample))
	assert(#gz < #sample)
	assert(assert(compress.gunzip(gz)) == sample)
	assert(assert(compress.gunzip(buffer.new(gz))) == sample)

	local zl = assert(compress.zlib_compress(buffer.new(sample)))
	assert(#zl < #sample)
	assert(assert(compress.zlib_decompress(zl)) == sample)

	local df = assert(compress.deflate(sample))
	assert(#df < #sample)
	assert(assert(compress.inflate(df)) == sample)

	local zs = assert(compress.zstd_compress(sample, "default"))
	assert(#zs < #sample)
	assert(assert(compress.zstd_decompress(zs)) == sample)
	local zs_fast = assert(compress.zstd_compress(buffer.new(sample), 1))
	assert(assert(compress.zstd_decompress(zs_fast)) == sample)

	local bad_gz, err_gz = compress.gunzip("not gzip")
	assert(bad_gz == nil and type(err_gz) == "string")
	local bad_zs, err_zs = compress.zstd_decompress("not zstd")
	assert(bad_zs == nil and type(err_zs) == "string")
end

-- 2. archive: ZIP & TAR / TAR.GZ (with scoped/with handles)
scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-archive-*"))
	defer(fs.remove_all, tmp)

	-- 2a. zip_create from map
	local map_zip = path.join(tmp, "map.zip")
	local n = assert(archive.zip_create(map_zip, {
		["a.txt"] = "alpha",
		["sub/b.txt"] = buffer.new("beta"),
	}))
	assert(n == 2)
	local list = assert(archive.zip_list(map_zip))
	assert(#list == 2)
	assert(assert(archive.zip_read(map_zip, "sub/b.txt")) == "beta")
	assert(assert(archive.zip_read(map_zip, "sub\\b.txt")) == "beta")

	local map_out = path.join(tmp, "map_out")
	assert(archive.zip_extract(map_zip, map_out) == 2)
	assert(assert(fs.read_file(path.join(map_out, "a.txt"))) == "alpha")
	assert(assert(fs.read_file(path.join(map_out, "sub", "b.txt"))) == "beta")

	-- 2b. Handle API with `with(...)`
	local handle_zip = path.join(tmp, "handle.zip")
	with(assert(archive.create_zip(handle_zip)), function(zw)
		assert(zw:add_bytes("hello.txt", "hallo zip"))
		assert(zw:add_dir(map_out, "copied"))
	end)
	with(assert(archive.open_zip(handle_zip)), function(zr)
		assert(zr:exists("hello.txt") == true)
		assert(zr:exists("missing.txt") == false)
		assert(assert(zr:read("hello.txt")) == "hallo zip")
		assert(assert(zr:read("copied/a.txt")) == "alpha")
		assert(#zr:list() == 3)
	end)

	-- 2c. TAR (uncompressed) & TAR.GZ (auto-detected)
	local tar_file = path.join(tmp, "pack.tar")
	assert(archive.tar_create(tar_file, map_out) == 2)
	assert(#assert(archive.tar_list(tar_file)) == 2)
	assert(assert(archive.tar_read(tar_file, "a.txt")) == "alpha")

	local tgz_file = path.join(tmp, "pack.tar.gz")
	assert(archive.tar_create(tgz_file, {
		["doc.md"] = "# Hello TAR.GZ",
		["nested/x.txt"] = "12345",
	}) == 2)
	assert(assert(archive.tar_read(tgz_file, "doc.md")) == "# Hello TAR.GZ")
	local tgz_out = path.join(tmp, "tgz_out")
	assert(archive.tar_extract(tgz_file, tgz_out) == 2)
	assert(assert(fs.read_file(path.join(tgz_out, "nested", "x.txt"))) == "12345")
end)
