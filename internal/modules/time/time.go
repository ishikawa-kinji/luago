package luatime

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

const (
	stopwatchTypeName = "luago.stopwatch"
	timerTypeName     = "luago.timer"
)

var monotonicEpoch = time.Now()

type timerHandle struct {
	mgr        *Manager
	loop       *eventloop.Loop
	kind       string // "after" | "every"
	cancel     context.CancelFunc
	active     atomic.Bool
	releaseOne sync.Once
}

func (h *timerHandle) stop() {
	if h.cancel != nil {
		h.cancel()
	}
	h.deactivate()
}

func (h *timerHandle) deactivate() {
	h.releaseOne.Do(func() {
		h.active.Store(false)
		h.loop.AddPending(-1)
		h.mgr.removeTimer(h)
	})
}

// Manager tracks active timers/intervals and Windows high-resolution timer state
// for a single LuaGo Runtime instance.
type Manager struct {
	mu      sync.Mutex
	highRes bool
	timers  map[*timerHandle]struct{}
	closed  bool
}

// NewManager creates a new time Manager.
func NewManager() *Manager {
	return &Manager{
		timers: make(map[*timerHandle]struct{}),
	}
}

// SetHighResolution enables or disables 1ms OS timer resolution (Windows timeBeginPeriod).
func (m *Manager) SetHighResolution(enable bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	if enable == m.highRes {
		return true
	}
	if enable {
		if beginHighResTimer() {
			m.highRes = true
			return true
		}
		return false
	}
	endHighResTimer()
	m.highRes = false
	return true
}

// IsHighResolution reports whether high-resolution timer mode is currently enabled.
func (m *Manager) IsHighResolution() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.highRes
}

func (m *Manager) addTimer(h *timerHandle) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	m.timers[h] = struct{}{}
	return true
}

func (m *Manager) removeTimer(h *timerHandle) {
	m.mu.Lock()
	delete(m.timers, h)
	m.mu.Unlock()
}

// Close cancels all active timers/intervals and releases high-res timer state.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	timers := make([]*timerHandle, 0, len(m.timers))
	for h := range m.timers {
		timers = append(timers, h)
	}
	m.timers = make(map[*timerHandle]struct{})
	wasHighRes := m.highRes
	m.highRes = false
	m.mu.Unlock()

	for _, h := range timers {
		h.stop()
	}
	if wasHighRes {
		endHighResTimer()
	}
}

type stopwatch struct {
	start time.Time
	lap   time.Time
}

// Loader returns the Lua module loader for `require("time")`.
func Loader(loop *eventloop.Loop, mgr *Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		registerStopwatchMT(L)
		registerTimerMT(L)

		mod := L.NewTable()

		// Monotonic high-resolution clock
		L.SetField(mod, "monotonic_ns", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Since(monotonicEpoch).Nanoseconds()))
			return 1
		}))
		L.SetField(mod, "monotonic_ms", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(float64(time.Since(monotonicEpoch).Nanoseconds()) / 1e6))
			return 1
		}))
		L.SetField(mod, "monotonic_sec", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Since(monotonicEpoch).Seconds()))
			return 1
		}))

		// Wall clock
		L.SetField(mod, "unix", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Now().Unix()))
			return 1
		}))
		L.SetField(mod, "unix_ms", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Now().UnixMilli()))
			return 1
		}))
		L.SetField(mod, "unix_ns", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Now().UnixNano()))
			return 1
		}))
		L.SetField(mod, "format_rfc3339", L.NewFunction(func(L *lua.LState) int {
			t := time.Now()
			if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
				t = time.Unix(L.CheckInt64(1), 0)
			}
			L.Push(lua.LString(t.UTC().Format(time.RFC3339)))
			return 1
		}))
		L.SetField(mod, "parse_rfc3339", L.NewFunction(func(L *lua.LState) int {
			t, err := time.Parse(time.RFC3339, L.CheckString(1))
			if err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(lua.LNumber(t.Unix()))
			return 1
		}))

		// Sleep (sync & async)
		L.SetField(mod, "sleep", L.NewFunction(func(L *lua.LState) int {
			ms := float64(L.CheckNumber(1))
			if ms > 0 {
				time.Sleep(time.Duration(ms * float64(time.Millisecond)))
			}
			return 0
		}))
		L.SetField(mod, "sleep_async", L.NewFunction(func(L *lua.LState) int {
			ms := float64(L.CheckNumber(1))
			p := loop.Go(func(ctx context.Context) (any, error) {
				if ms <= 0 {
					return nil, nil
				}
				timer := time.NewTimer(time.Duration(ms * float64(time.Millisecond)))
				defer timer.Stop()
				select {
				case <-timer.C:
					return nil, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}, nil)
			L.Push(p.UserData(L))
			return 1
		}))

		// Stopwatch
		L.SetField(mod, "stopwatch", L.NewFunction(func(L *lua.LState) int {
			now := time.Now()
			ud := L.NewUserData()
			ud.Value = &stopwatch{start: now, lap: now}
			L.SetMetatable(ud, L.GetTypeMetatable(stopwatchTypeName))
			L.Push(ud)
			return 1
		}))

		// Event-loop coupled timers
		L.SetField(mod, "after", L.NewFunction(makeAfter(loop, mgr)))
		L.SetField(mod, "every", L.NewFunction(makeEvery(loop, mgr)))

		// OS timer resolution
		L.SetField(mod, "set_high_resolution", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LBool(mgr.SetHighResolution(L.CheckBool(1))))
			return 1
		}))
		L.SetField(mod, "is_high_resolution", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LBool(mgr.IsHighResolution()))
			return 1
		}))

		L.Push(mod)
		return 1
	}
}

func makeAfter(loop *eventloop.Loop, mgr *Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		ms := float64(L.CheckNumber(1))
		fn := L.CheckFunction(2)

		dur := time.Duration(ms * float64(time.Millisecond))
		if dur < 0 {
			dur = 0
		}

		ctx, cancel := context.WithCancel(loop.Context())
		h := &timerHandle{
			mgr:    mgr,
			loop:   loop,
			kind:   "after",
			cancel: cancel,
		}
		h.active.Store(true)
		if !mgr.addTimer(h) {
			cancel()
			h.active.Store(false)
			return pushTimerUD(L, h)
		}
		loop.AddPending(1)

		go func() {
			timer := time.NewTimer(dur)
			defer timer.Stop()
			select {
			case <-timer.C:
				loop.Post(func(L *lua.LState) {
					if !h.active.Load() {
						return
					}
					h.deactivate()
					_ = loop.Spawn(fn)
				})
			case <-ctx.Done():
				loop.Post(func(L *lua.LState) {
					h.deactivate()
				})
			}
		}()

		return pushTimerUD(L, h)
	}
}

func makeEvery(loop *eventloop.Loop, mgr *Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		ms := float64(L.CheckNumber(1))
		fn := L.CheckFunction(2)

		dur := time.Duration(ms * float64(time.Millisecond))
		if dur < time.Millisecond {
			dur = time.Millisecond
		}

		ctx, cancel := context.WithCancel(loop.Context())
		h := &timerHandle{
			mgr:    mgr,
			loop:   loop,
			kind:   "every",
			cancel: cancel,
		}
		h.active.Store(true)
		if !mgr.addTimer(h) {
			cancel()
			h.active.Store(false)
			return pushTimerUD(L, h)
		}
		loop.AddPending(1)

		go func() {
			ticker := time.NewTicker(dur)
			defer ticker.Stop()
			last := time.Now()
			var tick int64
			for {
				select {
				case now := <-ticker.C:
					dt := now.Sub(last).Seconds()
					last = now
					tick++
					curTick := tick
					loop.Post(func(L *lua.LState) {
						if !h.active.Load() {
							return
						}
						_ = loop.Spawn(fn, lua.LNumber(dt), lua.LNumber(curTick))
					})
				case <-ctx.Done():
					loop.Post(func(L *lua.LState) {
						h.deactivate()
					})
					return
				}
			}
		}()

		return pushTimerUD(L, h)
	}
}

func pushTimerUD(L *lua.LState, h *timerHandle) int {
	ud := L.NewUserData()
	ud.Value = h
	L.SetMetatable(ud, L.GetTypeMetatable(timerTypeName))
	L.Push(ud)
	return 1
}

func checkStopwatch(L *lua.LState, idx int) *stopwatch {
	ud := L.CheckUserData(idx)
	if sw, ok := ud.Value.(*stopwatch); ok {
		return sw
	}
	L.ArgError(idx, "stopwatch expected")
	return nil
}

func registerStopwatchMT(L *lua.LState) {
	mt := L.NewTypeMetatable(stopwatchTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		sw := checkStopwatch(L, 1)
		L.Push(lua.LString(fmt.Sprintf("stopwatch (%.3f ms)", float64(time.Since(sw.start).Nanoseconds())/1e6)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"elapsed_ns": func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Since(checkStopwatch(L, 1).start).Nanoseconds()))
			return 1
		},
		"elapsed_ms": func(L *lua.LState) int {
			L.Push(lua.LNumber(float64(time.Since(checkStopwatch(L, 1).start).Nanoseconds()) / 1e6))
			return 1
		},
		"elapsed_sec": func(L *lua.LState) int {
			L.Push(lua.LNumber(time.Since(checkStopwatch(L, 1).start).Seconds()))
			return 1
		},
		"lap": func(L *lua.LState) int {
			sw := checkStopwatch(L, 1)
			now := time.Now()
			dt := now.Sub(sw.lap).Seconds()
			sw.lap = now
			L.Push(lua.LNumber(dt))
			return 1
		},
		"reset": func(L *lua.LState) int {
			sw := checkStopwatch(L, 1)
			now := time.Now()
			sw.start = now
			sw.lap = now
			return 0
		},
	})
	mt.RawSetString("__index", index)
}

func checkTimer(L *lua.LState, idx int) *timerHandle {
	ud := L.CheckUserData(idx)
	if h, ok := ud.Value.(*timerHandle); ok {
		return h
	}
	L.ArgError(idx, "timer expected")
	return nil
}

func registerTimerMT(L *lua.LState) {
	mt := L.NewTypeMetatable(timerTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		h := checkTimer(L, 1)
		state := "inactive"
		if h.active.Load() {
			state = "active"
		}
		L.Push(lua.LString(fmt.Sprintf("timer (%s, %s)", h.kind, state)))
		return 1
	}))

	stopFn := func(L *lua.LState) int {
		checkTimer(L, 1).stop()
		return 0
	}
	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"cancel": stopFn,
		"stop":   stopFn,
		"active": func(L *lua.LState) int {
			L.Push(lua.LBool(checkTimer(L, 1).active.Load()))
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
