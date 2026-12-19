package net

import (
	"context"
	"errors"
	"fmt"
	stdnet "net"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
	"luago/internal/modules/buffer"
)

const defaultUDPReadSize = 65535

type udpSocketHandle struct {
	conn      *stdnet.UDPConn
	connected bool
	readMu    sync.Mutex
	writeMu   sync.Mutex
	closeOnce sync.Once
	closeErr  error
}

func (h *udpSocketHandle) close() error {
	h.closeOnce.Do(func() {
		h.closeErr = h.conn.Close()
	})
	return h.closeErr
}

type udpPacket struct {
	data []byte
	addr string
}

func wrapUDPSocket(L *lua.LState, conn *stdnet.UDPConn, connected bool) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = &udpSocketHandle{
		conn:      conn,
		connected: connected,
	}
	L.SetMetatable(ud, L.GetTypeMetatable(udpSocketTypeName))
	return ud
}

func checkUDPSocket(L *lua.LState, idx int) *udpSocketHandle {
	ud := L.CheckUserData(idx)
	if h, ok := ud.Value.(*udpSocketHandle); ok {
		return h
	}
	L.ArgError(idx, "udp_socket expected")
	return nil
}

func netUDPBind(L *lua.LState) int {
	addr := L.CheckString(1)
	pc, err := stdnet.ListenPacket("udp", addr)
	if err != nil {
		return pushErr(L, err)
	}
	udpConn, ok := pc.(*stdnet.UDPConn)
	if !ok {
		pc.Close()
		L.Push(lua.LNil)
		L.Push(lua.LString("unexpected non-UDP socket"))
		return 2
	}
	L.Push(wrapUDPSocket(L, udpConn, false))
	return 1
}

func netUDPConnect(L *lua.LState) int {
	addr := L.CheckString(1)
	raddr, err := stdnet.ResolveUDPAddr("udp", addr)
	if err != nil {
		return pushErr(L, err)
	}
	udpConn, err := stdnet.DialUDP("udp", nil, raddr)
	if err != nil {
		return pushErr(L, err)
	}
	L.Push(wrapUDPSocket(L, udpConn, true))
	return 1
}

func registerUDPSocketMT(L *lua.LState, loop *eventloop.Loop) {
	mt := L.NewTypeMetatable(udpSocketTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		h := checkUDPSocket(L, 1)
		if h.connected {
			L.Push(lua.LString(fmt.Sprintf("udp_socket (%s -> %s)", h.conn.LocalAddr(), h.conn.RemoteAddr())))
		} else {
			L.Push(lua.LString(fmt.Sprintf("udp_socket (%s)", h.conn.LocalAddr())))
		}
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"local_addr": func(L *lua.LState) int {
			L.Push(lua.LString(checkUDPSocket(L, 1).conn.LocalAddr().String()))
			return 1
		},
		"remote_addr": func(L *lua.LState) int {
			h := checkUDPSocket(L, 1)
			if !h.connected || h.conn.RemoteAddr() == nil {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LString(h.conn.RemoteAddr().String()))
			return 1
		},
		"send_to": func(L *lua.LState) int {
			h := checkUDPSocket(L, 1)
			raw, ok := buffer.AsBytes(L.CheckAny(2))
			if !ok {
				L.ArgError(2, "string or buffer expected")
			}
			data := make([]byte, len(raw))
			copy(data, raw)
			addr := L.CheckString(3)
			timeout := parseTimeout(L, 4)

			p := loop.Go(
				func(ctx context.Context) (any, error) {
					raddr, err := stdnet.ResolveUDPAddr("udp", addr)
					if err != nil {
						return nil, err
					}
					h.writeMu.Lock()
					defer h.writeMu.Unlock()
					if timeout > 0 {
						_ = h.conn.SetWriteDeadline(time.Now().Add(timeout))
						defer h.conn.SetWriteDeadline(time.Time{})
					}
					return h.conn.WriteToUDP(data, raddr)
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{lua.LNumber(res.(int))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"send": func(L *lua.LState) int {
			h := checkUDPSocket(L, 1)
			if !h.connected {
				L.RaiseError("udp_socket:send requires a connected UDP socket (use send_to)")
			}
			raw, ok := buffer.AsBytes(L.CheckAny(2))
			if !ok {
				L.ArgError(2, "string or buffer expected")
			}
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
					return h.conn.Write(data)
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{lua.LNumber(res.(int))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"recv_from": func(L *lua.LState) int {
			h := checkUDPSocket(L, 1)
			maxBytes := L.OptInt(2, defaultUDPReadSize)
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
					n, raddr, err := h.conn.ReadFromUDP(buf)
					if err != nil {
						return nil, err
					}
					addrStr := ""
					if raddr != nil {
						addrStr = raddr.String()
					}
					return udpPacket{data: buf[:n], addr: addrStr}, nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					pkt := res.(udpPacket)
					return []lua.LValue{lua.LString(string(pkt.data)), lua.LString(pkt.addr)}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"recv": func(L *lua.LState) int {
			h := checkUDPSocket(L, 1)
			if !h.connected {
				return pushErr(L, errors.New("udp_socket:recv requires a connected UDP socket (use recv_from)"))
			}
			maxBytes := L.OptInt(2, defaultUDPReadSize)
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
					n, err := h.conn.Read(buf)
					if err != nil {
						return nil, err
					}
					return buf[:n], nil
				},
				func(L *lua.LState, res any) ([]lua.LValue, error) {
					return []lua.LValue{lua.LString(string(res.([]byte)))}, nil
				},
			)
			L.Push(p.UserData(L))
			return 1
		},
		"close": func(L *lua.LState) int {
			if err := checkUDPSocket(L, 1).close(); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
