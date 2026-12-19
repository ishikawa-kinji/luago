package stdlib

import (
	"fmt"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

func patchOS(L *lua.LState) {
	mod, ok := L.GetGlobal("os").(*lua.LTable)
	if !ok {
		return
	}

	mod.RawSetString("date", L.NewFunction(osDate))
	mod.RawSetString("time", L.NewFunction(osTime))
	mod.RawSetString("execute", L.NewFunction(osExecute))
	mod.RawSetString("setlocale", L.NewFunction(osSetLocale))
}

func osDate(L *lua.LState) int {
	cfmt := L.OptString(1, "%c")
	t := time.Now()
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		t = time.Unix(L.CheckInt64(2), 0)
	}

	if strings.HasPrefix(cfmt, "!") {
		cfmt = cfmt[1:]
		t = t.UTC()
	}

	if cfmt == "*t" {
		ret := L.NewTable()
		ret.RawSetString("year", lua.LNumber(t.Year()))
		ret.RawSetString("month", lua.LNumber(t.Month()))
		ret.RawSetString("day", lua.LNumber(t.Day()))
		ret.RawSetString("hour", lua.LNumber(t.Hour()))
		ret.RawSetString("min", lua.LNumber(t.Minute()))
		ret.RawSetString("sec", lua.LNumber(t.Second()))
		ret.RawSetString("wday", lua.LNumber(int(t.Weekday())+1))
		ret.RawSetString("yday", lua.LNumber(t.YearDay()))
		ret.RawSetString("isdst", lua.LBool(t.IsDST()))
		L.Push(ret)
		return 1
	}

	L.Push(lua.LString(formatStrftime(t, cfmt)))
	return 1
}

func formatStrftime(t time.Time, format string) string {
	var b strings.Builder
	n := len(format)
	for i := 0; i < n; i++ {
		if format[i] != '%' {
			b.WriteByte(format[i])
			continue
		}
		if i+1 >= n {
			b.WriteByte('%')
			break
		}
		i++
		switch format[i] {
		case 'a':
			b.WriteString(t.Format("Mon"))
		case 'A':
			b.WriteString(t.Format("Monday"))
		case 'b', 'h':
			b.WriteString(t.Format("Jan"))
		case 'B':
			b.WriteString(t.Format("January"))
		case 'c':
			b.WriteString(t.Format("Mon Jan _2 15:04:05 2006"))
		case 'C':
			fmt.Fprintf(&b, "%02d", t.Year()/100)
		case 'd':
			b.WriteString(t.Format("02"))
		case 'D':
			b.WriteString(t.Format("01/02/06"))
		case 'e':
			b.WriteString(t.Format("_2"))
		case 'F':
			b.WriteString(t.Format("2006-01-02"))
		case 'H':
			b.WriteString(t.Format("15"))
		case 'I':
			b.WriteString(t.Format("03"))
		case 'j':
			fmt.Fprintf(&b, "%03d", t.YearDay())
		case 'm':
			b.WriteString(t.Format("01"))
		case 'M':
			b.WriteString(t.Format("04"))
		case 'n':
			b.WriteByte('\n')
		case 'p':
			b.WriteString(t.Format("PM"))
		case 'r':
			b.WriteString(t.Format("03:04:05 PM"))
		case 'R':
			b.WriteString(t.Format("15:04"))
		case 'S':
			b.WriteString(t.Format("05"))
		case 't':
			b.WriteByte('\t')
		case 'T', 'X':
			b.WriteString(t.Format("15:04:05"))
		case 'u':
			wd := int(t.Weekday())
			if wd == 0 {
				wd = 7
			}
			fmt.Fprintf(&b, "%d", wd)
		case 'U':
			yday := t.YearDay() - 1
			wd := int(t.Weekday())
			week := (yday + 7 - wd) / 7
			fmt.Fprintf(&b, "%02d", week)
		case 'w':
			fmt.Fprintf(&b, "%d", int(t.Weekday()))
		case 'W':
			yday := t.YearDay() - 1
			wd := (int(t.Weekday()) + 6) % 7 // Monday = 0
			week := (yday + 7 - wd) / 7
			fmt.Fprintf(&b, "%02d", week)
		case 'x':
			b.WriteString(t.Format("01/02/06"))
		case 'y':
			b.WriteString(t.Format("06"))
		case 'Y':
			b.WriteString(t.Format("2006"))
		case 'z':
			b.WriteString(t.Format("-0700"))
		case 'Z':
			b.WriteString(t.Format("MST"))
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(format[i])
		}
	}
	return b.String()
}

func requiredTimeField(L *lua.LState, tbl *lua.LTable, key string) int {
	v := tbl.RawGetString(key)
	if v == lua.LNil {
		L.RaiseError("field '%s' missing in date table", key)
	}
	if num, ok := v.(lua.LNumber); ok {
		return int(num)
	}
	if str, ok := v.(lua.LString); ok {
		if num, ok2 := parseLuaNumber(string(str)); ok2 {
			return int(num)
		}
	}
	L.RaiseError("field '%s' is not an integer", key)
	return 0
}

func optionalTimeField(tbl *lua.LTable, key string, def int) int {
	v := tbl.RawGetString(key)
	if num, ok := v.(lua.LNumber); ok {
		return int(num)
	}
	if str, ok := v.(lua.LString); ok {
		if num, ok2 := parseLuaNumber(string(str)); ok2 {
			return int(num)
		}
	}
	return def
}

func osTime(L *lua.LState) int {
	if L.GetTop() == 0 || L.Get(1) == lua.LNil {
		L.Push(lua.LNumber(time.Now().Unix()))
		return 1
	}
	tbl := L.CheckTable(1)
	year := requiredTimeField(L, tbl, "year")
	month := requiredTimeField(L, tbl, "month")
	day := requiredTimeField(L, tbl, "day")
	hour := optionalTimeField(tbl, "hour", 12)
	min := optionalTimeField(tbl, "min", 0)
	sec := optionalTimeField(tbl, "sec", 0)

	t := time.Date(year, time.Month(month), day, hour, min, sec, 0, time.Local)
	L.Push(lua.LNumber(t.Unix()))
	return 1
}

func osExecute(L *lua.LState) int {
	if L.GetTop() == 0 || L.Get(1) == lua.LNil {
		L.Push(lua.LNumber(1))
		return 1
	}
	cmdStr := L.CheckString(1)

	var cmd *exec.Cmd
	if goruntime.GOOS == "windows" {
		shell := os.Getenv("COMSPEC")
		if shell == "" {
			shell = "cmd.exe"
		}
		cmd = exec.Command(shell, "/c", cmdStr)
	} else {
		cmd = exec.Command("/bin/sh", "-c", cmdStr)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err == nil {
		L.Push(lua.LNumber(0))
		return 1
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		L.Push(lua.LNumber(exitErr.ExitCode()))
		return 1
	}
	L.Push(lua.LNumber(1))
	return 1
}

var localeCategories = []string{"all", "collate", "ctype", "monetary", "numeric", "time"}

func osSetLocale(L *lua.LState) int {
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		L.CheckOption(2, localeCategories)
	}
	if L.GetTop() == 0 || L.Get(1) == lua.LNil {
		L.Push(lua.LString("C"))
		return 1
	}
	loc := L.CheckString(1)
	if loc == "" || loc == "C" || loc == "POSIX" {
		L.Push(lua.LString("C"))
		return 1
	}
	L.Push(lua.LNil)
	return 1
}
