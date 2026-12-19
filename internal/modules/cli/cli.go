package cli

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

var ansiCodes = map[string]string{
	"reset":     "0",
	"bold":      "1",
	"dim":       "2",
	"underline": "4",
	"black":     "30",
	"red":       "31",
	"green":     "32",
	"yellow":    "33",
	"blue":      "34",
	"magenta":   "35",
	"cyan":      "36",
	"white":     "37",
	"gray":      "90",
}

// Loader returns the Lua module loader for `require("cli")`.
func Loader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "parse", L.NewFunction(cliParse))
		L.SetField(mod, "usage", L.NewFunction(cliUsage))
		L.SetField(mod, "color", L.NewFunction(cliColor))
		L.SetField(mod, "strip_ansi", L.NewFunction(cliStripANSI))
		L.SetField(mod, "table", L.NewFunction(cliTable))
		L.SetField(mod, "progress_bar", L.NewFunction(cliProgressBar))
		L.SetField(mod, "prompt", L.NewFunction(cliPrompt))
		L.SetField(mod, "confirm", L.NewFunction(cliConfirm))
		L.Push(mod)
		return 1
	}
}

type flagSpec struct {
	name        string
	short       string
	typ         string
	defVal      lua.LValue
	hasDefault  bool
	required    bool
	description string
}

type cliSpec struct {
	name        string
	description string
	usage       string
	flags       []flagSpec
}

func readSpec(L *lua.LState, idx int) cliSpec {
	var spec cliSpec
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return spec
	}
	tbl := L.CheckTable(idx)
	if v := tbl.RawGetString("name"); v != lua.LNil {
		spec.name = v.String()
	}
	if v := tbl.RawGetString("description"); v != lua.LNil {
		spec.description = v.String()
	}
	if v := tbl.RawGetString("usage"); v != lua.LNil {
		spec.usage = v.String()
	}
	if ft, ok := tbl.RawGetString("flags").(*lua.LTable); ok {
		n := ft.Len()
		for i := 1; i <= n; i++ {
			item, ok := ft.RawGetInt(i).(*lua.LTable)
			if !ok {
				continue
			}
			fs := flagSpec{
				name: item.RawGetString("name").String(),
				typ:  "string",
			}
			if sv := item.RawGetString("short"); sv != lua.LNil {
				fs.short = sv.String()
			}
			if tv := item.RawGetString("type"); tv != lua.LNil {
				fs.typ = strings.ToLower(tv.String())
			}
			if dv := item.RawGetString("default"); dv != lua.LNil {
				fs.defVal = dv
				fs.hasDefault = true
			}
			fs.required = lua.LVAsBool(item.RawGetString("required"))
			if desc := item.RawGetString("description"); desc != lua.LNil {
				fs.description = desc.String()
			}
			spec.flags = append(spec.flags, fs)
		}
	}
	return spec
}

func formatUsage(spec cliSpec) string {
	var b strings.Builder
	name := spec.name
	if name == "" {
		name = "script.lua"
	}
	if spec.usage != "" {
		fmt.Fprintf(&b, "Nutzung: %s\n", spec.usage)
	} else {
		fmt.Fprintf(&b, "Nutzung: %s [optionen]\n", name)
	}
	if spec.description != "" {
		fmt.Fprintf(&b, "%s\n", spec.description)
	}
	if len(spec.flags) > 0 {
		b.WriteString("\nOptionen:\n")
		for _, f := range spec.flags {
			var label string
			if f.short != "" {
				label = fmt.Sprintf("-%s, --%s", f.short, f.name)
			} else {
				label = fmt.Sprintf("    --%s", f.name)
			}
			if f.typ != "bool" {
				label += " <" + f.typ + ">"
			}
			fmt.Fprintf(&b, "  %-24s %s", label, f.description)
			if f.hasDefault {
				fmt.Fprintf(&b, " (Standard: %s)", f.defVal.String())
			} else if f.required {
				b.WriteString(" (Pflicht)")
			}
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "  %-24s Diese Hilfe anzeigen\n", "-h, --help")
	}
	return b.String()
}

func convertFlagValue(fs flagSpec, raw string) (lua.LValue, error) {
	switch fs.typ {
	case "bool":
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			return lua.LTrue, nil
		case "0", "false", "no", "off":
			return lua.LFalse, nil
		default:
			return nil, fmt.Errorf("flag --%s expects bool, got %q", fs.name, raw)
		}
	case "int":
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("flag --%s expects int, got %q", fs.name, raw)
		}
		return lua.LNumber(n), nil
	case "number", "float":
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("flag --%s expects number, got %q", fs.name, raw)
		}
		return lua.LNumber(n), nil
	default:
		return lua.LString(raw), nil
	}
}

func cliUsage(L *lua.LState) int {
	spec := readSpec(L, 1)
	L.Push(lua.LString(formatUsage(spec)))
	return 1
}

func cliParse(L *lua.LState) int {
	argvTbl := L.CheckTable(1)
	spec := readSpec(L, 2)
	usage := formatUsage(spec)

	nArgs := argvTbl.Len()
	argv := make([]string, nArgs)
	for i := 0; i < nArgs; i++ {
		argv[i] = argvTbl.RawGetInt(i + 1).String()
	}

	byLong := make(map[string]*flagSpec, len(spec.flags))
	byShort := make(map[string]*flagSpec, len(spec.flags))
	for i := range spec.flags {
		fs := &spec.flags[i]
		byLong[fs.name] = fs
		if fs.short != "" {
			byShort[fs.short] = fs
		}
	}

	values := make(map[string]lua.LValue, len(spec.flags))
	seen := make(map[string]bool, len(spec.flags))
	for _, fs := range spec.flags {
		if fs.hasDefault {
			values[fs.name] = fs.defVal
		} else if fs.typ == "bool" {
			values[fs.name] = lua.LFalse
		}
	}

	var positional []string
	showHelp := false

	fail := func(msg string) int {
		L.Push(lua.LNil)
		L.Push(lua.LString(msg))
		L.Push(lua.LString(usage))
		return 3
	}

	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			positional = append(positional, argv[i+1:]...)
			break
		}
		if arg == "-h" || arg == "--help" {
			showHelp = true
			continue
		}

		if strings.HasPrefix(arg, "--") {
			raw := strings.TrimPrefix(arg, "--")
			name, val, hasEq := strings.Cut(raw, "=")
			if strings.HasPrefix(name, "no-") {
				base := strings.TrimPrefix(name, "no-")
				if fs, ok := byLong[base]; ok && fs.typ == "bool" {
					values[fs.name] = lua.LFalse
					seen[fs.name] = true
					continue
				}
			}
			fs, ok := byLong[name]
			if !ok {
				return fail(fmt.Sprintf("unknown flag: --%s", name))
			}
			if fs.typ == "bool" && !hasEq {
				values[fs.name] = lua.LTrue
				seen[fs.name] = true
				continue
			}
			if !hasEq {
				if i+1 >= len(argv) {
					return fail(fmt.Sprintf("flag --%s requires a value", fs.name))
				}
				i++
				val = argv[i]
			}
			lv, err := convertFlagValue(*fs, val)
			if err != nil {
				return fail(err.Error())
			}
			values[fs.name] = lv
			seen[fs.name] = true
			continue
		}

		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			raw := strings.TrimPrefix(arg, "-")
			short, val, hasEq := strings.Cut(raw, "=")
			fs, ok := byShort[short]
			if !ok {
				return fail(fmt.Sprintf("unknown flag: -%s", short))
			}
			if fs.typ == "bool" && !hasEq {
				values[fs.name] = lua.LTrue
				seen[fs.name] = true
				continue
			}
			if !hasEq {
				if i+1 >= len(argv) {
					return fail(fmt.Sprintf("flag -%s requires a value", fs.short))
				}
				i++
				val = argv[i]
			}
			lv, err := convertFlagValue(*fs, val)
			if err != nil {
				return fail(err.Error())
			}
			values[fs.name] = lv
			seen[fs.name] = true
			continue
		}

		positional = append(positional, arg)
	}

	if !showHelp {
		for _, fs := range spec.flags {
			if fs.required && !seen[fs.name] && !fs.hasDefault {
				return fail(fmt.Sprintf("missing required flag: --%s", fs.name))
			}
		}
	}

	flagsTbl := L.CreateTable(0, len(values))
	for k, v := range values {
		flagsTbl.RawSetString(k, v)
	}
	argsTbl := L.CreateTable(len(positional), 0)
	for i, p := range positional {
		argsTbl.RawSetInt(i+1, lua.LString(p))
	}

	res := L.NewTable()
	res.RawSetString("flags", flagsTbl)
	res.RawSetString("args", argsTbl)
	res.RawSetString("help", lua.LBool(showHelp))
	res.RawSetString("usage", lua.LString(usage))
	L.Push(res)
	return 1
}

func cliColor(L *lua.LState) int {
	text := L.CheckString(1)
	style := L.OptString(2, "")
	if style == "" || os.Getenv("NO_COLOR") != "" {
		L.Push(lua.LString(text))
		return 1
	}

	var codes []string
	for _, part := range strings.Split(style, ",") {
		p := strings.TrimSpace(strings.ToLower(part))
		if code, ok := ansiCodes[p]; ok {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		L.Push(lua.LString(text))
		return 1
	}
	L.Push(lua.LString("\x1b[" + strings.Join(codes, ";") + "m" + text + "\x1b[0m"))
	return 1
}

func cliStripANSI(L *lua.LState) int {
	L.Push(lua.LString(ansiRE.ReplaceAllString(L.CheckString(1), "")))
	return 1
}

func visibleWidth(s string) int {
	return utf8.RuneCountInString(ansiRE.ReplaceAllString(s, ""))
}

func padRight(s string, width int) string {
	vw := visibleWidth(s)
	if vw >= width {
		return s
	}
	return s + strings.Repeat(" ", width-vw)
}

func cliTable(L *lua.LState) int {
	headersTbl := L.CheckTable(1)
	rowsTbl := L.CheckTable(2)
	padding := 2
	border := "simple"

	if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
		opts := L.CheckTable(3)
		if p, ok := opts.RawGetString("padding").(lua.LNumber); ok && p >= 0 {
			padding = int(p)
		}
		if b := opts.RawGetString("border"); b != lua.LNil {
			border = strings.ToLower(b.String())
		}
	}

	nCols := headersTbl.Len()
	headers := make([]string, nCols)
	widths := make([]int, nCols)
	for c := 0; c < nCols; c++ {
		headers[c] = headersTbl.RawGetInt(c + 1).String()
		if w := visibleWidth(headers[c]); w > widths[c] {
			widths[c] = w
		}
	}

	nRows := rowsTbl.Len()
	rows := make([][]string, nRows)
	for r := 0; r < nRows; r++ {
		row := make([]string, nCols)
		if rt, ok := rowsTbl.RawGetInt(r + 1).(*lua.LTable); ok {
			for c := 0; c < nCols; c++ {
				v := rt.RawGetInt(c + 1)
				if v != lua.LNil {
					row[c] = v.String()
				}
				if w := visibleWidth(row[c]); w > widths[c] {
					widths[c] = w
				}
			}
		}
		rows[r] = row
	}

	sep := strings.Repeat(" ", padding)
	var b strings.Builder

	writeRow := func(cells []string) {
		if border == "ascii" {
			b.WriteString("| ")
			for c, cell := range cells {
				if c > 0 {
					b.WriteString(" | ")
				}
				b.WriteString(padRight(cell, widths[c]))
			}
			b.WriteString(" |\n")
			return
		}
		for c, cell := range cells {
			if c > 0 {
				b.WriteString(sep)
			}
			b.WriteString(padRight(cell, widths[c]))
		}
		b.WriteByte('\n')
	}

	writeRule := func() {
		if border == "none" {
			return
		}
		if border == "ascii" {
			b.WriteByte('+')
			for _, w := range widths {
				b.WriteString(strings.Repeat("-", w+2))
				b.WriteByte('+')
			}
			b.WriteByte('\n')
			return
		}
		total := 0
		for c, w := range widths {
			total += w
			if c > 0 {
				total += padding
			}
		}
		b.WriteString(strings.Repeat("-", total))
		b.WriteByte('\n')
	}

	if border == "ascii" {
		writeRule()
	}
	writeRow(headers)
	writeRule()
	for _, row := range rows {
		writeRow(row)
	}
	if border == "ascii" {
		writeRule()
	}

	L.Push(lua.LString(strings.TrimSuffix(b.String(), "\n")))
	return 1
}

func cliProgressBar(L *lua.LState) int {
	current := float64(L.CheckNumber(1))
	total := float64(L.CheckNumber(2))
	width := L.OptInt(3, 20)
	if width < 4 {
		width = 4
	}
	frac := 0.0
	if total > 0 {
		frac = current / total
	}
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	filled := int(frac*float64(width) + 0.5)
	bar := "[" + strings.Repeat("#", filled) + strings.Repeat(".", width-filled) + "]"
	out := fmt.Sprintf("%s %3d%% (%g/%g)", bar, int(frac*100+0.5), current, total)
	L.Push(lua.LString(out))
	return 1
}

func cliPrompt(L *lua.LState) int {
	question := L.CheckString(1)
	def := L.OptString(2, "")
	if def != "" {
		fmt.Printf("%s [%s]: ", question, def)
	} else {
		fmt.Printf("%s: ", question)
	}
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		L.Push(lua.LString(def))
		return 1
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		trimmed = def
	}
	L.Push(lua.LString(trimmed))
	return 1
}

func cliConfirm(L *lua.LState) int {
	question := L.CheckString(1)
	def := L.OptBool(2, false)
	hint := "[j/N]"
	if def {
		hint = "[J/n]"
	}
	fmt.Printf("%s %s ", question, hint)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		L.Push(lua.LBool(def))
		return 1
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	switch ans {
	case "j", "ja", "y", "yes":
		L.Push(lua.LTrue)
	case "n", "nein", "no":
		L.Push(lua.LFalse)
	default:
		L.Push(lua.LBool(def))
	}
	return 1
}
