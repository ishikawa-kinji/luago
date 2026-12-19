package process

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

const processTypeName = "luago.process"
const defaultReadSize = 4096

// Loader returns the Lua module loader for `require("process")`.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		registerProcessMetatable(L, loop)

		mod := L.NewTable()

		// Current process helpers
		L.SetField(mod, "pid", L.NewFunction(procPID))
		L.SetField(mod, "ppid", L.NewFunction(procPPID))
		L.SetField(mod, "exe", L.NewFunction(procExe))
		L.SetField(mod, "cwd", L.NewFunction(procCwd))
		L.SetField(mod, "chdir", L.NewFunction(procChdir))
		L.SetField(mod, "getenv", L.NewFunction(procGetEnv))
		L.SetField(mod, "setenv", L.NewFunction(procSetEnv))
		L.SetField(mod, "unsetenv", L.NewFunction(procUnsetEnv))
		L.SetField(mod, "environ", L.NewFunction(procEnviron))
		L.SetField(mod, "look_path", L.NewFunction(procLookPath))
		L.SetField(mod, "exit", L.NewFunction(procExit))

		// Subprocess execution
		L.SetField(mod, "exec", L.NewFunction(procExec))
		L.SetField(mod, "exec_async", L.NewFunction(makeExecAsync(loop)))
		L.SetField(mod, "spawn", L.NewFunction(procSpawn))

		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

// --- Current process helpers ---

func procPID(L *lua.LState) int {
	L.Push(lua.LNumber(os.Getpid()))
	return 1
}

func procPPID(L *lua.LState) int {
	L.Push(lua.LNumber(os.Getppid()))
	return 1
}

func procExe(L *lua.LState) int {
	exe, err := os.Executable()
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(exe))
	return 1
}

func procCwd(L *lua.LState) int {
	dir, err := os.Getwd()
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(dir))
	return 1
}

func procChdir(L *lua.LState) int {
	if err := os.Chdir(L.CheckString(1)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func procGetEnv(L *lua.LState) int {
	val, ok := os.LookupEnv(L.CheckString(1))
	if !ok {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(lua.LString(val))
	return 1
}

func procSetEnv(L *lua.LState) int {
	if err := os.Setenv(L.CheckString(1), L.CheckString(2)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func procUnsetEnv(L *lua.LState) int {
	if err := os.Unsetenv(L.CheckString(1)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func procEnviron(L *lua.LState) int {
	tbl := L.NewTable()
	for _, entry := range os.Environ() {
		if idx := strings.IndexByte(entry, '='); idx >= 0 {
			tbl.RawSetString(entry[:idx], lua.LString(entry[idx+1:]))
		}
	}
	L.Push(tbl)
	return 1
}

func procLookPath(L *lua.LState) int {
	p, err := exec.LookPath(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(p))
	return 1
}

func procExit(L *lua.LState) int {
	os.Exit(L.OptInt(1, 0))
	return 0
}

// --- Command specification ---

type commandSpec struct {
	name       string
	args       []string
	dir        string
	env        []string
	hasEnv     bool
	stdinData  string
	hasStdin   bool
	timeout    time.Duration
	shell      bool
	stdinMode  string
	stdoutMode string
	stderrMode string
}

var optionKeys = map[string]bool{
	"args":       true,
	"dir":        true,
	"env":        true,
	"clear_env":  true,
	"stdin":      true,
	"stdin_mode": true,
	"stdout":     true,
	"stderr":     true,
	"timeout_ms": true,
	"shell":      true,
}

func isOptionsTable(tbl *lua.LTable) bool {
	if tbl.Len() > 0 {
		return false
	}
	isOpts := false
	tbl.ForEach(func(k, _ lua.LValue) {
		if s, ok := k.(lua.LString); ok && optionKeys[string(s)] {
			isOpts = true
		}
	})
	return isOpts
}

func readStringArray(tbl *lua.LTable) []string {
	n := tbl.Len()
	if n == 0 {
		return nil
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = tbl.RawGetInt(i + 1).String()
	}
	return out
}

func parseCommandSpec(L *lua.LState) commandSpec {
	spec := commandSpec{
		name:       L.CheckString(1),
		stdinMode:  "pipe",
		stdoutMode: "pipe",
		stderrMode: "pipe",
	}

	var opts *lua.LTable
	top := L.GetTop()
	if top >= 2 && L.Get(2) != lua.LNil {
		t2 := L.CheckTable(2)
		if top >= 3 && L.Get(3) != lua.LNil {
			spec.args = readStringArray(t2)
			opts = L.CheckTable(3)
		} else if isOptionsTable(t2) {
			opts = t2
		} else {
			spec.args = readStringArray(t2)
		}
	}

	if opts == nil {
		return spec
	}

	if v := opts.RawGetString("args"); v != lua.LNil {
		if t, ok := v.(*lua.LTable); ok {
			spec.args = readStringArray(t)
		}
	}
	if v := opts.RawGetString("dir"); v != lua.LNil {
		spec.dir = v.String()
	}
	if v := opts.RawGetString("shell"); v != lua.LNil {
		spec.shell = lua.LVAsBool(v)
	}
	if v := opts.RawGetString("timeout_ms"); v != lua.LNil {
		if num, ok := v.(lua.LNumber); ok && num > 0 {
			spec.timeout = time.Duration(float64(num) * float64(time.Millisecond))
		}
	}
	if v := opts.RawGetString("stdin"); v != lua.LNil {
		s := v.String()
		spec.stdinData = s
		spec.hasStdin = true
		if s == "pipe" || s == "inherit" || s == "null" {
			spec.stdinMode = s
		}
	}
	if v := opts.RawGetString("stdin_mode"); v != lua.LNil {
		spec.stdinMode = v.String()
	}
	if v := opts.RawGetString("stdout"); v != lua.LNil {
		spec.stdoutMode = v.String()
	}
	if v := opts.RawGetString("stderr"); v != lua.LNil {
		spec.stderrMode = v.String()
	}

	clearEnv := lua.LVAsBool(opts.RawGetString("clear_env"))
	envVal := opts.RawGetString("env")
	if clearEnv || envVal != lua.LNil {
		spec.hasEnv = true
		envMap := make(map[string]string)
		if !clearEnv {
			for _, e := range os.Environ() {
				if idx := strings.IndexByte(e, '='); idx >= 0 {
					envMap[e[:idx]] = e[idx+1:]
				}
			}
		}
		if envTbl, ok := envVal.(*lua.LTable); ok {
			envTbl.ForEach(func(k, v lua.LValue) {
				if k.Type() == lua.LTString {
					if v == lua.LNil {
						delete(envMap, k.String())
					} else {
						envMap[k.String()] = v.String()
					}
				}
			})
		}
		spec.env = make([]string, 0, len(envMap))
		for k, v := range envMap {
			spec.env = append(spec.env, k+"="+v)
		}
	}

	return spec
}

func buildExecCmd(ctx context.Context, spec commandSpec) *exec.Cmd {
	var cmd *exec.Cmd
	if spec.shell {
		if goruntime.GOOS == "windows" {
			shell := os.Getenv("COMSPEC")
			if shell == "" {
				shell = "cmd.exe"
			}
			cmd = exec.CommandContext(ctx, shell, "/c", spec.name)
		} else {
			cmd = exec.CommandContext(ctx, "/bin/sh", "-c", spec.name)
		}
	} else {
		cmd = exec.CommandContext(ctx, spec.name, spec.args...)
	}

	if spec.dir != "" {
		cmd.Dir = spec.dir
	}
	if spec.hasEnv {
		cmd.Env = spec.env
	}
	return cmd
}

// --- One-shot exec / exec_async ---

type execResult struct {
	stdout   string
	stderr   string
	exitCode int
	ok       bool
	timedOut bool
}

func runExec(parentCtx context.Context, spec commandSpec) (execResult, error) {
	ctx := parentCtx
	var cancel context.CancelFunc
	if spec.timeout > 0 {
		ctx, cancel = context.WithTimeout(parentCtx, spec.timeout)
		defer cancel()
	}

	cmd := buildExecCmd(ctx, spec)
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	if spec.hasStdin {
		cmd.Stdin = strings.NewReader(spec.stdinData)
	}

	err := cmd.Run()

	if spec.timeout > 0 && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return execResult{
			stdout:   stdoutBuf.String(),
			stderr:   stderrBuf.String(),
			exitCode: -1,
			ok:       false,
			timedOut: true,
		}, nil
	}

	if err == nil {
		return execResult{
			stdout:   stdoutBuf.String(),
			stderr:   stderrBuf.String(),
			exitCode: 0,
			ok:       true,
		}, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return execResult{
			stdout:   stdoutBuf.String(),
			stderr:   stderrBuf.String(),
			exitCode: exitErr.ExitCode(),
			ok:       false,
		}, nil
	}

	return execResult{}, err
}

func execResultToTable(L *lua.LState, r execResult) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("stdout", lua.LString(r.stdout))
	tbl.RawSetString("stderr", lua.LString(r.stderr))
	tbl.RawSetString("exit_code", lua.LNumber(r.exitCode))
	tbl.RawSetString("ok", lua.LBool(r.ok))
	tbl.RawSetString("timed_out", lua.LBool(r.timedOut))
	return tbl
}

func procExec(L *lua.LState) int {
	spec := parseCommandSpec(L)
	res, err := runExec(context.Background(), spec)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(execResultToTable(L, res))
	return 1
}

func makeExecAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		spec := parseCommandSpec(L)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return runExec(ctx, spec)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{execResultToTable(L, res.(execResult))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

// --- Spawned interactive child process ---

// Child wraps a running OS subprocess with thread-safe pipe access.
type Child struct {
	cmd *exec.Cmd
	pid int

	stdinMu     sync.Mutex
	stdin       io.WriteCloser
	stdinClosed bool

	stdoutMu  sync.Mutex
	stdout    io.ReadCloser
	stdoutBuf *bufio.Reader

	stderrMu  sync.Mutex
	stderr    io.ReadCloser
	stderrBuf *bufio.Reader

	waitOnce sync.Once
	waitErr  error

	stateMu  sync.Mutex
	exited   bool
	exitCode int
}

type waitResult struct {
	exitCode int
	ok       bool
}

func (c *Child) wait() (waitResult, error) {
	c.waitOnce.Do(func() {
		err := c.cmd.Wait()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
				err = nil
			} else {
				code = -1
			}
		}
		c.stateMu.Lock()
		c.exited = true
		c.exitCode = code
		c.stateMu.Unlock()
		c.waitErr = err
	})

	if c.waitErr != nil {
		return waitResult{}, c.waitErr
	}
	c.stateMu.Lock()
	code := c.exitCode
	c.stateMu.Unlock()
	return waitResult{exitCode: code, ok: code == 0}, nil
}

func (c *Child) running() bool {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return !c.exited
}

func (c *Child) statusText() string {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if !c.exited {
		return fmt.Sprintf("process (pid=%d, running)", c.pid)
	}
	return fmt.Sprintf("process (pid=%d, exited=%d)", c.pid, c.exitCode)
}

func (c *Child) writeStdin(data []byte) (int, error) {
	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	if c.stdin == nil || c.stdinClosed {
		return 0, errors.New("stdin pipe is not open")
	}
	return c.stdin.Write(data)
}

func (c *Child) closeStdin() error {
	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	if c.stdin == nil || c.stdinClosed {
		return nil
	}
	c.stdinClosed = true
	return c.stdin.Close()
}

func readChunk(mu *sync.Mutex, br *bufio.Reader, maxBytes int) (string, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	if br == nil {
		return "", false, errors.New("pipe is not available")
	}
	if maxBytes <= 0 {
		maxBytes = defaultReadSize
	}
	buf := make([]byte, maxBytes)
	n, err := br.Read(buf)
	if n > 0 {
		return string(buf[:n]), false, nil
	}
	if err == io.EOF {
		return "", true, nil
	}
	return "", false, err
}

func readLine(mu *sync.Mutex, br *bufio.Reader) (string, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	if br == nil {
		return "", false, errors.New("pipe is not available")
	}
	line, err := br.ReadString('\n')
	if len(line) > 0 {
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")
		return line, false, nil
	}
	if err == io.EOF {
		return "", true, nil
	}
	return "", false, err
}

func (c *Child) kill() error {
	if c.cmd.Process == nil {
		return nil
	}
	err := c.cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}

func procSpawn(L *lua.LState) int {
	spec := parseCommandSpec(L)
	cmd := buildExecCmd(context.Background(), spec)

	child := &Child{cmd: cmd}
	var err error

	switch spec.stdinMode {
	case "pipe", "":
		child.stdin, err = cmd.StdinPipe()
		if err != nil {
			return pushError(L, err)
		}
	case "inherit":
		cmd.Stdin = os.Stdin
	case "null":
		cmd.Stdin = nil
	default:
		L.ArgError(2, "invalid stdin mode: "+spec.stdinMode)
	}

	switch spec.stdoutMode {
	case "pipe", "":
		child.stdout, err = cmd.StdoutPipe()
		if err != nil {
			return pushError(L, err)
		}
		child.stdoutBuf = bufio.NewReader(child.stdout)
	case "inherit":
		cmd.Stdout = os.Stdout
	case "null":
		cmd.Stdout = nil
	default:
		L.ArgError(2, "invalid stdout mode: "+spec.stdoutMode)
	}

	switch spec.stderrMode {
	case "pipe", "":
		child.stderr, err = cmd.StderrPipe()
		if err != nil {
			return pushError(L, err)
		}
		child.stderrBuf = bufio.NewReader(child.stderr)
	case "inherit":
		cmd.Stderr = os.Stderr
	case "null":
		cmd.Stderr = nil
	default:
		L.ArgError(2, "invalid stderr mode: "+spec.stderrMode)
	}

	if err := cmd.Start(); err != nil {
		return pushError(L, err)
	}
	if cmd.Process != nil {
		child.pid = cmd.Process.Pid
	}

	ud := L.NewUserData()
	ud.Value = child
	L.SetMetatable(ud, L.GetTypeMetatable(processTypeName))
	L.Push(ud)
	return 1
}

func checkChild(L *lua.LState, idx int) *Child {
	ud := L.CheckUserData(idx)
	if c, ok := ud.Value.(*Child); ok {
		return c
	}
	L.ArgError(idx, "process handle expected")
	return nil
}

func waitResultToTable(L *lua.LState, wr waitResult) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("exit_code", lua.LNumber(wr.exitCode))
	tbl.RawSetString("ok", lua.LBool(wr.ok))
	return tbl
}

func registerProcessMetatable(L *lua.LState, loop *eventloop.Loop) {
	mt := L.NewTypeMetatable(processTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(checkChild(L, 1).statusText()))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"pid": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkChild(L, 1).pid))
			return 1
		},
		"running": func(L *lua.LState) int {
			L.Push(lua.LBool(checkChild(L, 1).running()))
			return 1
		},
		"write": func(L *lua.LState) int {
			c := checkChild(L, 1)
			n, err := c.writeStdin([]byte(L.CheckString(2)))
			if err != nil {
				return pushError(L, err)
			}
			L.Push(lua.LNumber(n))
			return 1
		},
		"write_async": func(L *lua.LState) int {
			c := checkChild(L, 1)
			data := []byte(L.CheckString(2))
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					return c.writeStdin(data)
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{lua.LNumber(res.(int))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"close_stdin": func(L *lua.LState) int {
			if err := checkChild(L, 1).closeStdin(); err != nil {
				return pushError(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
		"read_stdout": func(L *lua.LState) int {
			c := checkChild(L, 1)
			s, eof, err := readChunk(&c.stdoutMu, c.stdoutBuf, L.OptInt(2, defaultReadSize))
			if err != nil {
				return pushError(L, err)
			}
			if eof {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LString(s))
			return 1
		},
		"read_stdout_line": func(L *lua.LState) int {
			c := checkChild(L, 1)
			line, eof, err := readLine(&c.stdoutMu, c.stdoutBuf)
			if err != nil {
				return pushError(L, err)
			}
			if eof {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LString(line))
			return 1
		},
		"read_stdout_async": func(L *lua.LState) int {
			c := checkChild(L, 1)
			maxBytes := L.OptInt(2, defaultReadSize)
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					s, eof, err := readChunk(&c.stdoutMu, c.stdoutBuf, maxBytes)
					if err != nil {
						return nil, err
					}
					if eof {
						return nil, nil
					}
					return s, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					if res == nil {
						return []lua.LValue{lua.LNil}, nil
					}
					return []lua.LValue{lua.LString(res.(string))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"read_stdout_line_async": func(L *lua.LState) int {
			c := checkChild(L, 1)
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					line, eof, err := readLine(&c.stdoutMu, c.stdoutBuf)
					if err != nil {
						return nil, err
					}
					if eof {
						return nil, nil
					}
					return line, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					if res == nil {
						return []lua.LValue{lua.LNil}, nil
					}
					return []lua.LValue{lua.LString(res.(string))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"read_stderr": func(L *lua.LState) int {
			c := checkChild(L, 1)
			s, eof, err := readChunk(&c.stderrMu, c.stderrBuf, L.OptInt(2, defaultReadSize))
			if err != nil {
				return pushError(L, err)
			}
			if eof {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LString(s))
			return 1
		},
		"read_stderr_line": func(L *lua.LState) int {
			c := checkChild(L, 1)
			line, eof, err := readLine(&c.stderrMu, c.stderrBuf)
			if err != nil {
				return pushError(L, err)
			}
			if eof {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LString(line))
			return 1
		},
		"read_stderr_async": func(L *lua.LState) int {
			c := checkChild(L, 1)
			maxBytes := L.OptInt(2, defaultReadSize)
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					s, eof, err := readChunk(&c.stderrMu, c.stderrBuf, maxBytes)
					if err != nil {
						return nil, err
					}
					if eof {
						return nil, nil
					}
					return s, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					if res == nil {
						return []lua.LValue{lua.LNil}, nil
					}
					return []lua.LValue{lua.LString(res.(string))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"read_stderr_line_async": func(L *lua.LState) int {
			c := checkChild(L, 1)
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					line, eof, err := readLine(&c.stderrMu, c.stderrBuf)
					if err != nil {
						return nil, err
					}
					if eof {
						return nil, nil
					}
					return line, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					if res == nil {
						return []lua.LValue{lua.LNil}, nil
					}
					return []lua.LValue{lua.LString(res.(string))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"wait": func(L *lua.LState) int {
			wr, err := checkChild(L, 1).wait()
			if err != nil {
				return pushError(L, err)
			}
			L.Push(waitResultToTable(L, wr))
			return 1
		},
		"wait_async": func(L *lua.LState) int {
			c := checkChild(L, 1)
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					return c.wait()
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{waitResultToTable(L, res.(waitResult))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"kill": func(L *lua.LState) int {
			if err := checkChild(L, 1).kill(); err != nil {
				return pushError(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
