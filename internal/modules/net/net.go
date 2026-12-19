package net

import (
	"context"
	"io"
	stdnet "net"
	"strconv"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

const (
	tcpListenerTypeName = "luago.tcp_listener"
	tcpConnTypeName     = "luago.tcp_conn"
	udpSocketTypeName   = "luago.udp_socket"
)

// Loader returns the Lua module loader for `require("net")`.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		registerTCPListenerMT(L, loop)
		registerTCPConnMT(L, loop)
		registerUDPSocketMT(L, loop)

		mod := L.NewTable()
		L.SetField(mod, "tcp_connect", L.NewFunction(makeTCPConnect(loop)))
		L.SetField(mod, "tcp_listen", L.NewFunction(netTCPListen))
		L.SetField(mod, "udp_bind", L.NewFunction(netUDPBind))
		L.SetField(mod, "udp_connect", L.NewFunction(netUDPConnect))
		L.SetField(mod, "split_host_port", L.NewFunction(netSplitHostPort))
		L.SetField(mod, "join_host_port", L.NewFunction(netJoinHostPort))
		L.SetField(mod, "resolve_host", L.NewFunction(makeResolveHost(loop)))

		L.Push(mod)
		return 1
	}
}

func pushErr(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func parseTimeout(L *lua.LState, idx int) time.Duration {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return 0
	}
	opts := L.CheckTable(idx)
	if v := opts.RawGetString("timeout_ms"); v != lua.LNil {
		if num, ok := v.(lua.LNumber); ok && num > 0 {
			return time.Duration(float64(num) * float64(time.Millisecond))
		}
	}
	return 0
}

func writeAll(w io.Writer, data []byte) (int, error) {
	total := 0
	for total < len(data) {
		n, err := w.Write(data[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func netSplitHostPort(L *lua.LState) int {
	host, port, err := stdnet.SplitHostPort(L.CheckString(1))
	if err != nil {
		return pushErr(L, err)
	}
	L.Push(lua.LString(host))
	L.Push(lua.LString(port))
	return 2
}

func netJoinHostPort(L *lua.LState) int {
	host := L.CheckString(1)
	var port string
	switch v := L.CheckAny(2).(type) {
	case lua.LNumber:
		port = strconv.Itoa(int(v))
	case lua.LString:
		port = string(v)
	default:
		L.ArgError(2, "string or number expected")
	}
	L.Push(lua.LString(stdnet.JoinHostPort(host, port)))
	return 1
}

func makeResolveHost(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		host := L.CheckString(1)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return stdnet.DefaultResolver.LookupHost(ctx, host)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				addrs := res.([]string)
				tbl := L.CreateTable(len(addrs), 0)
				for i, a := range addrs {
					tbl.RawSetInt(i+1, lua.LString(a))
				}
				return []lua.LValue{tbl}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}
