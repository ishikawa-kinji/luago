local lg = require("luago")

print("Hallo von LuaGo!")
print("Version:    " .. lg.version)
print("Plattform:  " .. lg.os .. "/" .. lg.arch)
print("Go-Runtime: " .. lg.go_version)

if arg and arg[0] then
	print("Skript:     " .. arg[0])
end

if arg and #arg > 0 then
	print("Argumente:")
	for i = 1, #arg do
		print("  [" .. i .. "] " .. arg[i])
	end
end
