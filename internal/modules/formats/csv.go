package formats

import (
	"bytes"
	stdcsv "encoding/csv"
	"fmt"
	"os"
	"sort"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

// CSVLoader returns the Lua module loader for `require("csv")`.
func CSVLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "decode", L.NewFunction(csvDecode))
		L.SetField(mod, "encode", L.NewFunction(csvEncode))
		L.SetField(mod, "read_file", L.NewFunction(csvReadFile))
		L.SetField(mod, "write_file", L.NewFunction(csvWriteFile))
		L.Push(mod)
		return 1
	}
}

type csvDecodeOpts struct {
	delimiter        rune
	comment          rune
	lazyQuotes       bool
	trimLeadingSpace bool
	headers          bool
}

func parseRuneOption(opts *lua.LTable, field string) (rune, bool, error) {
	v := opts.RawGetString(field)
	if v == lua.LNil {
		return 0, false, nil
	}
	s := v.String()
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size <= 1 {
		return 0, false, fmt.Errorf("csv option %q must be a valid single character", field)
	}
	if size != len(s) {
		return 0, false, fmt.Errorf("csv option %q must be a single character, got %q", field, s)
	}
	return r, true, nil
}

func readCSVDecodeOpts(L *lua.LState, idx int) (csvDecodeOpts, error) {
	out := csvDecodeOpts{delimiter: ','}
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return out, nil
	}
	opts := L.CheckTable(idx)
	if d, ok, err := parseRuneOption(opts, "delimiter"); err != nil {
		return out, err
	} else if ok {
		out.delimiter = d
	}
	if c, ok, err := parseRuneOption(opts, "comment"); err != nil {
		return out, err
	} else if ok {
		out.comment = c
	}
	out.lazyQuotes = lua.LVAsBool(opts.RawGetString("lazy_quotes"))
	out.trimLeadingSpace = lua.LVAsBool(opts.RawGetString("trim_leading_space"))
	out.headers = lua.LVAsBool(opts.RawGetString("headers"))
	return out, nil
}

func decodeCSVBytes(L *lua.LState, raw []byte, opts csvDecodeOpts) int {
	r := stdcsv.NewReader(bytes.NewReader(raw))
	r.Comma = opts.delimiter
	r.Comment = opts.comment
	r.LazyQuotes = opts.lazyQuotes
	r.TrimLeadingSpace = opts.trimLeadingSpace
	r.FieldsPerRecord = -1

	records, err := r.ReadAll()
	if err != nil {
		return pushError(L, err)
	}

	if !opts.headers {
		tbl := L.CreateTable(len(records), 0)
		for i, rec := range records {
			row := L.CreateTable(len(rec), 0)
			for j, cell := range rec {
				row.RawSetInt(j+1, lua.LString(cell))
			}
			tbl.RawSetInt(i+1, row)
		}
		L.Push(tbl)
		return 1
	}

	if len(records) == 0 {
		L.Push(L.NewTable())
		L.Push(L.NewTable())
		return 2
	}

	headerRec := records[0]
	headerTbl := L.CreateTable(len(headerRec), 0)
	for i, h := range headerRec {
		headerTbl.RawSetInt(i+1, lua.LString(h))
	}

	rowsTbl := L.CreateTable(len(records)-1, 0)
	for i, rec := range records[1:] {
		row := L.CreateTable(0, len(headerRec))
		for j, h := range headerRec {
			val := ""
			if j < len(rec) {
				val = rec[j]
			}
			row.RawSetString(h, lua.LString(val))
		}
		rowsTbl.RawSetInt(i+1, row)
	}

	L.Push(rowsTbl)
	L.Push(headerTbl)
	return 2
}

func csvDecode(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	opts, err := readCSVDecodeOpts(L, 2)
	if err != nil {
		return pushError(L, err)
	}
	return decodeCSVBytes(L, raw, opts)
}

func csvReadFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	opts, err := readCSVDecodeOpts(L, 2)
	if err != nil {
		return pushError(L, err)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return pushError(L, err)
	}
	return decodeCSVBytes(L, raw, opts)
}

func encodeCSVTable(L *lua.LState, rowsTbl *lua.LTable, optsIdx int) (string, error) {
	delimiter := ','
	crlf := false
	var headers []string
	hasHeaders := false

	if L.GetTop() >= optsIdx && L.Get(optsIdx) != lua.LNil {
		opts := L.CheckTable(optsIdx)
		if d, ok, err := parseRuneOption(opts, "delimiter"); err != nil {
			return "", err
		} else if ok {
			delimiter = d
		}
		crlf = lua.LVAsBool(opts.RawGetString("crlf"))
		if hv := opts.RawGetString("headers"); hv != lua.LNil {
			ht, ok := hv.(*lua.LTable)
			if !ok {
				return "", fmt.Errorf("csv option \"headers\" must be an array table")
			}
			hasHeaders = true
			n := ht.Len()
			headers = make([]string, n)
			for i := 0; i < n; i++ {
				headers[i] = ht.RawGetInt(i + 1).String()
			}
		}
	}

	var buf bytes.Buffer
	w := stdcsv.NewWriter(&buf)
	w.Comma = delimiter
	w.UseCRLF = crlf

	nRows := rowsTbl.Len()
	if nRows == 0 {
		if hasHeaders {
			if err := w.Write(headers); err != nil {
				return "", err
			}
			w.Flush()
			return buf.String(), w.Error()
		}
		return "", nil
	}

	// Infer header mode if headers option was not explicitly provided.
	writeHeaderRow := hasHeaders
	if !hasHeaders {
		if firstRow, ok := rowsTbl.RawGetInt(1).(*lua.LTable); ok {
			isArr, _ := isArrayTable(firstRow)
			if !isArr && firstRow.Len() == 0 {
				var keys []string
				firstRow.ForEach(func(k, _ lua.LValue) {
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

	if writeHeaderRow {
		if err := w.Write(headers); err != nil {
			return "", err
		}
	}

	for i := 1; i <= nRows; i++ {
		rv := rowsTbl.RawGetInt(i)
		rt, ok := rv.(*lua.LTable)
		if !ok {
			return "", fmt.Errorf("csv row #%d must be a table", i)
		}

		if hasHeaders {
			isArr, _ := isArrayTable(rt)
			rec := make([]string, len(headers))
			for j, h := range headers {
				var cell lua.LValue
				if isArr {
					cell = rt.RawGetInt(j + 1)
				} else {
					cell = rt.RawGetString(h)
				}
				if cell != lua.LNil {
					rec[j] = cell.String()
				}
			}
			if err := w.Write(rec); err != nil {
				return "", err
			}
		} else {
			nCols := rt.Len()
			rec := make([]string, nCols)
			for j := 0; j < nCols; j++ {
				cell := rt.RawGetInt(j + 1)
				if cell != lua.LNil {
					rec[j] = cell.String()
				}
			}
			if err := w.Write(rec); err != nil {
				return "", err
			}
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func csvEncode(L *lua.LState) int {
	rows := L.CheckTable(1)
	out, err := encodeCSVTable(L, rows, 2)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(out))
	return 1
}

func csvWriteFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	rows := L.CheckTable(2)
	out, err := encodeCSVTable(L, rows, 3)
	if err != nil {
		return pushError(L, err)
	}
	if err := os.WriteFile(filePath, []byte(out), 0o644); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}
