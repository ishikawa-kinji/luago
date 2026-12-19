local lg = require("luago")
if lg.os ~= "windows" then
	return
end

local reg = require("registry")
local proc = require("process")

-- 1. Read-only checks (always run, including in restricted/sandboxed environments)
assert(reg.key_exists(reg.HKLM, [[SOFTWARE\Microsoft\Windows NT\CurrentVersion]]) == true)
assert(reg.key_exists(reg.HKCU, [[Software\LuaGo_Definitely_Missing_XYZ]]) == false)

local prod_name, prod_type = assert(reg.get(reg.HKLM, [[SOFTWARE\Microsoft\Windows NT\CurrentVersion]], "ProductName"))
assert(type(prod_name) == "string" and #prod_name > 0 and prod_type == reg.SZ)

local ro_vals = assert(reg.list_values(reg.HKLM, [[SOFTWARE\Microsoft\Windows NT\CurrentVersion]]))
assert(#ro_vals > 0)

local ro_subs = assert(reg.list_subkeys(reg.HKLM, [[SOFTWARE\Microsoft\Windows NT]]))
local found_cv = false
for _, s in ipairs(ro_subs) do
	if s == "CurrentVersion" then
		found_cv = true
		break
	end
end
assert(found_cv, "expected CurrentVersion subkey under HKLM\\SOFTWARE\\Microsoft\\Windows NT")

local expanded = assert(reg.expand_string("%SYSTEMROOT%"))
assert(#expanded > 0 and expanded ~= "%SYSTEMROOT%")

-- Low-level read-only handle
local rh = assert(reg.open(reg.HKLM, [[SOFTWARE\Microsoft\Windows NT\CurrentVersion]], "read"))
assert(string.find(tostring(rh), "HKLM", 1, true))
local hprod, hprod_type = assert(rh:get("ProductName"))
assert(hprod == prod_name and hprod_type == reg.SZ)
assert(#assert(rh:values()) > 0)
assert(rh:close())
assert(tostring(rh) == "regkey (closed)")
assert(not pcall(function() rh:get("ProductName") end))

-- Error handling
assert(not pcall(reg.get, "INVALID", "sub", "v"))
local miss_v, miss_err = reg.get(reg.HKCU, [[Software\LuaGo_Definitely_Missing_XYZ]], "Nope")
assert(miss_v == nil and type(miss_err) == "string")

-- 2. Full HKCU read/write/delete CRUD checks
local base_key = string.format([[Software\LuaGoTest_%d_%d]], proc.pid(), os.time())
pcall(reg.delete_tree, reg.HKCU, base_key)

local existed, create_err = reg.create_key(reg.HKCU, base_key)
if existed == nil then
	if proc.getenv("LUAGO_REQUIRE_REGISTRY_WRITE") == "1" then
		error("registry write required but failed: " .. tostring(create_err))
	end
	return
end

local ok, err = pcall(function()
	assert(existed == false)
	assert(reg.key_exists(reg.HKCU, base_key) == true)

	-- SZ (auto-inferred)
	assert(reg.set(reg.HKCU, base_key, "StrAuto", "hello world"))
	local v, t = assert(reg.get(reg.HKCU, base_key, "StrAuto"))
	assert(v == "hello world" and t == reg.SZ)

	-- EXPAND_SZ
	assert(reg.set(reg.HKCU, base_key, "ExpVal", "%SYSTEMROOT%", reg.EXPAND_SZ))
	v, t = assert(reg.get(reg.HKCU, base_key, "ExpVal"))
	assert(v == "%SYSTEMROOT%" and t == reg.EXPAND_SZ)
	local exp2 = assert(reg.expand_string(v))
	assert(#exp2 > 0 and exp2 ~= "%SYSTEMROOT%")

	-- DWORD (auto-inferred)
	assert(reg.set(reg.HKCU, base_key, "NumDword", 42))
	v, t = assert(reg.get(reg.HKCU, base_key, "NumDword"))
	assert(v == 42 and t == reg.DWORD)

	-- QWORD
	assert(reg.set(reg.HKCU, base_key, "NumQword", 123456789012, reg.QWORD))
	v, t = assert(reg.get(reg.HKCU, base_key, "NumQword"))
	assert(v == 123456789012 and t == reg.QWORD)

	-- BINARY (including null byte)
	local raw_bin = "A\000B\255"
	assert(reg.set(reg.HKCU, base_key, "BinVal", raw_bin, reg.BINARY))
	v, t = assert(reg.get(reg.HKCU, base_key, "BinVal"))
	assert(v == raw_bin and t == reg.BINARY)

	-- MULTI_SZ
	assert(reg.set(reg.HKCU, base_key, "MultiVal", { "one", "two", "three" }, reg.MULTI_SZ))
	v, t = assert(reg.get(reg.HKCU, base_key, "MultiVal"))
	assert(t == reg.MULTI_SZ and #v == 3)
	assert(v[1] == "one" and v[2] == "two" and v[3] == "three")

	-- list_values
	local val_names = assert(reg.list_values(reg.HKCU, base_key))
	assert(#val_names == 6)

	-- Subkeys & list_subkeys
	local sub = base_key .. [[\Child]]
	reg.create_key(reg.HKCU, sub)
	assert(reg.key_exists(reg.HKCU, sub) == true)
	local subs = assert(reg.list_subkeys(reg.HKCU, base_key))
	assert(#subs == 1 and subs[1] == "Child")

	-- delete_value & delete_key
	assert(reg.delete_value(reg.HKCU, base_key, "StrAuto"))
	local missing_v, missing_err = reg.get(reg.HKCU, base_key, "StrAuto")
	assert(missing_v == nil and type(missing_err) == "string")

	assert(reg.delete_key(reg.HKCU, sub))
	assert(reg.key_exists(reg.HKCU, sub) == false)

	-- Low-level writable handle API
	local h = assert(reg.open(reg.HKCU, base_key, "write"))
	assert(string.find(tostring(h), "HKCU", 1, true))
	assert(h:set("HandleKey", "via-handle"))
	local hv, ht = assert(h:get("HandleKey"))
	assert(hv == "via-handle" and ht == reg.SZ)
	local hvals = assert(h:values())
	assert(#hvals >= 5)
	assert(h:delete_value("HandleKey"))
	assert(h:close())
	assert(tostring(h) == "regkey (closed)")
	assert(not pcall(function() h:get("NumDword") end))

	-- Nested subkeys for delete_tree
	reg.create_key(reg.HKCU, base_key .. [[\Nested\Deep]])
end)

local del_ok, del_err = reg.delete_tree(reg.HKCU, base_key)
assert(ok, err)
assert(del_ok, del_err)
assert(reg.key_exists(reg.HKCU, base_key) == false)
