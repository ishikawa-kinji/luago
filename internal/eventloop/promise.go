package eventloop

import lua "github.com/yuin/gopher-lua"

// PromiseTypeName is the Lua userdata type metatable name for promises.
const PromiseTypeName = "luago.promise"

// PromiseState represents the lifecycle state of a Promise.
type PromiseState int

const (
	PromisePending PromiseState = iota
	PromiseFulfilled
	PromiseRejected
)

// String returns the human-readable Lua state name for s.
func (s PromiseState) String() string {
	switch s {
	case PromisePending:
		return "pending"
	case PromiseFulfilled:
		return "fulfilled"
	case PromiseRejected:
		return "rejected"
	default:
		return "unknown"
	}
}

// Promise represents an asynchronous single-assignment result owned by a Loop.
// All Promise methods must only be called on the Loop's main Lua thread.
type Promise struct {
	loop    *Loop
	state   PromiseState
	values  []lua.LValue
	errVal  lua.LValue
	waiters []func(*Promise)
	ud      *lua.LUserData
}

func registerPromiseMetatable(L *lua.LState) {
	mt := L.NewTypeMetatable(PromiseTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		p, ok := AsPromise(L.Get(1))
		if !ok {
			L.ArgError(1, "promise expected")
		}
		L.Push(lua.LString("promise (" + p.State().String() + ")"))
		return 1
	}))

	index := L.NewTable()
	index.RawSetString("status", L.NewFunction(func(L *lua.LState) int {
		p, ok := AsPromise(L.Get(1))
		if !ok {
			L.ArgError(1, "promise expected")
		}
		L.Push(lua.LString(p.State().String()))
		return 1
	}))
	mt.RawSetString("__index", index)
}

// NewPromise creates a new pending Promise attached to this Loop.
func (l *Loop) NewPromise() *Promise {
	return &Promise{
		loop:  l,
		state: PromisePending,
	}
}

// NewResolvedPromise creates a Promise already fulfilled with vals.
func (l *Loop) NewResolvedPromise(vals ...lua.LValue) *Promise {
	p := l.NewPromise()
	p.state = PromiseFulfilled
	if len(vals) > 0 {
		p.values = make([]lua.LValue, len(vals))
		copy(p.values, vals)
	}
	return p
}

// NewRejectedPromise creates a Promise already rejected with errVal.
func (l *Loop) NewRejectedPromise(errVal lua.LValue) *Promise {
	p := l.NewPromise()
	p.state = PromiseRejected
	if errVal == nil {
		errVal = lua.LString("unknown error")
	}
	p.errVal = errVal
	return p
}

// Resolve fulfills a pending Promise with vals and notifies waiters via microtasks.
func (p *Promise) Resolve(vals ...lua.LValue) {
	if p.state != PromisePending {
		return
	}
	p.state = PromiseFulfilled
	if len(vals) > 0 {
		p.values = make([]lua.LValue, len(vals))
		copy(p.values, vals)
	}
	waiters := p.waiters
	p.waiters = nil
	for _, fn := range waiters {
		cb := fn
		p.loop.enqueueMicrotask(func() { cb(p) })
	}
}

// Reject rejects a pending Promise with errVal and notifies waiters via microtasks.
func (p *Promise) Reject(errVal lua.LValue) {
	if p.state != PromisePending {
		return
	}
	p.state = PromiseRejected
	if errVal == nil {
		errVal = lua.LString("unknown error")
	}
	p.errVal = errVal
	waiters := p.waiters
	p.waiters = nil
	for _, fn := range waiters {
		cb := fn
		p.loop.enqueueMicrotask(func() { cb(p) })
	}
}

// OnSettled registers fn to run as a microtask once the Promise settles.
// If the Promise is already settled, fn is scheduled on the next microtask turn.
func (p *Promise) OnSettled(fn func(*Promise)) {
	if p.state != PromisePending {
		p.loop.enqueueMicrotask(func() { fn(p) })
		return
	}
	p.waiters = append(p.waiters, fn)
}

// State returns the current state of the Promise.
func (p *Promise) State() PromiseState {
	return p.state
}

// Values returns the fulfillment values of the Promise.
func (p *Promise) Values() []lua.LValue {
	return p.values
}

// Err returns the rejection error value of the Promise.
func (p *Promise) Err() lua.LValue {
	return p.errVal
}

// UserData lazily creates and caches the Lua userdata wrapper for this Promise.
func (p *Promise) UserData(L *lua.LState) *lua.LUserData {
	if p.ud == nil {
		ud := L.NewUserData()
		ud.Value = p
		L.SetMetatable(ud, L.GetTypeMetatable(PromiseTypeName))
		p.ud = ud
	}
	return p.ud
}

// AsPromise extracts a *Promise from a Lua value if it is a promise userdata.
func AsPromise(lv lua.LValue) (*Promise, bool) {
	ud, ok := lv.(*lua.LUserData)
	if !ok {
		return nil, false
	}
	p, ok := ud.Value.(*Promise)
	return p, ok
}
