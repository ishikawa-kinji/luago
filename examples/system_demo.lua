local lg = require("luago")
local path = require("path")
local fs = require("fs")
local proc = require("process")
local async = require("async")

print("=== LuaGo System Demo ===")
print("PID:", proc.pid(), "CWD:", fs.cwd())

local tmp = assert(fs.temp_dir("", "luago-demo-*"))
local ok, err = pcall(function()
	local target = path.join(tmp, "note.txt")
	async.run(function()
		async.await(fs.write_file_async(target, "Hallo aus LuaGo!\n"))
		local content = async.await(fs.read_file_async(target))
		print("Datei gelesen:", (string.gsub(content, "\n", "")))

		local res = async.await(proc.exec_async("echo Subprozess funktioniert!", { shell = true }))
		print("Subprozess stdout:", (string.gsub(res.stdout, "[\r\n]+", "")))
	end)
end)
fs.remove_all(tmp)
assert(ok, err)

if lg.os == "windows" then
	local reg = require("registry")
	local product = reg.get(reg.HKLM, [[SOFTWARE\Microsoft\Windows NT\CurrentVersion]], "ProductName")
	print("Windows ProductName:", tostring(product))
end
