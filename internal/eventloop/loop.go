package eventloop

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	lua "github.com/yuin/gopher-lua"
)

// Loop coordinates a single-threaded gopher-lua LState with background Go
// goroutines. Goroutines never touch Lua directly; they post callbacks via
// Post, which are executed strictly on the main Lua thread inside Step/Run.
type Loop struct {
	main      *lua.LState
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once

	mu         sync.Mutex
	inbox      []func(*lua.LState)
	wakeup     chan struct{}
	pendingOps atomic.Int64

	microtasks    []func()
	activeTasks   map[*lua.LState]struct{}
	awaitSentinel *lua.LUserData
	yieldSentinel *lua.LUserData
}

// New initializes a Loop bound to the given main Lua state and registers the
// Promise metatable on L.
func New(L *lua.LState) *Loop {
	ctx, cancel := context.WithCancel(context.Background())
	l := &Loop{
		main:          L,
		ctx:           ctx,
		cancel:        cancel,
		wakeup:        make(chan struct{}, 1),
		activeTasks:   make(map[*lua.LState]struct{}),
		awaitSentinel: L.NewUserData(),
		yieldSentinel: L.NewUserData(),
	}
	registerPromiseMetatable(L)
	return l
}

// Close cancels the loop context and unblocks any waiting Run call.
func (l *Loop) Close() {
	l.closeOnce.Do(func() {
		l.cancel()
	})
}

// Context returns the lifecycle context of the loop.
func (l *Loop) Context() context.Context {
	return l.ctx
}

// MainState returns the main Lua state owned by the loop.
func (l *Loop) MainState() *lua.LState {
	return l.main
}

// IsMainThread reports whether L is the loop's main Lua thread.
func (l *Loop) IsMainThread(L *lua.LState) bool {
	return L == l.main
}

// IsTaskThread reports whether L is an active coroutine thread spawned by this loop.
func (l *Loop) IsTaskThread(L *lua.LState) bool {
	_, ok := l.activeTasks[L]
	return ok
}

// AwaitSentinel returns the unique userdata marker yielded when awaiting a promise.
func (l *Loop) AwaitSentinel() lua.LValue {
	return l.awaitSentinel
}

// YieldSentinel returns the unique userdata marker yielded by async.yield.
func (l *Loop) YieldSentinel() lua.LValue {
	return l.yieldSentinel
}

// Post safely enqueues fn from any goroutine to run on the main Lua thread.
func (l *Loop) Post(fn func(*lua.LState)) {
	l.mu.Lock()
	l.inbox = append(l.inbox, fn)
	l.mu.Unlock()

	select {
	case l.wakeup <- struct{}{}:
	default:
	}
}

// Go runs work in a background goroutine without touching Lua. When work
// finishes, toLua converts its result on the main Lua thread and settles the
// returned Promise. Panics in work are recovered and turned into rejections.
func (l *Loop) Go(
	work func(ctx context.Context) (any, error),
	toLua func(L *lua.LState, res any) ([]lua.LValue, error),
) *Promise {
	p := l.NewPromise()
	l.pendingOps.Add(1)

	go func() {
		var (
			res any
			err error
		)
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("async worker panic: %v", r)
				}
			}()
			res, err = work(l.ctx)
		}()

		l.Post(func(L *lua.LState) {
			defer l.pendingOps.Add(-1)
			if err != nil {
				p.Reject(lua.LString(err.Error()))
				return
			}
			if toLua == nil {
				p.Resolve()
				return
			}
			vals, convErr := toLua(L, res)
			if convErr != nil {
				p.Reject(lua.LString(convErr.Error()))
				return
			}
			p.Resolve(vals...)
		})
	}()

	return p
}

// Spawn schedules fn to execute in a new Lua coroutine on the next microtask turn.
func (l *Loop) Spawn(fn *lua.LFunction, args ...lua.LValue) *Promise {
	p := l.NewPromise()
	th, cancel := l.main.NewThread()
	l.activeTasks[th] = struct{}{}
	var initialArgs []lua.LValue
	if len(args) > 0 {
		initialArgs = make([]lua.LValue, len(args))
		copy(initialArgs, args)
	}
	l.enqueueMicrotask(func() {
		l.driveTask(th, cancel, fn, initialArgs, p)
	})
	return p
}

func (l *Loop) driveTask(
	th *lua.LState,
	cancel context.CancelFunc,
	initialFn *lua.LFunction,
	resumeArgs []lua.LValue,
	p *Promise,
) {
	st, err, vals := l.main.Resume(th, initialFn, resumeArgs...)
	switch st {
	case lua.ResumeOK:
		delete(l.activeTasks, th)
		if cancel != nil {
			cancel()
		}
		p.Resolve(vals...)

	case lua.ResumeError:
		delete(l.activeTasks, th)
		if cancel != nil {
			cancel()
		}
		var errObj lua.LValue
		if apiErr, ok := err.(*lua.ApiError); ok && apiErr.Object != nil {
			errObj = apiErr.Object
		} else {
			errObj = lua.LString(err.Error())
		}
		p.Reject(errObj)

	case lua.ResumeYield:
		if len(vals) >= 2 && vals[0] == l.awaitSentinel {
			awaited, ok := AsPromise(vals[1])
			if !ok {
				l.enqueueMicrotask(func() {
					l.driveTask(th, cancel, nil, []lua.LValue{lua.LFalse, lua.LString("invalid awaited value")}, p)
				})
				return
			}
			awaited.OnSettled(func(sp *Promise) {
				if sp.State() == PromiseFulfilled {
					nextArgs := make([]lua.LValue, 0, 1+len(sp.Values()))
					nextArgs = append(nextArgs, lua.LTrue)
					nextArgs = append(nextArgs, sp.Values()...)
					l.driveTask(th, cancel, nil, nextArgs, p)
					return
				}
				l.driveTask(th, cancel, nil, []lua.LValue{lua.LFalse, sp.Err()}, p)
			})
			return
		}
		l.enqueueMicrotask(func() {
			l.driveTask(th, cancel, nil, nil, p)
		})
	}
}

func (l *Loop) enqueueMicrotask(fn func()) {
	l.microtasks = append(l.microtasks, fn)
}

func (l *Loop) hasInbox() bool {
	l.mu.Lock()
	has := len(l.inbox) > 0
	l.mu.Unlock()
	return has
}

// HasPending reports whether there are pending goroutine ops, inbox items, or microtasks.
func (l *Loop) HasPending() bool {
	return l.pendingOps.Load() > 0 || len(l.microtasks) > 0 || l.hasInbox()
}

// AddPending adjusts the count of active external async operations (such as timers/intervals).
func (l *Loop) AddPending(delta int64) {
	l.pendingOps.Add(delta)
	if delta < 0 {
		select {
		case l.wakeup <- struct{}{}:
		default:
		}
	}
}

// Step performs a single non-blocking tick: it drains all currently queued
// inbox callbacks and executes one generation of microtasks.
// It returns true if any work was executed.
func (l *Loop) Step() bool {
	l.mu.Lock()
	inbox := l.inbox
	l.inbox = nil
	l.mu.Unlock()

	didWork := len(inbox) > 0
	for _, fn := range inbox {
		fn(l.main)
	}

	batch := l.microtasks
	l.microtasks = nil
	if len(batch) > 0 {
		didWork = true
		for _, fn := range batch {
			fn()
		}
	}

	return didWork
}

// Run pumps the event loop until no pending operations, inbox callbacks, or
// microtasks remain, or until the loop context is canceled.
func (l *Loop) Run() error {
	for l.HasPending() {
		if l.Step() {
			continue
		}
		select {
		case <-l.wakeup:
		case <-l.ctx.Done():
			return l.ctx.Err()
		}
	}
	return nil
}
