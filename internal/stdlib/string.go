package stdlib

import (
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

func patchString(L *lua.LState) {
	mod, ok := L.GetGlobal("string").(*lua.LTable)
	if !ok {
		return
	}

	mod.RawSetString("byte", L.NewFunction(strByte))
	mod.RawSetString("char", L.NewFunction(strChar))
	mod.RawSetString("format", L.NewFunction(luaFormat))
}

func strByte(L *lua.LState) int {
	str := L.CheckString(1)
	n := len(str)
	i := L.OptInt(2, 1)
	j := L.OptInt(3, i)

	if i < 0 {
		i = n + i + 1
	}
	if j < 0 {
		j = n + j + 1
	}
	if i < 1 {
		i = 1
	}
	if j > n {
		j = n
	}
	if i > j {
		return 0
	}

	count := j - i + 1
	for k := i; k <= j; k++ {
		L.Push(lua.LNumber(str[k-1]))
	}
	return count
}

func strChar(L *lua.LState) int {
	n := L.GetTop()
	buf := make([]byte, n)
	for i := 1; i <= n; i++ {
		c := L.CheckInt(i)
		if c < 0 || c > 255 {
			L.ArgError(i, "invalid value")
		}
		buf[i-1] = byte(c)
	}
	L.Push(lua.LString(string(buf)))
	return 1
}

func luaQuoteString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString("\\\n")
		case '\r':
			b.WriteString(`\r`)
		case 0:
			b.WriteString(`\000`)
		default:
			if c < 0x20 || c == 0x7f {
				fmt.Fprintf(&b, "\\%03d", c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func isFormatFlag(c byte) bool {
	return c == '-' || c == '+' || c == ' ' || c == '#' || c == '0'
}

func stripSignFlags(flags string) string {
	var b strings.Builder
	for i := 0; i < len(flags); i++ {
		if flags[i] != '+' && flags[i] != ' ' {
			b.WriteByte(flags[i])
		}
	}
	return b.String()
}

func luaFormat(L *lua.LState) int {
	fmtStr := L.CheckString(1)
	top := L.GetTop()
	argIdx := 1

	var out strings.Builder
	n := len(fmtStr)
	for i := 0; i < n; {
		if fmtStr[i] != '%' {
			out.WriteByte(fmtStr[i])
			i++
			continue
		}
		i++
		if i >= n {
			L.RaiseError("invalid option '%%' to 'format'")
		}
		if fmtStr[i] == '%' {
			out.WriteByte('%')
			i++
			continue
		}

		// Parse flags
		flagStart := i
		for i < n && isFormatFlag(fmtStr[i]) {
			i++
		}
		flags := fmtStr[flagStart:i]

		// Parse width
		widthStart := i
		for i < n && fmtStr[i] >= '0' && fmtStr[i] <= '9' {
			i++
		}
		width := fmtStr[widthStart:i]

		// Parse precision
		prec := ""
		if i < n && fmtStr[i] == '.' {
			precStart := i
			i++
			for i < n && fmtStr[i] >= '0' && fmtStr[i] <= '9' {
				i++
			}
			prec = fmtStr[precStart:i]
		}

		if i >= n {
			L.RaiseError("invalid option '%%' to 'format'")
		}
		spec := fmtStr[i]
		i++

		argIdx++
		if argIdx > top {
			L.ArgError(argIdx, "no value")
		}

		switch spec {
		case 'c':
			v := L.CheckInt(argIdx)
			ch := byte(v)
			if width == "" {
				out.WriteByte(ch)
			} else {
				w := 0
				for k := 0; k < len(width); k++ {
					w = w*10 + int(width[k]-'0')
				}
				pad := w - 1
				leftAlign := strings.ContainsRune(flags, '-')
				if !leftAlign {
					for k := 0; k < pad; k++ {
						out.WriteByte(' ')
					}
				}
				out.WriteByte(ch)
				if leftAlign {
					for k := 0; k < pad; k++ {
						out.WriteByte(' ')
					}
				}
			}
		case 'd', 'i':
			v := int64(L.CheckNumber(argIdx))
			fmt.Fprintf(&out, "%"+flags+width+prec+"d", v)
		case 'u':
			v := uint64(int64(L.CheckNumber(argIdx)))
			fmt.Fprintf(&out, "%"+stripSignFlags(flags)+width+prec+"d", v)
		case 'o', 'x', 'X':
			v := uint64(int64(L.CheckNumber(argIdx)))
			fmt.Fprintf(&out, "%"+flags+width+prec+string(spec), v)
		case 'e', 'E', 'f', 'g', 'G':
			v := float64(L.CheckNumber(argIdx))
			fmt.Fprintf(&out, "%"+flags+width+prec+string(spec), v)
		case 'q':
			if flags != "" || width != "" || prec != "" {
				L.RaiseError("specifier '%%q' cannot have modifiers")
			}
			s := L.CheckString(argIdx)
			out.WriteString(luaQuoteString(s))
		case 's':
			s := L.ToStringMeta(L.Get(argIdx)).String()
			fmt.Fprintf(&out, "%"+flags+width+prec+"s", s)
		default:
			L.RaiseError("invalid option '%%%c' to 'format'", spec)
		}
	}

	L.Push(lua.LString(out.String()))
	return 1
}
