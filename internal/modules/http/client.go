package http

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	stdhttp "net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
	"luago/internal/modules/buffer"
	"luago/internal/modules/formats"
)

type multipartPart struct {
	field       string
	value       string
	isFile      bool
	filename    string
	contentType string
	content     []byte
	diskPath    string
}

type httpClientReq struct {
	method             string
	rawURL             string
	headers            map[string]string
	query              map[string]string
	body               []byte
	contentTypeDefault string
	multipartParts     []multipartPart
	hasBasicAuth       bool
	basicUser          string
	basicPass          string
	bearerToken        string
	timeout            time.Duration
	followRedirects    bool
	insecureSkipVerify bool
	saveTo             string
	stream             bool
}

type httpClientResp struct {
	status       int
	statusText   string
	finalURL     string
	headers      map[string]string
	body         []byte
	bytesWritten int64
}

type httpStreamResp struct {
	status     int
	statusText string
	finalURL   string
	headers    map[string]string
	body       io.ReadCloser
	reader     *bufio.Reader
	transport  *stdhttp.Transport
	cancel     context.CancelFunc
	mu         sync.Mutex
	closeOnce  sync.Once
	closed     bool
}

func (s *httpStreamResp) close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		if s.cancel != nil {
			s.cancel()
		}
		if s.body != nil {
			_ = s.body.Close()
		}
		if s.transport != nil {
			s.transport.CloseIdleConnections()
		}
	})
}

type sseEvent struct {
	event string
	data  string
	id    string
	retry int
	hasRT bool
}

func makeStreamFn(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		var (
			req httpClientReq
			err error
		)
		if L.GetTop() >= 1 && L.Get(1).Type() == lua.LTString {
			rawURL := L.CheckString(1)
			var opts *lua.LTable
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				opts = L.CheckTable(2)
			}
			req, err = parseClientRequest(opts, "GET", nil, true)
			if err == nil {
				req.rawURL = rawURL
			}
		} else {
			opts := L.CheckTable(1)
			req, err = parseClientRequest(opts, "", nil, false)
		}
		if err != nil {
			L.Push(loop.NewRejectedPromise(lua.LString(err.Error())).UserData(L))
			return 1
		}
		req.stream = true
		return dispatchClientRequest(L, loop, req)
	}
}

func makeRequestFn(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		opts := L.CheckTable(1)
		req, err := parseClientRequest(opts, "", nil, false)
		if err != nil {
			L.Push(loop.NewRejectedPromise(lua.LString(err.Error())).UserData(L))
			return 1
		}
		return dispatchClientRequest(L, loop, req)
	}
}

func makeMethodFn(loop *eventloop.Loop, method string, hasBodyArg bool) lua.LGFunction {
	return func(L *lua.LState) int {
		rawURL := L.CheckString(1)
		var (
			bodyArg lua.LValue
			opts    *lua.LTable
		)
		if hasBodyArg {
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				bodyArg = L.Get(2)
			}
			if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
				opts = L.CheckTable(3)
			}
		} else {
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				opts = L.CheckTable(2)
			}
		}

		req, err := parseClientRequest(opts, method, bodyArg, true)
		if err != nil {
			L.Push(loop.NewRejectedPromise(lua.LString(err.Error())).UserData(L))
			return 1
		}
		req.rawURL = rawURL
		return dispatchClientRequest(L, loop, req)
	}
}

func parseClientRequest(opts *lua.LTable, methodOverride string, bodyArg lua.LValue, allowNilOpts bool) (httpClientReq, error) {
	req := httpClientReq{
		method:          "GET",
		headers:         make(map[string]string),
		query:           make(map[string]string),
		timeout:         30 * time.Second,
		followRedirects: true,
	}

	if methodOverride != "" {
		req.method = methodOverride
	}

	if bodyArg != nil && bodyArg != lua.LNil {
		data, ok := buffer.AsBytes(bodyArg)
		if !ok {
			return req, fmt.Errorf("http body must be a string or buffer, got %s", bodyArg.Type().String())
		}
		req.body = data
	}

	if opts == nil {
		if !allowNilOpts {
			return req, errors.New("http.request requires an options table")
		}
		return req, nil
	}

	if mv := opts.RawGetString("method"); mv != lua.LNil {
		req.method = strings.ToUpper(strings.TrimSpace(mv.String()))
	}
	if uv := opts.RawGetString("url"); uv != lua.LNil {
		req.rawURL = uv.String()
	}

	if hv := opts.RawGetString("headers"); hv != lua.LNil {
		ht, ok := hv.(*lua.LTable)
		if !ok {
			return req, errors.New("http option 'headers' must be a table")
		}
		ht.ForEach(func(k, v lua.LValue) {
			req.headers[k.String()] = v.String()
		})
	}

	if qv := opts.RawGetString("query"); qv != lua.LNil {
		qt, ok := qv.(*lua.LTable)
		if !ok {
			return req, errors.New("http option 'query' must be a table")
		}
		qt.ForEach(func(k, v lua.LValue) {
			req.query[k.String()] = v.String()
		})
	}

	if bv := opts.RawGetString("body"); bv != lua.LNil {
		data, ok := buffer.AsBytes(bv)
		if !ok {
			return req, errors.New("http option 'body' must be a string or buffer")
		}
		req.body = data
	}

	if jv := opts.RawGetString("json"); jv != lua.LNil {
		goVal, err := formats.LuaToGo(jv)
		if err != nil {
			return req, fmt.Errorf("http json encode failed: %w", err)
		}
		encoded, err := json.Marshal(goVal)
		if err != nil {
			return req, fmt.Errorf("http json encode failed: %w", err)
		}
		req.body = encoded
		req.contentTypeDefault = "application/json"
	}

	if fv := opts.RawGetString("form"); fv != lua.LNil {
		ft, ok := fv.(*lua.LTable)
		if !ok {
			return req, errors.New("http option 'form' must be a table")
		}
		vals := url.Values{}
		ft.ForEach(func(k, v lua.LValue) {
			vals.Set(k.String(), v.String())
		})
		req.body = []byte(vals.Encode())
		req.contentTypeDefault = "application/x-www-form-urlencoded"
	}

	if mpv := opts.RawGetString("multipart"); mpv != lua.LNil {
		mpt, ok := mpv.(*lua.LTable)
		if !ok {
			return req, errors.New("http option 'multipart' must be a table")
		}
		var keys []string
		keyMap := make(map[string]lua.LValue)
		mpt.ForEach(func(k, v lua.LValue) {
			ks := k.String()
			keys = append(keys, ks)
			keyMap[ks] = v
		})
		sort.Strings(keys)
		for _, field := range keys {
			v := keyMap[field]
			if tbl, ok := v.(*lua.LTable); ok {
				part := multipartPart{
					field:       field,
					isFile:      true,
					filename:    tbl.RawGetString("filename").String(),
					contentType: tbl.RawGetString("content_type").String(),
				}
				if fp := tbl.RawGetString("file"); fp != lua.LNil {
					part.diskPath = fp.String()
					if part.filename == "" {
						part.filename = filepath.Base(part.diskPath)
					}
				} else if cv := tbl.RawGetString("content"); cv != lua.LNil {
					raw, ok := buffer.AsBytes(cv)
					if !ok {
						return req, fmt.Errorf("multipart field %q content must be string or buffer", field)
					}
					part.content = raw
				}
				if part.filename == "" {
					part.filename = field
				}
				req.multipartParts = append(req.multipartParts, part)
			} else {
				req.multipartParts = append(req.multipartParts, multipartPart{
					field: field,
					value: v.String(),
				})
			}
		}
	}

	if bav := opts.RawGetString("basic_auth"); bav != lua.LNil {
		bat, ok := bav.(*lua.LTable)
		if !ok {
			return req, errors.New("http option 'basic_auth' must be a table")
		}
		req.hasBasicAuth = true
		if u := bat.RawGetString("user"); u != lua.LNil {
			req.basicUser = u.String()
		} else {
			req.basicUser = bat.RawGetInt(1).String()
		}
		if p := bat.RawGetString("pass"); p != lua.LNil {
			req.basicPass = p.String()
		} else {
			req.basicPass = bat.RawGetInt(2).String()
		}
	}

	if br := opts.RawGetString("bearer"); br != lua.LNil {
		req.bearerToken = br.String()
	}

	if tv, ok := opts.RawGetString("timeout_ms").(lua.LNumber); ok && tv > 0 {
		req.timeout = time.Duration(float64(tv) * float64(time.Millisecond))
	}

	if fr := opts.RawGetString("follow_redirects"); fr != lua.LNil {
		req.followRedirects = lua.LVAsBool(fr)
	}

	if isv := opts.RawGetString("insecure_skip_verify"); isv != lua.LNil {
		req.insecureSkipVerify = lua.LVAsBool(isv)
	}

	if sv := opts.RawGetString("save_to"); sv != lua.LNil {
		req.saveTo = sv.String()
	}

	if st := opts.RawGetString("stream"); st != lua.LNil {
		req.stream = lua.LVAsBool(st)
	}

	return req, nil
}

func buildMultipartBody(parts []multipartPart) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, p := range parts {
		if !p.isFile {
			if err := mw.WriteField(p.field, p.value); err != nil {
				_ = mw.Close()
				return nil, "", err
			}
			continue
		}

		data := p.content
		if p.diskPath != "" {
			var err error
			data, err = os.ReadFile(p.diskPath)
			if err != nil {
				_ = mw.Close()
				return nil, "", err
			}
		}

		h := make(textproto.MIMEHeader)
		escField := strings.ReplaceAll(p.field, `"`, `\"`)
		escName := strings.ReplaceAll(p.filename, `"`, `\"`)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escField, escName))
		ct := p.contentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		h.Set("Content-Type", ct)
		pw, err := mw.CreatePart(h)
		if err != nil {
			_ = mw.Close()
			return nil, "", err
		}
		if _, err := pw.Write(data); err != nil {
			_ = mw.Close()
			return nil, "", err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

func prepareHTTPRequest(reqCtx context.Context, req httpClientReq, forStream bool) (*stdhttp.Client, *stdhttp.Transport, *stdhttp.Request, error) {
	if strings.TrimSpace(req.rawURL) == "" {
		return nil, nil, nil, errors.New("http request URL must not be empty")
	}

	parsedURL, err := url.Parse(req.rawURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("invalid URL: %w", err)
	}
	if len(req.query) > 0 {
		q := parsedURL.Query()
		for k, v := range req.query {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
	}

	bodyBytes := req.body
	ctDefault := req.contentTypeDefault
	if len(req.multipartParts) > 0 {
		mpBytes, mpCT, err := buildMultipartBody(req.multipartParts)
		if err != nil {
			return nil, nil, nil, err
		}
		bodyBytes = mpBytes
		ctDefault = mpCT
	}

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}

	httpReq, err := stdhttp.NewRequestWithContext(reqCtx, req.method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, nil, nil, err
	}

	hasCT := false
	for k, v := range req.headers {
		if strings.EqualFold(k, "Content-Type") {
			hasCT = true
		}
		httpReq.Header.Set(k, v)
	}
	if !hasCT && ctDefault != "" {
		httpReq.Header.Set("Content-Type", ctDefault)
	}
	if req.hasBasicAuth {
		httpReq.SetBasicAuth(req.basicUser, req.basicPass)
	}
	if req.bearerToken != "" {
		httpReq.Header.Set("Authorization", "Bearer "+req.bearerToken)
	}

	transport := stdhttp.DefaultTransport.(*stdhttp.Transport).Clone()
	if req.insecureSkipVerify {
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{}
		}
		transport.TLSClientConfig.InsecureSkipVerify = true
	}
	if forStream && req.timeout > 0 {
		// Apply timeout only to connect + response headers so long-lived streams are not cut off.
		transport.ResponseHeaderTimeout = req.timeout
		dialer := &net.Dialer{Timeout: req.timeout}
		transport.DialContext = dialer.DialContext
	}

	client := &stdhttp.Client{
		Transport: transport,
	}
	if !req.followRedirects {
		client.CheckRedirect = func(*stdhttp.Request, []*stdhttp.Request) error {
			return stdhttp.ErrUseLastResponse
		}
	}
	return client, transport, httpReq, nil
}

func flattenHeaders(h stdhttp.Header) map[string]string {
	headers := make(map[string]string, len(h))
	for k, vals := range h {
		headers[strings.ToLower(k)] = strings.Join(vals, ", ")
	}
	return headers
}

func performClientRequest(ctx context.Context, req httpClientReq) (httpClientResp, error) {
	var out httpClientResp
	reqCtx, cancel := context.WithTimeout(ctx, req.timeout)
	defer cancel()

	client, transport, httpReq, err := prepareHTTPRequest(reqCtx, req, false)
	if err != nil {
		return out, err
	}
	defer transport.CloseIdleConnections()

	resp, err := client.Do(httpReq)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()

	out = httpClientResp{
		status:     resp.StatusCode,
		statusText: resp.Status,
		finalURL:   resp.Request.URL.String(),
		headers:    flattenHeaders(resp.Header),
	}

	if req.saveTo != "" {
		if err := os.MkdirAll(filepath.Dir(req.saveTo), 0o755); err != nil {
			return out, err
		}
		f, err := os.OpenFile(req.saveTo, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return out, err
		}
		n, copyErr := io.Copy(f, resp.Body)
		closeErr := f.Close()
		if copyErr != nil {
			return out, copyErr
		}
		if closeErr != nil {
			return out, closeErr
		}
		out.bytesWritten = n
		return out, nil
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, err
	}
	out.body = data
	out.bytesWritten = int64(len(data))
	return out, nil
}

func performStreamRequest(ctx context.Context, req httpClientReq) (*httpStreamResp, error) {
	streamCtx, streamCancel := context.WithCancel(ctx)
	client, transport, httpReq, err := prepareHTTPRequest(streamCtx, req, true)
	if err != nil {
		streamCancel()
		if transport != nil {
			transport.CloseIdleConnections()
		}
		return nil, err
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		streamCancel()
		transport.CloseIdleConnections()
		return nil, err
	}

	return &httpStreamResp{
		status:     resp.StatusCode,
		statusText: resp.Status,
		finalURL:   resp.Request.URL.String(),
		headers:    flattenHeaders(resp.Header),
		body:       resp.Body,
		reader:     bufio.NewReaderSize(resp.Body, 16*1024),
		transport:  transport,
		cancel:     streamCancel,
	}, nil
}

func parseReadTimeout(L *lua.LState, idx int) time.Duration {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return 0
	}
	if opts, ok := L.Get(idx).(*lua.LTable); ok {
		if tv, ok := opts.RawGetString("timeout_ms").(lua.LNumber); ok && tv > 0 {
			return time.Duration(float64(tv) * float64(time.Millisecond))
		}
	}
	return 0
}

func withStreamTimeout(ctx context.Context, s *httpStreamResp, timeout time.Duration, fn func() (any, error)) (any, error) {
	if timeout <= 0 {
		return fn()
	}
	type result struct {
		val any
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := fn()
		ch <- result{val: v, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.val, r.err
	case <-timer.C:
		s.close()
		return nil, errors.New("http stream read timeout")
	case <-ctx.Done():
		s.close()
		return nil, ctx.Err()
	}
}

func readStreamLine(r *bufio.Reader) (string, bool, error) {
	line, err := r.ReadString('\n')
	if err == io.EOF {
		if len(line) == 0 {
			return "", true, nil
		}
		line = strings.TrimRight(line, "\r\n")
		return line, false, nil
	}
	if err != nil {
		return "", false, err
	}
	line = strings.TrimRight(line, "\r\n")
	return line, false, nil
}

func readSSEEvent(r *bufio.Reader) (*sseEvent, error) {
	var (
		eventName string
		dataLines []string
		eventID   string
		retryVal  int
		hasRetry  bool
		hasFields bool
	)

	for {
		line, eof, err := readStreamLine(r)
		if err != nil {
			return nil, err
		}
		if eof {
			if !hasFields && len(dataLines) == 0 {
				return nil, nil
			}
			break
		}
		if line == "" {
			if !hasFields && len(dataLines) == 0 {
				continue
			}
			break
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, val, found := strings.Cut(line, ":")
		if !found {
			field = line
			val = ""
		} else if strings.HasPrefix(val, " ") {
			val = val[1:]
		}
		hasFields = true
		switch field {
		case "event":
			eventName = val
		case "data":
			dataLines = append(dataLines, val)
		case "id":
			eventID = val
		case "retry":
			if n, convErr := strconv.Atoi(strings.TrimSpace(val)); convErr == nil {
				retryVal = n
				hasRetry = true
			}
		}
	}

	if eventName == "" && len(dataLines) > 0 {
		eventName = "message"
	}
	return &sseEvent{
		event: eventName,
		data:  strings.Join(dataLines, "\n"),
		id:    eventID,
		retry: retryVal,
		hasRT: hasRetry,
	}, nil
}

func streamRespToLua(L *lua.LState, loop *eventloop.Loop, s *httpStreamResp) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("status", lua.LNumber(s.status))
	tbl.RawSetString("status_text", lua.LString(s.statusText))
	tbl.RawSetString("ok", lua.LBool(s.status >= 200 && s.status < 300))
	tbl.RawSetString("url", lua.LString(s.finalURL))

	hdrs := L.CreateTable(0, len(s.headers))
	for k, v := range s.headers {
		hdrs.RawSetString(k, lua.LString(v))
	}
	tbl.RawSetString("headers", hdrs)

	tbl.RawSetString("read", L.NewFunction(func(L *lua.LState) int {
		maxBytes := L.OptInt(2, 4096)
		if maxBytes <= 0 {
			maxBytes = 4096
		}
		timeout := parseReadTimeout(L, 3)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return withStreamTimeout(ctx, s, timeout, func() (any, error) {
					buf := make([]byte, maxBytes)
					n, err := s.reader.Read(buf)
					if n > 0 {
						return string(buf[:n]), nil
					}
					if err == io.EOF {
						return nil, nil
					}
					return nil, err
				})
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
	}))

	tbl.RawSetString("read_line", L.NewFunction(func(L *lua.LState) int {
		timeout := parseReadTimeout(L, 2)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return withStreamTimeout(ctx, s, timeout, func() (any, error) {
					line, eof, err := readStreamLine(s.reader)
					if err != nil {
						return nil, err
					}
					if eof {
						return nil, nil
					}
					return line, nil
				})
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
	}))

	tbl.RawSetString("read_sse", L.NewFunction(func(L *lua.LState) int {
		timeout := parseReadTimeout(L, 2)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return withStreamTimeout(ctx, s, timeout, func() (any, error) {
					ev, err := readSSEEvent(s.reader)
					if err != nil {
						return nil, err
					}
					if ev == nil {
						return nil, nil
					}
					return ev, nil
				})
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				if res == nil {
					return []lua.LValue{lua.LNil}, nil
				}
				ev := res.(*sseEvent)
				evTbl := L.NewTable()
				evTbl.RawSetString("event", lua.LString(ev.event))
				evTbl.RawSetString("data", lua.LString(ev.data))
				evTbl.RawSetString("id", lua.LString(ev.id))
				if ev.hasRT {
					evTbl.RawSetString("retry", lua.LNumber(ev.retry))
				}
				return []lua.LValue{evTbl}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}))

	tbl.RawSetString("read_all", L.NewFunction(func(L *lua.LState) int {
		timeout := parseReadTimeout(L, 2)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return withStreamTimeout(ctx, s, timeout, func() (any, error) {
					data, err := io.ReadAll(s.reader)
					if err != nil {
						return nil, err
					}
					return string(data), nil
				})
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LString(res.(string))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}))

	tbl.RawSetString("close", L.NewFunction(func(L *lua.LState) int {
		s.close()
		L.Push(lua.LTrue)
		return 1
	}))

	return tbl
}

func clientRespToLua(L *lua.LState, r httpClientResp) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("status", lua.LNumber(r.status))
	tbl.RawSetString("status_text", lua.LString(r.statusText))
	tbl.RawSetString("ok", lua.LBool(r.status >= 200 && r.status < 300))
	tbl.RawSetString("url", lua.LString(r.finalURL))
	tbl.RawSetString("body", lua.LString(string(r.body)))
	tbl.RawSetString("bytes_written", lua.LNumber(r.bytesWritten))

	hdrs := L.CreateTable(0, len(r.headers))
	for k, v := range r.headers {
		hdrs.RawSetString(k, lua.LString(v))
	}
	tbl.RawSetString("headers", hdrs)

	bodyCopy := r.body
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

func dispatchClientRequest(L *lua.LState, loop *eventloop.Loop, req httpClientReq) int {
	if req.stream && req.saveTo == "" {
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return performStreamRequest(ctx, req)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{streamRespToLua(L, loop, res.(*httpStreamResp))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}

	p := loop.Go(
		func(ctx context.Context) (any, error) {
			return performClientRequest(ctx, req)
		},
		func(L *lua.LState, res any) ([]lua.LValue, error) {
			return []lua.LValue{clientRespToLua(L, res.(httpClientResp))}, nil
		},
	)
	L.Push(p.UserData(L))
	return 1
}
