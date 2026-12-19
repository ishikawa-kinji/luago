local lg = require("luago")
local proc = require("process")
local async = require("async")
local fs = require("fs")

local is_win = lg.os == "windows"

-- Current process helpers
assert(proc.pid() > 0)
assert(proc.ppid() > 0)
assert(type(assert(proc.exe())) == "string")
assert(type(assert(proc.cwd())) == "string")

local env_key = "LUAGO_PROC_TEST_ENV"
assert(proc.setenv(env_key, "hello_env"))
assert(proc.getenv(env_key) == "hello_env")
assert(proc.environ()[env_key] == "hello_env")

-- Empty env var distinct from unset nil
assert(proc.setenv(env_key, ""))
assert(proc.getenv(env_key) == "")
assert(proc.unsetenv(env_key))
assert(proc.getenv(env_key) == nil)

-- look_path
if is_win then
	assert(type(assert(proc.look_path("cmd.exe"))) == "string")
else
	assert(type(assert(proc.look_path("sh"))) == "string")
end
local lp, lp_err = proc.look_path("definitely_missing_luago_binary_xyz")
assert(lp == nil and type(lp_err) == "string")

-- exec: stdout & exit code 0
local r1 = assert(proc.exec("echo luago_exec_ok", { shell = true }))
assert(r1.ok == true and r1.exit_code == 0 and r1.timed_out == false)
assert(string.find(r1.stdout, "luago_exec_ok", 1, true))

-- exec: non-zero exit code
local fail_cmd = is_win and "exit /b 7" or "exit 7"
local r_fail = assert(proc.exec(fail_cmd, { shell = true }))
assert(r_fail.ok == false and r_fail.exit_code == 7 and r_fail.timed_out == false)

-- exec: custom env and dir
local tmp = assert(fs.temp_dir("", "luago-proc-*"))
local ok_dir, err_dir = pcall(function()
	local env_cmd = is_win and "echo %CUSTOM_VAR%" or "echo $CUSTOM_VAR"
	local r_env = assert(proc.exec(env_cmd, {
		shell = true,
		dir = tmp,
		env = { CUSTOM_VAR = "injected_42" },
	}))
	assert(r_env.ok == true)
	assert(string.find(r_env.stdout, "injected_42", 1, true))
end)
fs.remove_all(tmp)
assert(ok_dir, err_dir)

-- exec: stdin piping with sort
local r_sort = assert(proc.exec("sort", { stdin = "cherry\napple\nbanana\n" }))
assert(r_sort.ok == true)
local idx_a = string.find(r_sort.stdout, "apple", 1, true)
local idx_b = string.find(r_sort.stdout, "banana", 1, true)
local idx_c = string.find(r_sort.stdout, "cherry", 1, true)
assert(idx_a and idx_b and idx_c and idx_a < idx_b and idx_b < idx_c,
	"unexpected sort output: " .. r_sort.stdout)

-- exec: missing binary returns nil, err
local r_miss, r_miss_err = proc.exec("nonexistent_binary_luago_xyz")
assert(r_miss == nil and type(r_miss_err) == "string")

-- exec: timeout_ms kills sleeping subprocess
local sleep_cmd, sleep_args
if is_win then
	sleep_cmd = "powershell"
	sleep_args = { "-NoProfile", "-Command", "Start-Sleep -Seconds 5" }
else
	sleep_cmd = "sleep"
	sleep_args = { "5" }
end
local r_to = assert(proc.exec(sleep_cmd, sleep_args, { timeout_ms = 200 }))
assert(r_to.ok == false and r_to.timed_out == true and r_to.exit_code == -1)

-- exec_async: parallel execution
async.run(function()
	local results = async.await(async.all({
		proc.exec_async("echo one", { shell = true }),
		proc.exec_async("echo two", { shell = true }),
		proc.exec_async("echo three", { shell = true }),
	}))
	assert(string.find(results[1].stdout, "one", 1, true))
	assert(string.find(results[2].stdout, "two", 1, true))
	assert(string.find(results[3].stdout, "three", 1, true))
end)

-- spawn: interactive stdin/stdout streaming with sort
async.run(function()
	local child = assert(proc.spawn("sort"))
	assert(child:pid() > 0)
	assert(child:running() == true)
	assert(string.find(tostring(child), "running", 1, true))

	assert(async.await(child:write_async("zeta\nalpha\nmiddle\n")) > 0)
	assert(child:close_stdin())

	local lines = {}
	while true do
		local line = async.await(child:read_stdout_line_async())
		if line == nil then
			break
		end
		table.insert(lines, line)
	end
	assert(#lines == 3, "expected 3 lines, got " .. tostring(#lines))
	assert(lines[1] == "alpha" and lines[2] == "middle" and lines[3] == "zeta")

	local wr = async.await(child:wait_async())
	assert(wr.ok == true and wr.exit_code == 0)
	assert(child:running() == false)
	assert(string.find(tostring(child), "exited=0", 1, true))
end)

-- spawn: kill long-running process
local victim = assert(proc.spawn(sleep_cmd, sleep_args))
assert(victim:running() == true)
assert(victim:kill())
local vwr = assert(victim:wait())
assert(vwr.ok == false)
assert(victim:running() == false)
