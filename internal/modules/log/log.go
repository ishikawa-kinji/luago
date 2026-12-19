package log

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/formats"
)

const loggerMT = "luago.log.logger"

const (
	levelDebug = iota
	levelInfo
	levelWarn
	levelError
	levelOff
)

func parseLevel(s string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return levelDebug, nil
	case "info":
		return levelInfo, nil
	case "warn", "warning":
		return levelWarn, nil
	case "error", "err":
		return levelError, nil
	case "off", "none", "silent":
		return levelOff, nil
	default:
		return levelInfo, fmt.Errorf("unknown log level: %q", s)
	}
}

func levelName(lvl int) string {
	switch lvl {
	case levelDebug:
		return "debug"
	case levelInfo:
		return "info"
	case levelWarn:
		return "warn"
	case levelError:
		return "error"
	default:
		return "off"
	}
}

type logSink struct {
	mu      sync.Mutex
	writer  io.Writer
	closer  io.Closer
	ownFile bool
}

func (s *logSink) writeLine(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writer != nil {
		_, _ = io.WriteString(s.writer, line+"\n")
	}
}

func (s *logSink) setOutput(target string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		newWriter io.Writer
		newCloser io.Closer
		ownFile   bool
	)
	switch strings.ToLower(target) {
	case "stderr", "":
		newWriter = os.Stderr
	case "stdout":
		newWriter = os.Stdout
	default:
		f, err := os.OpenFile(target, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		newWriter = f
		newCloser = f
		ownFile = true
	}

	if s.ownFile && s.closer != nil {
		_ = s.closer.Close()
	}
	s.writer = newWriter
	s.closer = newCloser
	s.ownFile = ownFile
	return nil
}

func (s *logSink) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ownFile && s.closer != nil {
		err := s.closer.Close()
		s.closer = nil
		s.ownFile = false
		s.writer = nil
		return err
	}
	return nil
}

type logger struct {
	mu     sync.Mutex
	level  int
	format string
	sink   *logSink
	fields map[string]any
}

func newDefaultLogger() *logger {
	return &logger{
		level:  levelInfo,
		format: "text",
		sink:   &logSink{writer: os.Stderr},
		fields: make(map[string]any),
	}
}

func (lg *logger) child(extra map[string]any) *logger {
	lg.mu.Lock()
	defer lg.mu.Unlock()
	merged := make(map[string]any, len(lg.fields)+len(extra))
	for k, v := range lg.fields {
		merged[k] = v
	}
	for k, v := range extra {
		merged[k] = v
	}
	return &logger{
		level:  lg.level,
		format: lg.format,
		sink:   lg.sink,
		fields: merged,
	}
}

func (lg *logger) emit(lvl int, msg string, extra map[string]any) {
	lg.mu.Lock()
	if lvl < lg.level {
		lg.mu.Unlock()
		return
	}
	format := lg.format
	sink := lg.sink
	merged := make(map[string]any, len(lg.fields)+len(extra))
	for k, v := range lg.fields {
		merged[k] = v
	}
	for k, v := range extra {
		merged[k] = v
	}
	lg.mu.Unlock()

	ts := time.Now().UTC().Format(time.RFC3339)
	lname := strings.ToUpper(levelName(lvl))

	if format == "json" {
		payload := make(map[string]any, len(merged)+3)
		for k, v := range merged {
			payload[k] = v
		}
		payload["time"] = ts
		payload["level"] = levelName(lvl)
		payload["msg"] = msg
		if raw, err := json.Marshal(payload); err == nil {
			sink.writeLine(string(raw))
		}
		return
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s [%-5s] %s", ts, lname, msg)
	if len(merged) > 0 {
		keys := make([]string, 0, len(merged))
		for k := range merged {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			valStr := fmt.Sprint(merged[k])
			if strings.ContainsAny(valStr, " \t\n\"") {
				fmt.Fprintf(&b, " %s=%q", k, valStr)
			} else {
				fmt.Fprintf(&b, " %s=%s", k, valStr)
			}
		}
	}
	sink.writeLine(b.String())
}

func extractFields(L *lua.LState, idx int) (map[string]any, error) {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return nil, nil
	}
	tbl := L.CheckTable(idx)
	goVal, err := formats.LuaToGo(tbl)
	if err != nil {
		return nil, err
	}
	m, ok := goVal.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("log fields must be a key-value table")
	}
	return m, nil
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func checkLogger(L *lua.LState) *logger {
	ud := L.CheckUserData(1)
	lg, ok := ud.Value.(*logger)
	if !ok {
		L.ArgError(1, "logger expected")
	}
	return lg
}

func pushLoggerUD(L *lua.LState, lg *logger) int {
	ud := L.NewUserData()
	ud.Value = lg
	L.SetMetatable(ud, L.GetTypeMetatable(loggerMT))
	L.Push(ud)
	return 1
}

func registerLoggerMT(L *lua.LState) {
	mt := L.NewTypeMetatable(loggerMT)
	methods := L.NewTable()
	makeMethod := func(lvl int) lua.LGFunction {
		return func(L *lua.LState) int {
			lg := checkLogger(L)
			msg := L.CheckString(2)
			fields, err := extractFields(L, 3)
			if err != nil {
				return pushError(L, err)
			}
			lg.emit(lvl, msg, fields)
			return 0
		}
	}
	L.SetField(methods, "debug", L.NewFunction(makeMethod(levelDebug)))
	L.SetField(methods, "info", L.NewFunction(makeMethod(levelInfo)))
	L.SetField(methods, "warn", L.NewFunction(makeMethod(levelWarn)))
	L.SetField(methods, "error", L.NewFunction(makeMethod(levelError)))
	L.SetField(methods, "with", L.NewFunction(func(L *lua.LState) int {
		lg := checkLogger(L)
		fields, err := extractFields(L, 2)
		if err != nil {
			return pushError(L, err)
		}
		return pushLoggerUD(L, lg.child(fields))
	}))
	L.SetField(methods, "set_level", L.NewFunction(func(L *lua.LState) int {
		lg := checkLogger(L)
		lvl, err := parseLevel(L.CheckString(2))
		if err != nil {
			return pushError(L, err)
		}
		lg.mu.Lock()
		lg.level = lvl
		lg.mu.Unlock()
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "get_level", L.NewFunction(func(L *lua.LState) int {
		lg := checkLogger(L)
		lg.mu.Lock()
		name := levelName(lg.level)
		lg.mu.Unlock()
		L.Push(lua.LString(name))
		return 1
	}))
	L.SetField(methods, "set_format", L.NewFunction(func(L *lua.LState) int {
		lg := checkLogger(L)
		f := strings.ToLower(L.CheckString(2))
		if f != "text" && f != "json" {
			return pushError(L, fmt.Errorf("unknown log format: %q (expected text or json)", f))
		}
		lg.mu.Lock()
		lg.format = f
		lg.mu.Unlock()
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "set_output", L.NewFunction(func(L *lua.LState) int {
		lg := checkLogger(L)
		if err := lg.sink.setOutput(L.CheckString(2)); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "close", L.NewFunction(func(L *lua.LState) int {
		lg := checkLogger(L)
		if err := lg.sink.close(); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(mt, "__index", methods)
}

// Loader returns the Lua module loader for `require("log")`.
// Each LState gets its own default logger instance so tests remain isolated.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerLoggerMT(L)
		def := newDefaultLogger()

		mod := L.NewTable()
		makeLogFn := func(lvl int) lua.LGFunction {
			return func(L *lua.LState) int {
				msg := L.CheckString(1)
				fields, err := extractFields(L, 2)
				if err != nil {
					return pushError(L, err)
				}
				def.emit(lvl, msg, fields)
				return 0
			}
		}
		L.SetField(mod, "debug", L.NewFunction(makeLogFn(levelDebug)))
		L.SetField(mod, "info", L.NewFunction(makeLogFn(levelInfo)))
		L.SetField(mod, "warn", L.NewFunction(makeLogFn(levelWarn)))
		L.SetField(mod, "error", L.NewFunction(makeLogFn(levelError)))
		L.SetField(mod, "set_level", L.NewFunction(func(L *lua.LState) int {
			lvl, err := parseLevel(L.CheckString(1))
			if err != nil {
				return pushError(L, err)
			}
			def.mu.Lock()
			def.level = lvl
			def.mu.Unlock()
			L.Push(lua.LTrue)
			return 1
		}))
		L.SetField(mod, "get_level", L.NewFunction(func(L *lua.LState) int {
			def.mu.Lock()
			name := levelName(def.level)
			def.mu.Unlock()
			L.Push(lua.LString(name))
			return 1
		}))
		L.SetField(mod, "set_format", L.NewFunction(func(L *lua.LState) int {
			f := strings.ToLower(L.CheckString(1))
			if f != "text" && f != "json" {
				return pushError(L, fmt.Errorf("unknown log format: %q (expected text or json)", f))
			}
			def.mu.Lock()
			def.format = f
			def.mu.Unlock()
			L.Push(lua.LTrue)
			return 1
		}))
		L.SetField(mod, "set_output", L.NewFunction(func(L *lua.LState) int {
			if err := def.sink.setOutput(L.CheckString(1)); err != nil {
				return pushError(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		}))
		L.SetField(mod, "close", L.NewFunction(func(L *lua.LState) int {
			if err := def.sink.close(); err != nil {
				return pushError(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		}))
		L.SetField(mod, "new", L.NewFunction(func(L *lua.LState) int {
			lg := newDefaultLogger()
			if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
				opts := L.CheckTable(1)
				if lv := opts.RawGetString("level"); lv != lua.LNil {
					lvl, err := parseLevel(lv.String())
					if err != nil {
						return pushError(L, err)
					}
					lg.level = lvl
				}
				if fv := opts.RawGetString("format"); fv != lua.LNil {
					f := strings.ToLower(fv.String())
					if f != "text" && f != "json" {
						return pushError(L, fmt.Errorf("unknown log format: %q (expected text or json)", f))
					}
					lg.format = f
				}
				if ov := opts.RawGetString("output"); ov != lua.LNil {
					if err := lg.sink.setOutput(ov.String()); err != nil {
						return pushError(L, err)
					}
				}
				if flds, ok := opts.RawGetString("fields").(*lua.LTable); ok {
					goVal, err := formats.LuaToGo(flds)
					if err != nil {
						_ = lg.sink.close()
						return pushError(L, err)
					}
					if m, ok := goVal.(map[string]any); ok {
						lg.fields = m
					}
				}
			}
			return pushLoggerUD(L, lg)
		}))

		L.Push(mod)
		return 1
	}
}
