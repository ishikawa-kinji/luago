package xlsx

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/xuri/excelize/v2"
	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

const workbookMT = "luago.xlsx.workbook"

type wbHandle struct {
	file   *excelize.File
	closed bool
}

func (h *wbHandle) close() error {
	if h.closed {
		return nil
	}
	h.closed = true
	return h.file.Close()
}

// Loader returns the Lua module loader for `require("xlsx")` (Pure Go via excelize).
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerWorkbookMT(L)

		mod := L.NewTable()
		L.SetField(mod, "new", L.NewFunction(xlsxNew))
		L.SetField(mod, "open", L.NewFunction(xlsxOpen))
		L.SetField(mod, "open_bytes", L.NewFunction(xlsxOpenBytes))
		L.SetField(mod, "read_sheet", L.NewFunction(xlsxReadSheet))
		L.SetField(mod, "write_sheet", L.NewFunction(xlsxWriteSheet))
		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func pushWorkbook(L *lua.LState, f *excelize.File) int {
	ud := L.NewUserData()
	ud.Value = &wbHandle{file: f}
	L.SetMetatable(ud, L.GetTypeMetatable(workbookMT))
	L.Push(ud)
	return 1
}

func checkWorkbook(L *lua.LState) *wbHandle {
	ud := L.CheckUserData(1)
	h, ok := ud.Value.(*wbHandle)
	if !ok {
		L.ArgError(1, "xlsx workbook expected")
	}
	return h
}

func luaCellValue(lv lua.LValue) any {
	switch v := lv.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(v)
	case lua.LNumber:
		f := float64(v)
		if math.Trunc(f) == f && f >= float64(math.MinInt64) && f < float64(math.MaxInt64) {
			return int64(f)
		}
		return f
	case lua.LString:
		return string(v)
	default:
		return lv.String()
	}
}

func isArrayTable(tbl *lua.LTable) (bool, int) {
	total := 0
	maxIdx := 0
	minIdx := 0
	allIntKeys := true
	tbl.ForEach(func(k, _ lua.LValue) {
		total++
		if !allIntKeys {
			return
		}
		num, ok := k.(lua.LNumber)
		if !ok {
			allIntKeys = false
			return
		}
		f := float64(num)
		if f < 1 || math.Trunc(f) != f {
			allIntKeys = false
			return
		}
		idx := int(f)
		if minIdx == 0 || idx < minIdx {
			minIdx = idx
		}
		if idx > maxIdx {
			maxIdx = idx
		}
	})
	if total > 0 && allIntKeys && minIdx == 1 && maxIdx == total {
		return true, total
	}
	return false, 0
}

func getRowsLua(L *lua.LState, f *excelize.File, sheet string, headersMode bool) int {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return pushError(L, err)
	}

	if !headersMode {
		out := L.CreateTable(len(rows), 0)
		for i, r := range rows {
			rt := L.CreateTable(len(r), 0)
			for j, cell := range r {
				rt.RawSetInt(j+1, lua.LString(cell))
			}
			out.RawSetInt(i+1, rt)
		}
		L.Push(out)
		return 1
	}

	if len(rows) == 0 {
		L.Push(L.NewTable())
		L.Push(L.NewTable())
		return 2
	}

	headerRow := rows[0]
	headerTbl := L.CreateTable(len(headerRow), 0)
	for i, h := range headerRow {
		headerTbl.RawSetInt(i+1, lua.LString(h))
	}

	out := L.CreateTable(len(rows)-1, 0)
	for i, r := range rows[1:] {
		rowTbl := L.CreateTable(0, len(headerRow))
		for j, h := range headerRow {
			val := ""
			if j < len(r) {
				val = r[j]
			}
			rowTbl.RawSetString(h, lua.LString(val))
		}
		out.RawSetInt(i+1, rowTbl)
	}
	L.Push(out)
	L.Push(headerTbl)
	return 2
}

func writeRowsToSheet(f *excelize.File, sheet string, rowsTbl *lua.LTable, opts *lua.LTable) error {
	startRow := 1
	boldHeader := true
	var headers []string
	hasHeaders := false

	if opts != nil {
		if sr, ok := opts.RawGetString("start_row").(lua.LNumber); ok && int(sr) >= 1 {
			startRow = int(sr)
		}
		if bh := opts.RawGetString("bold_header"); bh != lua.LNil {
			boldHeader = lua.LVAsBool(bh)
		}
		if hv, ok := opts.RawGetString("headers").(*lua.LTable); ok {
			hasHeaders = true
			n := hv.Len()
			headers = make([]string, n)
			for i := 0; i < n; i++ {
				headers[i] = hv.RawGetInt(i + 1).String()
			}
		}
	}

	// Ensure target sheet exists.
	if idx, err := f.GetSheetIndex(sheet); err != nil || idx < 0 {
		if _, err := f.NewSheet(sheet); err != nil {
			return err
		}
	}

	nRows := rowsTbl.Len()
	if nRows == 0 && !hasHeaders {
		return nil
	}

	writeHeaderRow := hasHeaders
	if !hasHeaders && nRows > 0 {
		if first, ok := rowsTbl.RawGetInt(1).(*lua.LTable); ok {
			isArr, _ := isArrayTable(first)
			if !isArr && first.Len() == 0 {
				var keys []string
				first.ForEach(func(k, _ lua.LValue) {
					keys = append(keys, k.String())
				})
				if len(keys) > 0 {
					sort.Strings(keys)
					headers = keys
					hasHeaders = true
					writeHeaderRow = true
				}
			}
		}
	}

	curRow := startRow
	if writeHeaderRow && len(headers) > 0 {
		var styleID int
		if boldHeader {
			id, err := f.NewStyle(&excelize.Style{
				Font: &excelize.Font{Bold: true},
			})
			if err != nil {
				return err
			}
			styleID = id
		}
		for c, h := range headers {
			cell, err := excelize.CoordinatesToCellName(c+1, curRow)
			if err != nil {
				return err
			}
			if err := f.SetCellValue(sheet, cell, h); err != nil {
				return err
			}
			if boldHeader {
				if err := f.SetCellStyle(sheet, cell, cell, styleID); err != nil {
					return err
				}
			}
		}
		curRow++
	}

	for i := 1; i <= nRows; i++ {
		rt, ok := rowsTbl.RawGetInt(i).(*lua.LTable)
		if !ok {
			return fmt.Errorf("xlsx row #%d must be a table", i)
		}
		if hasHeaders {
			isArr, _ := isArrayTable(rt)
			for c, h := range headers {
				cell, err := excelize.CoordinatesToCellName(c+1, curRow)
				if err != nil {
					return err
				}
				var lv lua.LValue
				if isArr {
					lv = rt.RawGetInt(c + 1)
				} else {
					lv = rt.RawGetString(h)
				}
				if err := f.SetCellValue(sheet, cell, luaCellValue(lv)); err != nil {
					return err
				}
			}
		} else {
			nCols := rt.Len()
			for c := 1; c <= nCols; c++ {
				cell, err := excelize.CoordinatesToCellName(c, curRow)
				if err != nil {
					return err
				}
				if err := f.SetCellValue(sheet, cell, luaCellValue(rt.RawGetInt(c))); err != nil {
					return err
				}
			}
		}
		curRow++
	}
	return nil
}

func xlsxNew(L *lua.LState) int {
	return pushWorkbook(L, excelize.NewFile())
}

func xlsxOpen(L *lua.LState) int {
	f, err := excelize.OpenFile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	return pushWorkbook(L, f)
}

func xlsxOpenBytes(L *lua.LState) int {
	raw, ok := buffer.AsBytes(L.CheckAny(1))
	if !ok {
		L.ArgError(1, "string or buffer expected")
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		return pushError(L, err)
	}
	return pushWorkbook(L, f)
}

func xlsxReadSheet(L *lua.LState) int {
	filePath := L.CheckString(1)
	sheet := ""
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		sheet = L.CheckString(2)
	}
	headersMode := false
	if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
		headersMode = lua.LVAsBool(L.CheckTable(3).RawGetString("headers"))
	}

	f, err := excelize.OpenFile(filePath)
	if err != nil {
		return pushError(L, err)
	}
	defer f.Close()

	if sheet == "" {
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return pushError(L, errors.New("workbook has no sheets"))
		}
		sheet = sheets[0]
	}
	return getRowsLua(L, f, sheet, headersMode)
}

func xlsxWriteSheet(L *lua.LState) int {
	filePath := L.CheckString(1)
	rowsTbl := L.CheckTable(2)
	var opts *lua.LTable
	sheet := "Sheet1"
	if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
		opts = L.CheckTable(3)
		if sv := opts.RawGetString("sheet"); sv != lua.LNil {
			sheet = sv.String()
		}
	}

	f := excelize.NewFile()
	defer f.Close()

	if sheet != "Sheet1" {
		if err := f.SetSheetName("Sheet1", sheet); err != nil {
			return pushError(L, err)
		}
	}
	if err := writeRowsToSheet(f, sheet, rowsTbl, opts); err != nil {
		return pushError(L, err)
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return pushError(L, err)
	}
	if err := f.SaveAs(filePath); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func registerWorkbookMT(L *lua.LState) {
	mt := L.NewTypeMetatable(workbookMT)
	methods := L.NewTable()

	L.SetField(methods, "sheets", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		list := h.file.GetSheetList()
		tbl := L.CreateTable(len(list), 0)
		for i, name := range list {
			tbl.RawSetInt(i+1, lua.LString(name))
		}
		L.Push(tbl)
		return 1
	}))
	L.SetField(methods, "new_sheet", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		idx, err := h.file.NewSheet(L.CheckString(2))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LNumber(idx + 1))
		return 1
	}))
	L.SetField(methods, "delete_sheet", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		if err := h.file.DeleteSheet(L.CheckString(2)); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "rename_sheet", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		if err := h.file.SetSheetName(L.CheckString(2), L.CheckString(3)); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "set_active_sheet", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		var idx int
		switch v := L.CheckAny(2).(type) {
		case lua.LNumber:
			idx = int(v) - 1
		case lua.LString:
			var err error
			idx, err = h.file.GetSheetIndex(string(v))
			if err != nil {
				return pushError(L, err)
			}
			if idx < 0 {
				return pushError(L, fmt.Errorf("sheet not found: %s", string(v)))
			}
		default:
			L.ArgError(2, "sheet name or 1-based index expected")
		}
		h.file.SetActiveSheet(idx)
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "set_cell", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		if err := h.file.SetCellValue(L.CheckString(2), L.CheckString(3), luaCellValue(L.CheckAny(4))); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "get_cell", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		val, err := h.file.GetCellValue(L.CheckString(2), L.CheckString(3))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LString(val))
		return 1
	}))
	L.SetField(methods, "set_formula", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		if err := h.file.SetCellFormula(L.CheckString(2), L.CheckString(3), L.CheckString(4)); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "get_formula", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		val, err := h.file.GetCellFormula(L.CheckString(2), L.CheckString(3))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LString(val))
		return 1
	}))
	L.SetField(methods, "calc_cell", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		val, err := h.file.CalcCellValue(L.CheckString(2), L.CheckString(3))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LString(val))
		return 1
	}))
	L.SetField(methods, "get_rows", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		sheet := L.CheckString(2)
		headersMode := false
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			headersMode = lua.LVAsBool(L.CheckTable(3).RawGetString("headers"))
		}
		return getRowsLua(L, h.file, sheet, headersMode)
	}))
	L.SetField(methods, "set_row", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		sheet := L.CheckString(2)
		rowNum := L.CheckInt(3)
		valsTbl := L.CheckTable(4)
		n := valsTbl.Len()
		for c := 1; c <= n; c++ {
			cell, err := excelize.CoordinatesToCellName(c, rowNum)
			if err != nil {
				return pushError(L, err)
			}
			if err := h.file.SetCellValue(sheet, cell, luaCellValue(valsTbl.RawGetInt(c))); err != nil {
				return pushError(L, err)
			}
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "write_rows", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		sheet := L.CheckString(2)
		rowsTbl := L.CheckTable(3)
		var opts *lua.LTable
		if L.GetTop() >= 4 && L.Get(4) != lua.LNil {
			opts = L.CheckTable(4)
		}
		if err := writeRowsToSheet(h.file, sheet, rowsTbl, opts); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "set_col_width", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		if err := h.file.SetColWidth(L.CheckString(2), L.CheckString(3), L.CheckString(4), float64(L.CheckNumber(5))); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "save", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		dst := L.CheckString(2)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return pushError(L, err)
		}
		if err := h.file.SaveAs(dst); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "to_bytes", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if h.closed {
			return pushError(L, errors.New("workbook is closed"))
		}
		buf, err := h.file.WriteToBuffer()
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LString(buf.String()))
		return 1
	}))
	L.SetField(methods, "close", L.NewFunction(func(L *lua.LState) int {
		h := checkWorkbook(L)
		if err := h.close(); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))

	L.SetField(mt, "__index", methods)
}
