package async

import (
	"context"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

const awaitHelperSrc = `
local yield_fn = ...
local function unwrap(ok, ...)
	if not ok then
		error((...), 3)
	end
	return ...
end
return function(p)
	return unwrap(yield_fn(p))
end
`

// Loader returns a Lua module loader for the built-in `async` module bound to loop.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()

		awaitYield := L.NewFunction(makePAwait(loop))
		awaitFn, err := L.LoadString(awaitHelperSrc)
		if err != nil {
			L.RaiseError("failed to compile async.await helper: %v", err)
		}
		L.Push(awaitFn)
		L.Push(awaitYield)
		L.Call(1, 1)
		awaitWrapper := L.Get(-1)
		L.Pop(1)

		L.SetField(mod, "run", L.NewFunction(makeRun(loop)))
		L.SetField(mod, "spawn", L.NewFunction(makeSpawn(loop)))
		L.SetField(mod, "await", awaitWrapper)
		L.SetField(mod, "pawait", awaitYield)
		L.SetField(mod, "sleep", L.NewFunction(makeSleep(loop)))
		L.SetField(mod, "yield", L.NewFunction(makeYield(loop)))
		L.SetField(mod, "all", L.NewFunction(makeAll(loop)))
		L.SetField(mod, "race", L.NewFunction(makeRace(loop)))
		L.SetField(mod, "resolve", L.NewFunction(makeResolve(loop)))
		L.SetField(mod, "reject", L.NewFunction(makeReject(loop)))
		L.SetField(mod, "defer", L.NewFunction(makeDefer(loop)))

		L.Push(mod)
		return 1
	}
}

func collectArgs(L *lua.LState, start int) []lua.LValue {
	top := L.GetTop()
	if top < start {
		return nil
	}
	args := make([]lua.LValue, 0, top-start+1)
	for i := start; i <= top; i++ {
		args = append(args, L.Get(i))
	}
	return args
}

func makeRun(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		if !loop.IsMainThread(L) {
			L.RaiseError("async.run cannot be called from inside an async task")
		}
		fn := L.CheckFunction(1)
		args := collectArgs(L, 2)

		p := loop.Spawn(fn, args...)
		if err := loop.Run(); err != nil {
			L.RaiseError("async.run aborted: %v", err)
		}

		switch p.State() {
		case eventloop.PromiseFulfilled:
			vals := p.Values()
			for _, v := range vals {
				L.Push(v)
			}
			return len(vals)
		case eventloop.PromiseRejected:
			L.Error(p.Err(), 0)
			return 0
		default:
			L.RaiseError("async.run deadlock: task did not complete and no pending operations remain")
			return 0
		}
	}
}

func makeSpawn(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		fn := L.CheckFunction(1)
		args := collectArgs(L, 2)
		p := loop.Spawn(fn, args...)
		L.Push(p.UserData(L))
		return 1
	}
}

func makePAwait(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		v := lua.LValue(lua.LNil)
		if L.GetTop() >= 1 {
			v = L.Get(1)
		}

		p, ok := eventloop.AsPromise(v)
		if !ok {
			L.Push(lua.LTrue)
			L.Push(v)
			return 2
		}

		switch p.State() {
		case eventloop.PromiseFulfilled:
			L.Push(lua.LTrue)
			vals := p.Values()
			for _, val := range vals {
				L.Push(val)
			}
			return 1 + len(vals)
		case eventloop.PromiseRejected:
			L.Push(lua.LFalse)
			L.Push(p.Err())
			return 2
		default:
			if loop.IsMainThread(L) {
				L.RaiseError("async.await must be called inside an async task (use async.run)")
			}
			return L.Yield(loop.AwaitSentinel(), v)
		}
	}
}

func makeSleep(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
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
	}
}

func makeYield(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		if loop.IsMainThread(L) {
			L.RaiseError("async.yield must be called inside an async task (use async.run)")
		}
		return L.Yield(loop.YieldSentinel())
	}
}

func makeAll(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		tbl := L.CheckTable(1)
		n := tbl.Len()
		if n == 0 {
			L.Push(loop.NewResolvedPromise(L.NewTable()).UserData(L))
			return 1
		}

		agg := loop.NewPromise()
		results := make([]lua.LValue, n)
		remaining := n

		resolveIfDone := func() {
			if remaining == 0 && agg.State() == eventloop.PromisePending {
				resTbl := L.CreateTable(n, 0)
				for i, v := range results {
					resTbl.RawSetInt(i+1, v)
				}
				agg.Resolve(resTbl)
			}
		}

		for i := 0; i < n; i++ {
			idx := i
			item := tbl.RawGetInt(i + 1)
			if p, ok := eventloop.AsPromise(item); ok {
				p.OnSettled(func(sp *eventloop.Promise) {
					if agg.State() != eventloop.PromisePending {
						return
					}
					if sp.State() == eventloop.PromiseRejected {
						agg.Reject(sp.Err())
						return
					}
					vals := sp.Values()
					if len(vals) > 0 {
						results[idx] = vals[0]
					} else {
						results[idx] = lua.LNil
					}
					remaining--
					resolveIfDone()
				})
			} else {
				results[idx] = item
				remaining--
			}
		}

		resolveIfDone()
		L.Push(agg.UserData(L))
		return 1
	}
}

func makeRace(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		tbl := L.CheckTable(1)
		n := tbl.Len()
		if n == 0 {
			L.ArgError(1, "async.race requires at least one promise")
		}

		winner := loop.NewPromise()
		for i := 1; i <= n; i++ {
			item := tbl.RawGetInt(i)
			if p, ok := eventloop.AsPromise(item); ok {
				p.OnSettled(func(sp *eventloop.Promise) {
					if sp.State() == eventloop.PromiseFulfilled {
						winner.Resolve(sp.Values()...)
					} else {
						winner.Reject(sp.Err())
					}
				})
			} else {
				winner.Resolve(item)
			}
		}

		L.Push(winner.UserData(L))
		return 1
	}
}

func makeResolve(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		vals := collectArgs(L, 1)
		L.Push(loop.NewResolvedPromise(vals...).UserData(L))
		return 1
	}
}

func makeReject(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		errVal := L.CheckAny(1)
		L.Push(loop.NewRejectedPromise(errVal).UserData(L))
		return 1
	}
}

func makeDefer(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		p := loop.NewPromise()
		resolveFn := L.NewFunction(func(L *lua.LState) int {
			p.Resolve(collectArgs(L, 1)...)
			return 0
		})
		rejectFn := L.NewFunction(func(L *lua.LState) int {
			errVal := lua.LValue(lua.LString("rejected"))
			if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
				errVal = L.Get(1)
			}
			p.Reject(errVal)
			return 0
		})
		L.Push(p.UserData(L))
		L.Push(resolveFn)
		L.Push(rejectFn)
		return 3
	}
}
