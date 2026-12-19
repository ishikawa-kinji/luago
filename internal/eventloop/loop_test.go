package eventloop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"
)

func TestLoopGoConcurrentOutOfOrder(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	loop := New(L)
	defer loop.Close()

	const n = 25
	promises := make([]*Promise, n)
	for i := 0; i < n; i++ {
		idx := i
		delay := time.Duration((n-idx)%7) * 5 * time.Millisecond
		promises[idx] = loop.Go(
			func(ctx context.Context) (any, error) {
				time.Sleep(delay)
				return idx * 2, nil
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LNumber(res.(int))}, nil
			},
		)
	}

	if err := loop.Run(); err != nil {
		t.Fatalf("loop.Run failed: %v", err)
	}

	for i, p := range promises {
		if p.State() != PromiseFulfilled {
			t.Fatalf("promise %d state = %v, want fulfilled", i, p.State())
		}
		vals := p.Values()
		if len(vals) != 1 || vals[0] != lua.LNumber(i*2) {
			t.Fatalf("promise %d values = %v, want [%d]", i, vals, i*2)
		}
	}
}

func TestLoopGoPanicRecovery(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	loop := New(L)
	defer loop.Close()

	p := loop.Go(func(ctx context.Context) (any, error) {
		panic("worker exploded")
	}, nil)

	if err := loop.Run(); err != nil {
		t.Fatalf("loop.Run failed: %v", err)
	}

	if p.State() != PromiseRejected {
		t.Fatalf("expected rejected, got %v", p.State())
	}
	msg := p.Err().String()
	if !strings.Contains(msg, "worker exploded") {
		t.Fatalf("expected panic message in error, got %q", msg)
	}
}

func TestLoopStepNonBlockingTick(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	loop := New(L)
	defer loop.Close()

	fn, err := L.LoadString(`
		ticks = 0
		for i = 1, 3 do
			ticks = ticks + 1
			coroutine.yield()
		end
		return "done"
	`)
	if err != nil {
		t.Fatalf("loadstring failed: %v", err)
	}

	p := loop.Spawn(fn)

	steps := 0
	for p.State() == PromisePending {
		if !loop.Step() {
			t.Fatalf("expected Step() to execute work on step %d", steps)
		}
		steps++
		if steps > 10 {
			t.Fatalf("task did not finish within 10 steps")
		}
	}

	if p.State() != PromiseFulfilled {
		t.Fatalf("expected fulfilled, got %v (%v)", p.State(), p.Err())
	}
	if got := L.GetGlobal("ticks"); got != lua.LNumber(3) {
		t.Fatalf("ticks = %v, want 3", got)
	}
	if len(p.Values()) != 1 || p.Values()[0] != lua.LString("done") {
		t.Fatalf("result = %v, want [done]", p.Values())
	}
	if loop.Step() {
		t.Fatalf("expected idle loop Step() to return false")
	}
}

func TestLoopCloseCancelsRun(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	loop := New(L)

	started := make(chan struct{})
	loop.Go(func(ctx context.Context) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}, nil)

	<-started
	go func() {
		time.Sleep(20 * time.Millisecond)
		loop.Close()
	}()

	err := loop.Run()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestIsTaskThread(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	loop := New(L)
	defer loop.Close()

	if loop.IsTaskThread(L) {
		t.Fatal("expected IsTaskThread(main) == false")
	}

	var insideResult bool
	var taskThread *lua.LState
	L.SetGlobal("check_task", L.NewFunction(func(L *lua.LState) int {
		taskThread = L
		insideResult = loop.IsTaskThread(L)
		return 0
	}))

	fn, err := L.LoadString(`
		check_task()
		coroutine.yield()
		return "done"
	`)
	if err != nil {
		t.Fatalf("loadstring failed: %v", err)
	}

	p := loop.Spawn(fn)
	if !loop.Step() {
		t.Fatal("expected first Step to run task")
	}
	if !insideResult {
		t.Fatal("expected IsTaskThread == true inside spawned task")
	}
	if !loop.IsTaskThread(taskThread) {
		t.Fatal("expected yielded task thread to remain active")
	}
	if !loop.Step() {
		t.Fatal("expected second Step to finish task")
	}
	if p.State() != PromiseFulfilled {
		t.Fatalf("expected fulfilled, got %v", p.State())
	}
	if loop.IsTaskThread(taskThread) {
		t.Fatal("expected completed task thread to be removed from activeTasks")
	}
}
