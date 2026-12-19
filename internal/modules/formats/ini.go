package formats

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// INILoader returns the Lua module loader for `require("ini")` (including `.env` helpers).
func INILoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "decode", L.NewFunction(iniDecode))
		L.SetField(mod, "encode", L.NewFunction(iniEncode))
		L.SetField(mod, "read_file", L.NewFunction(iniReadFile))
		L.SetField(mod, "write_file", L.NewFunction(iniWriteFile))
		L.SetField(mod, "parse_dotenv", L.NewFunction(iniParseDotenv))
		L.SetField(mod, "load_dotenv", L.NewFunction(iniLoadDotenv))
		L.Push(mod)
		return 1
	}
}

func unescapeDoubleQuoted(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte('\\')
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func parseConfigValue(raw string, allowSemicolonComment bool) string {
	s := strings.TrimSpace(raw)
	if len(s) == 0 {
		return ""
	}
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		for i := 1; i < len(s); i++ {
			if quote == '"' && s[i] == '\\' {
				i++
				continue
			}
			if s[i] == quote {
				inner := s[1:i]
				if quote == '"' {
					return unescapeDoubleQuoted(inner)
				}
				return inner
			}
		}
		return s[1:]
	}

	// Strip inline comments outside quotes.
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '#' || (allowSemicolonComment && ch == ';') {
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}

func convertINIType(L *lua.LState, val string, parseTypes bool) lua.LValue {
	if !parseTypes {
		return lua.LString(val)
	}
	lower := strings.ToLower(val)
	if lower == "true" {
		return lua.LTrue
	}
	if lower == "false" {
		return lua.LFalse
	}
	if num, err := strconv.ParseFloat(val, 64); err == nil {
		return lua.LNumber(num)
	}
	return lua.LString(val)
}

func decodeINIBytes(L *lua.LState, raw []byte, parseTypes bool) (*lua.LTable, error) {
	root := L.NewTable()
	current := root

	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for lineIdx, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			end := strings.IndexByte(trimmed, ']')
			if end < 0 {
				return nil, fmt.Errorf("ini line %d: unclosed section header %q", lineIdx+1, trimmed)
			}
			section := strings.TrimSpace(trimmed[1:end])
			if section == "" {
				return nil, fmt.Errorf("ini line %d: empty section name", lineIdx+1)
			}
			existing, ok := root.RawGetString(section).(*lua.LTable)
			if !ok {
				existing = L.NewTable()
				root.RawSetString(section, existing)
			}
			current = existing
			continue
		}

		sepIdx := strings.IndexByte(trimmed, '=')
		if sepIdx < 0 {
			sepIdx = strings.IndexByte(trimmed, ':')
		}
		if sepIdx < 0 {
			return nil, fmt.Errorf("ini line %d: expected key=value pair, got %q", lineIdx+1, trimmed)
		}
		key := strings.TrimSpace(trimmed[:sepIdx])
		if key == "" {
			return nil, fmt.Errorf("ini line %d: empty key", lineIdx+1)
		}
		valStr := parseConfigValue(trimmed[sepIdx+1:], true)
		current.RawSetString(key, convertINIType(L, valStr, parseTypes))
	}
	return root, nil
}

func readINIDecodeOpts(L *lua.LState, idx int) bool {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return false
	}
	return lua.LVAsBool(L.CheckTable(idx).RawGetString("parse_types"))
}

func iniDecode(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	tbl, err := decodeINIBytes(L, raw, readINIDecodeOpts(L, 2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(tbl)
	return 1
}

func iniReadFile(L *lua.LState) int {
	raw, err := os.ReadFile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	tbl, err := decodeINIBytes(L, raw, readINIDecodeOpts(L, 2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(tbl)
	return 1
}

func formatINIValue(val lua.LValue) string {
	s := val.String()
	needsQuote := strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") ||
		strings.ContainsAny(s, "#;\r\n\t\"")
	if !needsQuote {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

func encodeINITable(tbl *lua.LTable) string {
	var topKeys []string
	var sections []string

	tbl.ForEach(func(k, v lua.LValue) {
		if _, isTbl := v.(*lua.LTable); isTbl {
			sections = append(sections, k.String())
		} else {
			topKeys = append(topKeys, k.String())
		}
	})
	sort.Strings(topKeys)
	sort.Strings(sections)

	var b strings.Builder
	for _, k := range topKeys {
		b.WriteString(k)
		b.WriteString(" = ")
		b.WriteString(formatINIValue(tbl.RawGetString(k)))
		b.WriteByte('\n')
	}

	for _, sec := range sections {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteByte('[')
		b.WriteString(sec)
		b.WriteString("]\n")

		secTbl := tbl.RawGetString(sec).(*lua.LTable)
		var keys []string
		secTbl.ForEach(func(k, _ lua.LValue) {
			keys = append(keys, k.String())
		})
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString(k)
			b.WriteString(" = ")
			b.WriteString(formatINIValue(secTbl.RawGetString(k)))
			b.WriteByte('\n')
		}
	}

	return b.String()
}

func iniEncode(L *lua.LState) int {
	tbl := L.CheckTable(1)
	L.Push(lua.LString(encodeINITable(tbl)))
	return 1
}

func iniWriteFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	tbl := L.CheckTable(2)
	if err := os.WriteFile(filePath, []byte(encodeINITable(tbl)), 0o644); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func parseDotenvBytes(raw []byte) (map[string]string, error) {
	out := make(map[string]string)
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for lineIdx, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "export ") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "export "))
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq < 0 {
			return nil, fmt.Errorf("dotenv line %d: expected KEY=VALUE, got %q", lineIdx+1, trimmed)
		}
		key := strings.TrimSpace(trimmed[:eq])
		if key == "" {
			return nil, fmt.Errorf("dotenv line %d: empty key", lineIdx+1)
		}
		val := parseConfigValue(trimmed[eq+1:], false)
		out[key] = val
	}
	return out, nil
}

func iniParseDotenv(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	envMap, err := parseDotenvBytes(raw)
	if err != nil {
		return pushError(L, err)
	}
	tbl := L.CreateTable(0, len(envMap))
	for k, v := range envMap {
		tbl.RawSetString(k, lua.LString(v))
	}
	L.Push(tbl)
	return 1
}

func iniLoadDotenv(L *lua.LState) int {
	filePath := L.CheckString(1)
	override := false
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		override = lua.LVAsBool(L.CheckTable(2).RawGetString("override"))
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		return pushError(L, err)
	}
	envMap, err := parseDotenvBytes(raw)
	if err != nil {
		return pushError(L, err)
	}

	tbl := L.CreateTable(0, len(envMap))
	for k, v := range envMap {
		if override {
			if err := os.Setenv(k, v); err != nil {
				return pushError(L, err)
			}
		} else if _, exists := os.LookupEnv(k); !exists {
			if err := os.Setenv(k, v); err != nil {
				return pushError(L, err)
			}
		}
		tbl.RawSetString(k, lua.LString(v))
	}
	L.Push(tbl)
	return 1
}
