package net

import (
	"bufio"
	"context"
	"fmt"
	"io"
	stdnet "net"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
	"luago/internal/modules/buffer"
)

const defaultTCPReadSize = 4096

// --- TCP Listener ---

type tcpListenerHandle struct {
	ln        *stdnet.TCPListener
	closeOnce sync.Once
	closeErr  error
}

func (h *tcpListenerHandle) close() error {
	h.closeOnce.Do(func() {
		h.closeErr = h.ln.Close()
	})
	return h.closeErr
}

func netTCPListen(L *lua.LState) int {
	addr := L.CheckString(1)
	rawLn, err := stdnet.Listen("tcp", addr)
	if err != nil {
		return pushErr(L, err)
	}
	tcpLn, ok := rawLn.(*stdnet.TCPListener)
	if !ok {
		rawLn.Close()
		L.Push(lua.LNil)
		L.Push(lua.LString("unexpected non-TCP listener"))
		return 2
	}

	ud := L.NewUserData()
	ud.Value = &tcpListenerHandle{ln: tcpLn}
	L.SetMetatable(ud, L.GetTypeMetatable(tcpListenerTypeName))
	L.Push(ud)
	return 1
}

func checkTCPListener(L *lua.LState, idx int) *tcpListenerHandle {
	ud := L.CheckUserData(idx)
	if h, ok := ud.Value.(*tcpListenerHandle); ok {
		return h
	}
	L.ArgError(idx, "tcp_listener expected")
	return nil
}

func registerTCPListenerMT(L *lua.LState, loop *eventloop.Loop) {
	mt := L.NewTypeMetatable(tcpListenerTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		h := checkTCPListener(L, 1)
		L.Push(lua.LString(fmt.Sprintf("tcp_listener (%s)", h.ln.Addr().String())))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"addr": func(L *lua.LState) int {
			L.Push(lua.LString(checkTCPListener(L, 1).ln.Addr().String()))
			return 1
		},
		"accept": func(L *lua.LState) int {
			h := checkTCPListener(L, 1)
			timeout := parseTimeout(L, 2)
			p := loop.Go(
				func(ctx context.Context) (any, error) {
					if timeout > 0 {
						_ = h.ln.SetDeadline(time.Now().Add(timeout))
						defer h.ln.SetDeadline(time.Time{})
					}
					stop := context.AfterFunc(ctx, func() {
						_ = h.ln.SetDeadline(time.Now())
					})
					defer stop()

					conn, err := h.ln.Accept()
					if err != nil {
						return nil, err
					}
					return conn, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{wrapTCPConn(L, res.(stdnet.Conn))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"close": func(L *lua.LState) int {
			if err := checkTCPListener(L, 1).close(); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
	})
	mt.RawSetString("__index", index)
}

// --- TCP Connection ---

type tcpConnHandle struct {
	conn      stdnet.Conn
	readMu    sync.Mutex
	reader    *bufio.Reader
	writeMu   sync.Mutex
	closeOnce sync.Once
	closeErr  error
}

func (h *tcpConnHandle) close() error {
	h.closeOnce.Do(func() {
		h.closeErr = h.conn.Close()
	})
	return h.closeErr
}

func wrapTCPConn(L *lua.LState, conn stdnet.Conn) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = &tcpConnHandle{
		conn:   conn,
		reader: bufio.NewReader(conn),
	}
	L.SetMetatable(ud, L.GetTypeMetatable(tcpConnTypeName))
	return ud
}

func checkTCPConn(L *lua.LState, idx int) *tcpConnHandle {
	ud := L.CheckUserData(idx)
	if h, ok := ud.Value.(*tcpConnHandle); ok {
		return h
	}
	L.ArgError(idx, "tcp_conn expected")
	return nil
}

func makeTCPConnect(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		addr := L.CheckString(1)
		timeout := parseTimeout(L, 2)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				dialer := stdnet.Dialer{Timeout: timeout}
				return dialer.DialContext(ctx, "tcp", addr)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{wrapTCPConn(L, res.(stdnet.Conn))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func registerTCPConnMT(L *lua.LState, loop *eventloop.Loop) {
	mt := L.NewTypeMetatable(tcpConnTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		h := checkTCPConn(L, 1)
		L.Push(lua.LString(fmt.Sprintf("tcp_conn (%s -> %s)", h.conn.LocalAddr(), h.conn.RemoteAddr())))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"local_addr": func(L *lua.LState) int {
			L.Push(lua.LString(checkTCPConn(L, 1).conn.LocalAddr().String()))
			return 1
		},
		"remote_addr": func(L *lua.LState) int {
			L.Push(lua.LString(checkTCPConn(L, 1).conn.RemoteAddr().String()))
			return 1
		},
		"read": func(L *lua.LState) int {
			h := checkTCPConn(L, 1)
			maxBytes := L.OptInt(2, defaultTCPReadSize)
			if maxBytes <= 0 {
				L.ArgError(2, "max_bytes must be positive")
			}
			timeout := parseTimeout(L, 3)

			p := loop.Go(
				func(ctx context.Context) (any, error) {
					h.readMu.Lock()
					defer h.readMu.Unlock()
					if timeout > 0 {
						_ = h.conn.SetReadDeadline(time.Now().Add(timeout))
						defer h.conn.SetReadDeadline(time.Time{})
					}
					stop := context.AfterFunc(ctx, func() {
						_ = h.conn.SetReadDeadline(time.Now())
					})
					defer stop()

					buf := make([]byte, maxBytes)
					n, err := h.reader.Read(buf)
					if n > 0 {
						return buf[:n], nil
					}
					if err == io.EOF {
						return nil, nil
					}
					return nil, err
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					if res == nil {
						return []lua.LValue{lua.LNil}, nil
					}
					return []lua.LValue{lua.LString(string(res.([]byte)))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"read_exact": func(L *lua.LState) int {
			h := checkTCPConn(L, 1)
			n := L.CheckInt(2)
			if n < 0 {
				L.ArgError(2, "length must be non-negative")
			}
			timeout := parseTimeout(L, 3)

			p := loop.Go(
				func(ctx context.Context) (any, error) {
					if n == 0 {
						return []byte{}, nil
					}
					h.readMu.Lock()
					defer h.readMu.Unlock()
					if timeout > 0 {
						_ = h.conn.SetReadDeadline(time.Now().Add(timeout))
						defer h.conn.SetReadDeadline(time.Time{})
					}
					stop := context.AfterFunc(ctx, func() {
						_ = h.conn.SetReadDeadline(time.Now())
					})
					defer stop()

					buf := make([]byte, n)
					_, err := io.ReadFull(h.reader, buf)
					if err != nil {
						return nil, err
					}
					return buf, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{lua.LString(string(res.([]byte)))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"read_line": func(L *lua.LState) int {
			h := checkTCPConn(L, 1)
			timeout := parseTimeout(L, 2)

			p := loop.Go(
				func(ctx context.Context) (any, error) {
					h.readMu.Lock()
					defer h.readMu.Unlock()
					if timeout > 0 {
						_ = h.conn.SetReadDeadline(time.Now().Add(timeout))
						defer h.conn.SetReadDeadline(time.Time{})
					}
					stop := context.AfterFunc(ctx, func() {
						_ = h.conn.SetReadDeadline(time.Now())
					})
					defer stop()

					line, err := h.reader.ReadString('\n')
					if len(line) > 0 {
						line = strings.TrimSuffix(line, "\n")
						line = strings.TrimSuffix(line, "\r")
						return line, nil
					}
					if err == io.EOF {
						return nil, nil
					}
					return nil, err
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
		"write": func(L *lua.LState) int {
			h := checkTCPConn(L, 1)
			raw, ok := buffer.AsBytes(L.CheckAny(2))
			if !ok {
				L.ArgError(2, "string or buffer expected")
			}
			// Snapshot bytes so the caller can mutate a Buffer immediately after write().
			data := make([]byte, len(raw))
			copy(data, raw)
			timeout := parseTimeout(L, 3)

			p := loop.Go(
				func(ctx context.Context) (any, error) {
					h.writeMu.Lock()
					defer h.writeMu.Unlock()
					if timeout > 0 {
						_ = h.conn.SetWriteDeadline(time.Now().Add(timeout))
						defer h.conn.SetWriteDeadline(time.Time{})
					}
					stop := context.AfterFunc(ctx, func() {
						_ = h.conn.SetWriteDeadline(time.Now())
					})
					defer stop()

					return writeAll(h.conn, data)
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{lua.LNumber(res.(int))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"set_nodelay": func(L *lua.LState) int {
			h := checkTCPConn(L, 1)
			tc, ok := h.conn.(*stdnet.TCPConn)
			if !ok {
				L.Push(lua.LNil)
				L.Push(lua.LString("not a TCP connection"))
				return 2
			}
			if err := tc.SetNoDelay(L.CheckBool(2)); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
		"close_write": func(L *lua.LState) int {
			h := checkTCPConn(L, 1)
			tc, ok := h.conn.(*stdnet.TCPConn)
			if !ok {
				L.Push(lua.LNil)
				L.Push(lua.LString("not a TCP connection"))
				return 2
			}
			if err := tc.CloseWrite(); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
		"close": func(L *lua.LState) int {
			if err := checkTCPConn(L, 1).close(); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
