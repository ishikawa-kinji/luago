package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	stdhttp "net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
	"luago/internal/modules/buffer"
	"luago/internal/modules/formats"
)

const serverMT = "luago.http.server"

type httpRespSnapshot struct {
	status     int
	headers    map[string]string
	body       []byte
	written    bool
	streamCh   chan []byte
	streamDone <-chan struct{}
	replyCh    chan httpRespSnapshot
}

type serverHandle struct {
	ln        net.Listener
	srv       *stdhttp.Server
	loop      *eventloop.Loop
	doneP     *eventloop.Promise
	closeOnce sync.Once
	closed    bool
}

func (s *serverHandle) close() error {
	var err error
	s.closeOnce.Do(func() {
		s.closed = true
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err = s.srv.Shutdown(ctx)
		if err != nil {
			_ = s.srv.Close()
		}
		_ = s.ln.Close()
	})
	return err
}

func checkServer(L *lua.LState) *serverHandle {
	ud := L.CheckUserData(1)
	h, ok := ud.Value.(*serverHandle)
	if !ok {
		L.ArgError(1, "http server expected")
	}
	return h
}

func registerServerMT(L *lua.LState) {
	mt := L.NewTypeMetatable(serverMT)
	methods := L.NewTable()
	L.SetField(methods, "addr", L.NewFunction(func(L *lua.LState) int {
		h := checkServer(L)
		L.Push(lua.LString(h.ln.Addr().String()))
		return 1
	}))
	L.SetField(methods, "url", L.NewFunction(func(L *lua.LState) int {
		h := checkServer(L)
		L.Push(lua.LString("http://" + h.ln.Addr().String()))
		return 1
	}))
	L.SetField(methods, "wait", L.NewFunction(func(L *lua.LState) int {
		h := checkServer(L)
		L.Push(h.doneP.UserData(L))
		return 1
	}))
	L.SetField(methods, "close", L.NewFunction(func(L *lua.LState) int {
		h := checkServer(L)
		_ = h.close()
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(mt, "__index", methods)
}

func newReqTable(L *lua.LState, method, reqPath, rawQuery string, query map[string][]string, headers map[string]string, body []byte, remoteAddr string) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("method", lua.LString(method))
	tbl.RawSetString("path", lua.LString(reqPath))
	tbl.RawSetString("raw_query", lua.LString(rawQuery))
	tbl.RawSetString("remote_addr", lua.LString(remoteAddr))
	tbl.RawSetString("body", lua.LString(string(body)))

	qTbl := L.CreateTable(0, len(query))
	for k, vals := range query {
		if len(vals) > 0 {
			qTbl.RawSetString(k, lua.LString(vals[0]))
		}
	}
	tbl.RawSetString("query", qTbl)

	hTbl := L.CreateTable(0, len(headers))
	for k, v := range headers {
		hTbl.RawSetString(k, lua.LString(v))
	}
	tbl.RawSetString("headers", hTbl)

	bodyCopy := body
	tbl.RawSetString("json", L.NewFunction(func(L *lua.LState) int {
		var v any
		if err := json.Unmarshal(bodyCopy, &v); err != nil {
			return pushError(L, err)
		}
		L.Push(formats.GoToLua(L, v))
		return 1
	}))
	return tbl
}

func newResTable(L *lua.LState, snap *httpRespSnapshot) *lua.LTable {
	tbl := L.NewTable()
	setHeader := func(k, v string) {
		snap.headers[k] = v
	}

	tbl.RawSetString("status", L.NewFunction(func(L *lua.LState) int {
		snap.status = L.CheckInt(2)
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("header", L.NewFunction(func(L *lua.LState) int {
		setHeader(L.CheckString(2), L.CheckString(3))
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("text", L.NewFunction(func(L *lua.LState) int {
		snap.body = []byte(L.CheckString(2))
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			snap.status = L.CheckInt(3)
		}
		if _, ok := snap.headers["Content-Type"]; !ok {
			setHeader("Content-Type", "text/plain; charset=utf-8")
		}
		snap.written = true
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("html", L.NewFunction(func(L *lua.LState) int {
		snap.body = []byte(L.CheckString(2))
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			snap.status = L.CheckInt(3)
		}
		setHeader("Content-Type", "text/html; charset=utf-8")
		snap.written = true
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("json", L.NewFunction(func(L *lua.LState) int {
		goVal, err := formats.LuaToGo(L.CheckAny(2))
		if err != nil {
			return pushError(L, err)
		}
		encoded, err := json.Marshal(goVal)
		if err != nil {
			return pushError(L, err)
		}
		snap.body = encoded
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			snap.status = L.CheckInt(3)
		}
		setHeader("Content-Type", "application/json; charset=utf-8")
		snap.written = true
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("bytes", L.NewFunction(func(L *lua.LState) int {
		data, ok := buffer.AsBytes(L.CheckAny(2))
		if !ok {
			L.ArgError(2, "string or buffer expected")
		}
		snap.body = data
		ct := L.OptString(3, "application/octet-stream")
		setHeader("Content-Type", ct)
		if L.GetTop() >= 4 && L.Get(4) != lua.LNil {
			snap.status = L.CheckInt(4)
		}
		snap.written = true
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("redirect", L.NewFunction(func(L *lua.LState) int {
		target := L.CheckString(2)
		code := L.OptInt(3, stdhttp.StatusFound)
		snap.status = code
		setHeader("Location", target)
		snap.body = nil
		snap.written = true
		L.Push(tbl)
		return 1
	}))
	tbl.RawSetString("file", L.NewFunction(func(L *lua.LState) int {
		diskPath := L.CheckString(2)
		data, err := os.ReadFile(diskPath)
		if err != nil {
			return pushError(L, err)
		}
		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(diskPath)))
		if ct == "" {
			ct = stdhttp.DetectContentType(data)
		}
		snap.body = data
		setHeader("Content-Type", ct)
		snap.written = true
		L.Push(lua.LTrue)
		return 1
	}))

	ensureStreaming := func() {
		if snap.streamCh != nil {
			return
		}
		snap.streamCh = make(chan []byte, 64)
		snap.written = true
		hdrCopy := make(map[string]string, len(snap.headers))
		for k, v := range snap.headers {
			hdrCopy[k] = v
		}
		select {
		case snap.replyCh <- httpRespSnapshot{
			status:   snap.status,
			headers:  hdrCopy,
			streamCh: snap.streamCh,
		}:
		default:
		}
	}

	writeChunk := func(data []byte) bool {
		ensureStreaming()
		cp := make([]byte, len(data))
		copy(cp, data)
		select {
		case snap.streamCh <- cp:
			return true
		case <-snap.streamDone:
			return false
		}
	}

	tbl.RawSetString("write_chunk", L.NewFunction(func(L *lua.LState) int {
		data, ok := buffer.AsBytes(L.CheckAny(2))
		if !ok {
			L.ArgError(2, "string or buffer expected")
		}
		L.Push(lua.LBool(writeChunk(data)))
		return 1
	}))

	tbl.RawSetString("send_sse", L.NewFunction(func(L *lua.LState) int {
		if snap.streamCh == nil {
			if _, ok := snap.headers["Content-Type"]; !ok {
				setHeader("Content-Type", "text/event-stream; charset=utf-8")
			}
			if _, ok := snap.headers["Cache-Control"]; !ok {
				setHeader("Cache-Control", "no-cache")
			}
			if _, ok := snap.headers["Connection"]; !ok {
				setHeader("Connection", "keep-alive")
			}
		}

		var b strings.Builder
		switch v := L.CheckAny(2).(type) {
		case *lua.LTable:
			if id := v.RawGetString("id"); id != lua.LNil {
				b.WriteString("id: ")
				b.WriteString(id.String())
				b.WriteByte('\n')
			}
			if ev := v.RawGetString("event"); ev != lua.LNil {
				b.WriteString("event: ")
				b.WriteString(ev.String())
				b.WriteByte('\n')
			}
			if rt, ok := v.RawGetString("retry").(lua.LNumber); ok {
				b.WriteString("retry: ")
				b.WriteString(strconv.Itoa(int(rt)))
				b.WriteByte('\n')
			}
			dataStr := ""
			if dv := v.RawGetString("data"); dv != lua.LNil {
				dataStr = dv.String()
			}
			for _, line := range strings.Split(strings.ReplaceAll(dataStr, "\r\n", "\n"), "\n") {
				b.WriteString("data: ")
				b.WriteString(line)
				b.WriteByte('\n')
			}
			b.WriteByte('\n')
		default:
			dataStr := v.String()
			for _, line := range strings.Split(strings.ReplaceAll(dataStr, "\r\n", "\n"), "\n") {
				b.WriteString("data: ")
				b.WriteString(line)
				b.WriteByte('\n')
			}
			b.WriteByte('\n')
		}
		L.Push(lua.LBool(writeChunk([]byte(b.String()))))
		return 1
	}))
	return tbl
}

func startHTTPServer(L *lua.LState, loop *eventloop.Loop, addr string, handlerFn *lua.LFunction, maxBody int64) (*serverHandle, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	doneP := loop.NewPromise()
	h := &serverHandle{
		ln:    ln,
		loop:  loop,
		doneP: doneP,
	}

	httpHandler := stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		defer r.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(r.Body, maxBody))
		headers := make(map[string]string, len(r.Header))
		for k, vals := range r.Header {
			headers[strings.ToLower(k)] = strings.Join(vals, ", ")
		}
		query := map[string][]string(r.URL.Query())
		method := r.Method
		reqPath := r.URL.Path
		rawQuery := r.URL.RawQuery
		remoteAddr := r.RemoteAddr

		replyCh := make(chan httpRespSnapshot, 1)
		streamDone := make(chan struct{})
		defer close(streamDone)

		loop.Post(func(L *lua.LState) {
			snap := &httpRespSnapshot{
				status:     stdhttp.StatusOK,
				headers:    make(map[string]string),
				streamDone: streamDone,
				replyCh:    replyCh,
			}
			reqTbl := newReqTable(L, method, reqPath, rawQuery, query, headers, body, remoteAddr)
			resTbl := newResTable(L, snap)

			p := loop.Spawn(handlerFn, reqTbl, resTbl)
			p.OnSettled(func(sp *eventloop.Promise) {
				if snap.streamCh != nil {
					close(snap.streamCh)
					return
				}
				if sp.State() == eventloop.PromiseRejected {
					snap.status = stdhttp.StatusInternalServerError
					snap.headers = map[string]string{"Content-Type": "text/plain; charset=utf-8"}
					snap.body = []byte(sp.Err().String())
				} else if !snap.written && len(sp.Values()) > 0 {
					if s, ok := sp.Values()[0].(lua.LString); ok {
						snap.headers["Content-Type"] = "text/plain; charset=utf-8"
						snap.body = []byte(string(s))
					}
				}
				select {
				case replyCh <- *snap:
				default:
				}
			})
		})

		select {
		case resp := <-replyCh:
			for k, v := range resp.headers {
				w.Header().Set(k, v)
			}
			w.WriteHeader(resp.status)
			if resp.streamCh != nil {
				flusher, hasFlusher := w.(stdhttp.Flusher)
				if hasFlusher {
					flusher.Flush()
				}
				for {
					select {
					case chunk, ok := <-resp.streamCh:
						if !ok {
							return
						}
						if len(chunk) > 0 {
							if _, err := w.Write(chunk); err != nil {
								return
							}
							if hasFlusher {
								flusher.Flush()
							}
						}
					case <-r.Context().Done():
						return
					case <-loop.Context().Done():
						return
					}
				}
			}
			if method != stdhttp.MethodHead && len(resp.body) > 0 {
				_, _ = w.Write(resp.body)
			}
		case <-r.Context().Done():
		case <-loop.Context().Done():
		}
	})

	h.srv = &stdhttp.Server{Handler: httpHandler}
	loop.AddPending(1)

	var pendingOnce sync.Once
	releasePending := func(serveErr error) {
		pendingOnce.Do(func() {
			loop.Post(func(L *lua.LState) {
				defer loop.AddPending(-1)
				if serveErr != nil && !errors.Is(serveErr, stdhttp.ErrServerClosed) && !errors.Is(serveErr, net.ErrClosed) {
					doneP.Reject(lua.LString(serveErr.Error()))
				} else {
					doneP.Resolve(lua.LTrue)
				}
			})
		})
	}

	stopWatch := context.AfterFunc(loop.Context(), func() {
		_ = h.close()
	})

	go func() {
		serveErr := h.srv.Serve(ln)
		stopWatch()
		releasePending(serveErr)
	}()

	return h, nil
}

func makeListenFn(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		addr := L.CheckString(1)
		handler := L.CheckFunction(2)
		maxBody := int64(16 * 1024 * 1024)
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			opts := L.CheckTable(3)
			if mb, ok := opts.RawGetString("max_body_bytes").(lua.LNumber); ok && mb > 0 {
				maxBody = int64(mb)
			}
		}

		srv, err := startHTTPServer(L, loop, addr, handler, maxBody)
		if err != nil {
			return pushError(L, err)
		}
		ud := L.NewUserData()
		ud.Value = srv
		L.SetMetatable(ud, L.GetTypeMetatable(serverMT))
		L.Push(ud)
		return 1
	}
}

func makeServeFn(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		addr := L.CheckString(1)
		handler := L.CheckFunction(2)
		maxBody := int64(16 * 1024 * 1024)
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			opts := L.CheckTable(3)
			if mb, ok := opts.RawGetString("max_body_bytes").(lua.LNumber); ok && mb > 0 {
				maxBody = int64(mb)
			}
		}

		srv, err := startHTTPServer(L, loop, addr, handler, maxBody)
		if err != nil {
			L.Push(loop.NewRejectedPromise(lua.LString(err.Error())).UserData(L))
			return 1
		}
		L.Push(srv.doneP.UserData(L))
		return 1
	}
}
