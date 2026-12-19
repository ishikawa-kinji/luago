package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	lua "github.com/yuin/gopher-lua"
	_ "modernc.org/sqlite"

	"luago/internal/eventloop"
	"luago/internal/modules/buffer"
)

const (
	dbMT = "luago.sqlite.db"
	txMT = "luago.sqlite.tx"
)

type dbHandle struct {
	db     *sql.DB
	closed bool
}

type txHandle struct {
	tx   *sql.Tx
	done bool
}

type queryResult struct {
	cols []string
	rows [][]any
}

type execResult struct {
	rowsAffected int64
	lastInsertID int64
}

// Loader returns the Lua module loader for `require("sqlite")` bound to loop.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		registerDBMT(L, loop)
		registerTxMT(L)

		mod := L.NewTable()
		L.SetField(mod, "open", L.NewFunction(sqliteOpen))
		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func luaParamToSQL(lv lua.LValue) (any, error) {
	switch v := lv.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(v), nil
	case lua.LNumber:
		f := float64(v)
		if math.Trunc(f) == f && f >= float64(math.MinInt64) && f < float64(math.MaxInt64) {
			return int64(f), nil
		}
		return f, nil
	case lua.LString:
		return string(v), nil
	default:
		if raw, ok := buffer.AsBytes(lv); ok {
			return raw, nil
		}
		return nil, fmt.Errorf("unsupported SQL parameter type: %s", lv.Type().String())
	}
}

func extractParams(L *lua.LState, startIdx int) ([]any, error) {
	top := L.GetTop()
	if top < startIdx {
		return nil, nil
	}
	// Allow passing a single array table as positional parameters.
	if top == startIdx {
		if tbl, ok := L.Get(startIdx).(*lua.LTable); ok {
			n := tbl.Len()
			params := make([]any, n)
			for i := 0; i < n; i++ {
				val, err := luaParamToSQL(tbl.RawGetInt(i + 1))
				if err != nil {
					return nil, err
				}
				params[i] = val
			}
			return params, nil
		}
	}
	params := make([]any, 0, top-startIdx+1)
	for i := startIdx; i <= top; i++ {
		val, err := luaParamToSQL(L.Get(i))
		if err != nil {
			return nil, err
		}
		params = append(params, val)
	}
	return params, nil
}

func sqlValToLua(L *lua.LState, v any) lua.LValue {
	switch val := v.(type) {
	case nil:
		return lua.LNil
	case int64:
		return lua.LNumber(val)
	case float64:
		return lua.LNumber(val)
	case bool:
		return lua.LBool(val)
	case string:
		return lua.LString(val)
	case []byte:
		return lua.LString(string(val))
	case time.Time:
		return lua.LString(val.Format(time.RFC3339))
	default:
		return lua.LString(fmt.Sprint(val))
	}
}

func queryResultToLua(L *lua.LState, res queryResult) (*lua.LTable, *lua.LTable) {
	colsTbl := L.CreateTable(len(res.cols), 0)
	for i, c := range res.cols {
		colsTbl.RawSetInt(i+1, lua.LString(c))
	}

	rowsTbl := L.CreateTable(len(res.rows), 0)
	for i, row := range res.rows {
		rowTbl := L.CreateTable(0, len(res.cols))
		for j, col := range res.cols {
			rowTbl.RawSetString(col, sqlValToLua(L, row[j]))
		}
		rowsTbl.RawSetInt(i+1, rowTbl)
	}
	return rowsTbl, colsTbl
}

func execResultToLua(L *lua.LState, res execResult) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("rows_affected", lua.LNumber(res.rowsAffected))
	tbl.RawSetString("last_insert_id", lua.LNumber(res.lastInsertID))
	return tbl
}

func runQueryRows(rows *sql.Rows) (queryResult, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return queryResult{}, err
	}
	out := queryResult{cols: cols}
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return queryResult{}, err
		}
		// Copy []byte slices because database/sql reuses buffers between rows.
		for i, v := range raw {
			if b, ok := v.([]byte); ok {
				cp := make([]byte, len(b))
				copy(cp, b)
				raw[i] = cp
			}
		}
		out.rows = append(out.rows, raw)
	}
	if err := rows.Err(); err != nil {
		return queryResult{}, err
	}
	return out, nil
}

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func doExec(ctx context.Context, q querier, query string, params []any) (execResult, error) {
	res, err := q.ExecContext(ctx, query, params...)
	if err != nil {
		return execResult{}, err
	}
	ra, _ := res.RowsAffected()
	id, _ := res.LastInsertId()
	return execResult{rowsAffected: ra, lastInsertID: id}, nil
}

func doQuery(ctx context.Context, q querier, query string, params []any) (queryResult, error) {
	rows, err := q.QueryContext(ctx, query, params...)
	if err != nil {
		return queryResult{}, err
	}
	return runQueryRows(rows)
}

func sqliteOpen(L *lua.LState) int {
	dsn := L.OptString(1, ":memory:")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return pushError(L, err)
	}
	// Keep a single connection so :memory: databases remain shared and SQLITE_BUSY is avoided.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return pushError(L, err)
	}
	ud := L.NewUserData()
	ud.Value = &dbHandle{db: db}
	L.SetMetatable(ud, L.GetTypeMetatable(dbMT))
	L.Push(ud)
	return 1
}

func checkDB(L *lua.LState) *dbHandle {
	ud := L.CheckUserData(1)
	h, ok := ud.Value.(*dbHandle)
	if !ok {
		L.ArgError(1, "sqlite database expected")
	}
	return h
}

func checkTx(L *lua.LState) *txHandle {
	ud := L.CheckUserData(1)
	h, ok := ud.Value.(*txHandle)
	if !ok {
		L.ArgError(1, "sqlite transaction expected")
	}
	return h
}

func handleExecLua(L *lua.LState, q querier, closed bool, closedMsg string) int {
	if closed {
		return pushError(L, errors.New(closedMsg))
	}
	query := L.CheckString(2)
	params, err := extractParams(L, 3)
	if err != nil {
		return pushError(L, err)
	}
	res, err := doExec(context.Background(), q, query, params)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(execResultToLua(L, res))
	return 1
}

func handleQueryLua(L *lua.LState, q querier, closed bool, closedMsg string) int {
	if closed {
		return pushError(L, errors.New(closedMsg))
	}
	query := L.CheckString(2)
	params, err := extractParams(L, 3)
	if err != nil {
		return pushError(L, err)
	}
	res, err := doQuery(context.Background(), q, query, params)
	if err != nil {
		return pushError(L, err)
	}
	rowsTbl, colsTbl := queryResultToLua(L, res)
	L.Push(rowsTbl)
	L.Push(colsTbl)
	return 2
}

func handleQueryOneLua(L *lua.LState, q querier, closed bool, closedMsg string) int {
	if closed {
		return pushError(L, errors.New(closedMsg))
	}
	query := L.CheckString(2)
	params, err := extractParams(L, 3)
	if err != nil {
		return pushError(L, err)
	}
	res, err := doQuery(context.Background(), q, query, params)
	if err != nil {
		return pushError(L, err)
	}
	if len(res.rows) == 0 {
		L.Push(lua.LNil)
		return 1
	}
	rowTbl := L.CreateTable(0, len(res.cols))
	for j, col := range res.cols {
		rowTbl.RawSetString(col, sqlValToLua(L, res.rows[0][j]))
	}
	L.Push(rowTbl)
	return 1
}

func handleQueryValueLua(L *lua.LState, q querier, closed bool, closedMsg string) int {
	if closed {
		return pushError(L, errors.New(closedMsg))
	}
	query := L.CheckString(2)
	params, err := extractParams(L, 3)
	if err != nil {
		return pushError(L, err)
	}
	res, err := doQuery(context.Background(), q, query, params)
	if err != nil {
		return pushError(L, err)
	}
	if len(res.rows) == 0 || len(res.cols) == 0 {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(sqlValToLua(L, res.rows[0][0]))
	return 1
}

func registerTxMT(L *lua.LState) {
	mt := L.NewTypeMetatable(txMT)
	methods := L.NewTable()
	L.SetField(methods, "exec", L.NewFunction(func(L *lua.LState) int {
		h := checkTx(L)
		return handleExecLua(L, h.tx, h.done, "sqlite transaction is finished")
	}))
	L.SetField(methods, "query", L.NewFunction(func(L *lua.LState) int {
		h := checkTx(L)
		return handleQueryLua(L, h.tx, h.done, "sqlite transaction is finished")
	}))
	L.SetField(methods, "query_one", L.NewFunction(func(L *lua.LState) int {
		h := checkTx(L)
		return handleQueryOneLua(L, h.tx, h.done, "sqlite transaction is finished")
	}))
	L.SetField(methods, "query_value", L.NewFunction(func(L *lua.LState) int {
		h := checkTx(L)
		return handleQueryValueLua(L, h.tx, h.done, "sqlite transaction is finished")
	}))
	L.SetField(mt, "__index", methods)
}

func registerDBMT(L *lua.LState, loop *eventloop.Loop) {
	mt := L.NewTypeMetatable(dbMT)
	methods := L.NewTable()
	L.SetField(methods, "exec", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		return handleExecLua(L, h.db, h.closed, "sqlite database is closed")
	}))
	L.SetField(methods, "query", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		return handleQueryLua(L, h.db, h.closed, "sqlite database is closed")
	}))
	L.SetField(methods, "query_one", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		return handleQueryOneLua(L, h.db, h.closed, "sqlite database is closed")
	}))
	L.SetField(methods, "query_value", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		return handleQueryValueLua(L, h.db, h.closed, "sqlite database is closed")
	}))
	L.SetField(methods, "exec_async", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		if h.closed {
			L.Push(loop.NewRejectedPromise(lua.LString("sqlite database is closed")).UserData(L))
			return 1
		}
		query := L.CheckString(2)
		params, err := extractParams(L, 3)
		if err != nil {
			L.Push(loop.NewRejectedPromise(lua.LString(err.Error())).UserData(L))
			return 1
		}
		db := h.db
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return doExec(ctx, db, query, params)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{execResultToLua(L, res.(execResult))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}))
	L.SetField(methods, "query_async", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		if h.closed {
			L.Push(loop.NewRejectedPromise(lua.LString("sqlite database is closed")).UserData(L))
			return 1
		}
		query := L.CheckString(2)
		params, err := extractParams(L, 3)
		if err != nil {
			L.Push(loop.NewRejectedPromise(lua.LString(err.Error())).UserData(L))
			return 1
		}
		db := h.db
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return doQuery(ctx, db, query, params)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				rowsTbl, colsTbl := queryResultToLua(L, res.(queryResult))
				return []lua.LValue{rowsTbl, colsTbl}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}))
	L.SetField(methods, "transaction", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		if h.closed {
			L.RaiseError("sqlite database is closed")
			return 0
		}
		fn := L.CheckFunction(2)

		tx, err := h.db.Begin()
		if err != nil {
			L.RaiseError("failed to begin transaction: %s", err.Error())
			return 0
		}
		th := &txHandle{tx: tx}
		txUD := L.NewUserData()
		txUD.Value = th
		L.SetMetatable(txUD, L.GetTypeMetatable(txMT))

		topBefore := L.GetTop()
		L.Push(fn)
		L.Push(txUD)
		callErr := L.PCall(1, lua.MultRet, nil)
		th.done = true

		if callErr != nil {
			_ = tx.Rollback()
			if apiErr, ok := callErr.(*lua.ApiError); ok && apiErr.Object != nil {
				L.Error(apiErr.Object, 0)
			} else {
				L.RaiseError("%s", callErr.Error())
			}
			return 0
		}
		if err := tx.Commit(); err != nil {
			L.RaiseError("failed to commit transaction: %s", err.Error())
			return 0
		}
		return L.GetTop() - topBefore
	}))
	L.SetField(methods, "is_open", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LBool(!checkDB(L).closed))
		return 1
	}))
	L.SetField(methods, "close", L.NewFunction(func(L *lua.LState) int {
		h := checkDB(L)
		if h.closed {
			L.Push(lua.LTrue)
			return 1
		}
		h.closed = true
		if err := h.db.Close(); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(mt, "__index", methods)
}
