package ui

import (
	"fmt"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
	"luago/internal/modules/canvas"
	luatime "luago/internal/modules/time"
)

const (
	uiWindowTypeName = "luago.ui.window"
	uiWidgetTypeName = "luago.ui.widget"
)

// Loader returns the Lua module loader for `require("ui")`.
func Loader(loop *eventloop.Loop, timeMgr *luatime.Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		canvas.EnsureMetatable(L)
		backend := newPlatformBackend()
		registerUIWindowMT(L, loop, backend)
		registerUIWidgetMT(L, backend)

		mod := L.NewTable()
		L.SetField(mod, "backend", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LString(backend.Name()))
			return 1
		}))

		L.SetField(mod, "window", L.NewFunction(makeWindow(backend)))
		L.SetField(mod, "run", L.NewFunction(makeRun(loop, timeMgr)))

		// Containers & layout
		L.SetField(mod, "vbox", L.NewFunction(makeContainer(KindVBox)))
		L.SetField(mod, "hbox", L.NewFunction(makeContainer(KindHBox)))
		L.SetField(mod, "spacer", L.NewFunction(makeSpacer))
		L.SetField(mod, "separator", L.NewFunction(makeSeparator))

		// Standard widgets
		L.SetField(mod, "label", L.NewFunction(makeLabel))
		L.SetField(mod, "button", L.NewFunction(makeButton))
		L.SetField(mod, "input", L.NewFunction(makeTextInput(KindInput)))
		L.SetField(mod, "textarea", L.NewFunction(makeTextInput(KindTextarea)))
		L.SetField(mod, "checkbox", L.NewFunction(makeCheckbox))
		L.SetField(mod, "slider", L.NewFunction(makeRangeWidget(KindSlider)))
		L.SetField(mod, "progress", L.NewFunction(makeRangeWidget(KindProgress)))
		dropdownFn := L.NewFunction(makeListWidget(KindDropdown))
		L.SetField(mod, "dropdown", dropdownFn)
		L.SetField(mod, "select", dropdownFn)
		L.SetField(mod, "listbox", L.NewFunction(makeListWidget(KindListbox)))

		// Custom control backed by canvas.Canvas
		L.SetField(mod, "canvas", L.NewFunction(makeCanvasWidget))

		// Native dialogs
		L.SetField(mod, "message_box", L.NewFunction(makeMessageBox(backend)))
		L.SetField(mod, "open_file_dialog", L.NewFunction(makeFileDialog(backend, false)))
		L.SetField(mod, "save_file_dialog", L.NewFunction(makeFileDialog(backend, true)))
		L.SetField(mod, "select_folder_dialog", L.NewFunction(makeFolderDialog(backend)))

		L.Push(mod)
		return 1
	}
}

func pushErr(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func newWidget(kind WidgetKind) *Widget {
	return &Widget{
		Kind:      kind,
		Enabled:   true,
		Visible:   true,
		Callbacks: make(map[string]lua.LValue),
	}
}

func wrapWidget(L *lua.LState, w *Widget) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = w
	L.SetMetatable(ud, L.GetTypeMetatable(uiWidgetTypeName))
	return ud
}

func checkWidget(L *lua.LState, idx int) *Widget {
	ud := L.CheckUserData(idx)
	if w, ok := ud.Value.(*Widget); ok {
		return w
	}
	L.ArgError(idx, "ui widget expected")
	return nil
}

func wrapWindow(L *lua.LState, win *Window) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = win
	L.SetMetatable(ud, L.GetTypeMetatable(uiWindowTypeName))
	return ud
}

func checkWindow(L *lua.LState, idx int) *Window {
	ud := L.CheckUserData(idx)
	if win, ok := ud.Value.(*Window); ok {
		return win
	}
	L.ArgError(idx, "ui window expected")
	return nil
}

func optWindow(L *lua.LState, tbl *lua.LTable) *Window {
	if tbl == nil {
		return nil
	}
	if ud, ok := tbl.RawGetString("owner").(*lua.LUserData); ok {
		if win, ok := ud.Value.(*Window); ok {
			return win
		}
	}
	return nil
}

func applyCommonWidgetOpts(w *Widget, opts *lua.LTable) {
	if opts == nil {
		return
	}
	if v := opts.RawGetString("width"); v != lua.LNil {
		w.Width = int(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("height"); v != lua.LNil {
		w.Height = int(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("min_width"); v != lua.LNil {
		w.MinWidth = int(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("min_height"); v != lua.LNil {
		w.MinHeight = int(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("padding"); v != lua.LNil {
		w.Padding = int(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("spacing"); v != lua.LNil {
		w.Spacing = int(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("flex"); v != lua.LNil {
		w.Flex = float64(lua.LVAsNumber(v))
	}
	if v := opts.RawGetString("align"); v != lua.LNil {
		w.Align = v.String()
	}
	if v := opts.RawGetString("enabled"); v != lua.LNil {
		w.Enabled = lua.LVAsBool(v)
	}
	if v := opts.RawGetString("visible"); v != lua.LNil {
		w.Visible = lua.LVAsBool(v)
	}

	for _, pair := range []struct {
		optKey string
		evKey  string
	}{
		{"on_click", "click"},
		{"on_change", "change"},
		{"on_double_click", "double_click"},
		{"on_draw", "draw"},
		{"on_mouse_down", "mouse_down"},
		{"on_mouse_up", "mouse_up"},
		{"on_mouse_move", "mouse_move"},
		{"on_mouse_wheel", "mouse_wheel"},
		{"on_key_down", "key_down"},
		{"on_key_up", "key_up"},
	} {
		if cb := opts.RawGetString(pair.optKey); cb != lua.LNil {
			w.Callbacks[pair.evKey] = cb
		}
	}
}

func appendChildTable(w *Widget, tbl *lua.LTable) {
	if tbl == nil {
		return
	}
	n := tbl.Len()
	for i := 1; i <= n; i++ {
		if ud, ok := tbl.RawGetInt(i).(*lua.LUserData); ok {
			if ch, ok := ud.Value.(*Widget); ok {
				ch.Parent = w
				w.Children = append(w.Children, ch)
			}
		}
	}
}

func readStringList(tbl *lua.LTable) []string {
	if tbl == nil {
		return nil
	}
	n := tbl.Len()
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = tbl.RawGetInt(i + 1).String()
	}
	return out
}

func makeContainer(kind WidgetKind) lua.LGFunction {
	return func(L *lua.LState) int {
		w := newWidget(kind)
		w.Spacing = 6
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			t1 := L.CheckTable(1)
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				applyCommonWidgetOpts(w, t1)
				appendChildTable(w, L.CheckTable(2))
			} else if t1.Len() > 0 {
				appendChildTable(w, t1)
			} else {
				applyCommonWidgetOpts(w, t1)
				if ch, ok := t1.RawGetString("children").(*lua.LTable); ok {
					appendChildTable(w, ch)
				}
			}
		}
		L.Push(wrapWidget(L, w))
		return 1
	}
}

func makeSpacer(L *lua.LState) int {
	w := newWidget(KindSpacer)
	w.Flex = 1
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		switch v := L.Get(1).(type) {
		case lua.LNumber:
			w.Width = int(v)
			w.Height = int(v)
			w.Flex = 0
		case *lua.LTable:
			applyCommonWidgetOpts(w, v)
		}
	}
	L.Push(wrapWidget(L, w))
	return 1
}

func makeSeparator(L *lua.LState) int {
	w := newWidget(KindSeparator)
	w.Orientation = "horizontal"
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		switch v := L.Get(1).(type) {
		case lua.LString:
			w.Orientation = string(v)
		case *lua.LTable:
			applyCommonWidgetOpts(w, v)
			if o := v.RawGetString("orientation"); o != lua.LNil {
				w.Orientation = o.String()
			}
		}
	}
	L.Push(wrapWidget(L, w))
	return 1
}

func makeLabel(L *lua.LState) int {
	w := newWidget(KindLabel)
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		switch v := L.Get(1).(type) {
		case lua.LString, lua.LNumber:
			w.Text = v.String()
		case *lua.LTable:
			applyCommonWidgetOpts(w, v)
			if t := v.RawGetString("text"); t != lua.LNil {
				w.Text = t.String()
			}
		}
	}
	L.Push(wrapWidget(L, w))
	return 1
}

func makeButton(L *lua.LState) int {
	w := newWidget(KindButton)
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		switch v := L.Get(1).(type) {
		case lua.LString, lua.LNumber:
			w.Text = v.String()
		case *lua.LTable:
			applyCommonWidgetOpts(w, v)
			if t := v.RawGetString("text"); t != lua.LNil {
				w.Text = t.String()
			}
		}
	}
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		w.Callbacks["click"] = L.CheckFunction(2)
	}
	L.Push(wrapWidget(L, w))
	return 1
}

func makeTextInput(kind WidgetKind) lua.LGFunction {
	return func(L *lua.LState) int {
		w := newWidget(kind)
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			opts := L.CheckTable(1)
			applyCommonWidgetOpts(w, opts)
			if v := opts.RawGetString("text"); v != lua.LNil {
				w.Text = v.String()
			}
			if v := opts.RawGetString("placeholder"); v != lua.LNil {
				w.Placeholder = v.String()
			}
			w.Password = lua.LVAsBool(opts.RawGetString("password"))
			w.ReadOnly = lua.LVAsBool(opts.RawGetString("readonly"))
		}
		L.Push(wrapWidget(L, w))
		return 1
	}
}

func makeCheckbox(L *lua.LState) int {
	w := newWidget(KindCheckbox)
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		switch v := L.Get(1).(type) {
		case lua.LString:
			w.Text = string(v)
		case *lua.LTable:
			applyCommonWidgetOpts(w, v)
			if t := v.RawGetString("text"); t != lua.LNil {
				w.Text = t.String()
			}
			w.Checked = lua.LVAsBool(v.RawGetString("checked"))
		}
	}
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		w.Callbacks["change"] = L.CheckFunction(2)
	}
	L.Push(wrapWidget(L, w))
	return 1
}

func makeRangeWidget(kind WidgetKind) lua.LGFunction {
	return func(L *lua.LState) int {
		w := newWidget(kind)
		w.Min = 0
		w.Max = 100
		w.Value = 0
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			opts := L.CheckTable(1)
			applyCommonWidgetOpts(w, opts)
			if v := opts.RawGetString("min"); v != lua.LNil {
				w.Min = int(lua.LVAsNumber(v))
			}
			if v := opts.RawGetString("max"); v != lua.LNil {
				w.Max = int(lua.LVAsNumber(v))
			}
			if v := opts.RawGetString("value"); v != lua.LNil {
				w.Value = int(lua.LVAsNumber(v))
			}
		}
		if w.Max < w.Min {
			w.Max = w.Min
		}
		if w.Value < w.Min {
			w.Value = w.Min
		} else if w.Value > w.Max {
			w.Value = w.Max
		}
		L.Push(wrapWidget(L, w))
		return 1
	}
}

func makeListWidget(kind WidgetKind) lua.LGFunction {
	return func(L *lua.LState) int {
		w := newWidget(kind)
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			opts := L.CheckTable(1)
			applyCommonWidgetOpts(w, opts)
			if items, ok := opts.RawGetString("items").(*lua.LTable); ok {
				w.Items = readStringList(items)
			}
			if sel := opts.RawGetString("selected"); sel != lua.LNil {
				w.Selected = int(lua.LVAsNumber(sel))
			} else if len(w.Items) > 0 && kind == KindDropdown {
				w.Selected = 1
			}
		}
		L.Push(wrapWidget(L, w))
		return 1
	}
}

func makeCanvasWidget(L *lua.LState) int {
	w := newWidget(KindCanvas)
	cw, ch := 200, 150
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		opts := L.CheckTable(1)
		applyCommonWidgetOpts(w, opts)
		if w.Width > 0 {
			cw = w.Width
		}
		if w.Height > 0 {
			ch = w.Height
		}
	}
	w.Canvas = canvas.New(cw, ch)
	w.CanvasUD = canvas.Wrap(L, w.Canvas)
	w.Dirty = true
	L.Push(wrapWidget(L, w))
	return 1
}

func makeWindow(backend Backend) lua.LGFunction {
	return func(L *lua.LState) int {
		win := &Window{
			Title:     "LuaGo UI",
			Width:     640,
			Height:    480,
			Padding:   10,
			Resizable: true,
			Visible:   true,
			Backend:   backend,
		}
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			opts := L.CheckTable(1)
			if v := opts.RawGetString("title"); v != lua.LNil {
				win.Title = v.String()
			}
			if v := opts.RawGetString("width"); v != lua.LNil {
				win.Width = int(lua.LVAsNumber(v))
			}
			if v := opts.RawGetString("height"); v != lua.LNil {
				win.Height = int(lua.LVAsNumber(v))
			}
			if v := opts.RawGetString("padding"); v != lua.LNil {
				win.Padding = int(lua.LVAsNumber(v))
			}
			if v := opts.RawGetString("resizable"); v != lua.LNil {
				win.Resizable = lua.LVAsBool(v)
			}
			if v := opts.RawGetString("visible"); v != lua.LNil {
				win.Visible = lua.LVAsBool(v)
			}
			if v := opts.RawGetString("on_close"); v != lua.LNil {
				win.OnClose = v
			}
			if content, ok := opts.RawGetString("content").(*lua.LUserData); ok {
				if w, ok := content.Value.(*Widget); ok {
					win.Content = w
				}
			}
		}
		if win.Width < 1 {
			win.Width = 1
		}
		if win.Height < 1 {
			win.Height = 1
		}

		if err := backend.CreateWindow(win); err != nil {
			return pushErr(L, err)
		}
		if win.Content != nil {
			if err := mountAndLayout(win); err != nil {
				backend.DestroyWindow(win)
				return pushErr(L, err)
			}
		}

		L.Push(wrapWindow(L, win))
		return 1
	}
}

func mountAndLayout(win *Window) error {
	if win.Content == nil {
		return nil
	}
	if err := win.Backend.MountWidgetTree(win, win.Content); err != nil {
		return err
	}
	p := win.Padding
	ComputeLayout(win.Content, p, p, win.Width-2*p, win.Height-2*p)
	win.Backend.ApplyBounds(win, win.Content)
	return nil
}

func redrawDirtyCanvases(L *lua.LState, win *Window, w *Widget) error {
	if w == nil {
		return nil
	}
	if w.Kind == KindCanvas && w.Dirty {
		w.Dirty = false
		if cb := w.Callbacks["draw"]; cb != nil && cb != lua.LNil {
			if err := L.CallByParam(lua.P{
				Fn:      cb,
				NRet:    0,
				Protect: true,
			}, w.CanvasUD, lua.LNumber(w.Canvas.Width()), lua.LNumber(w.Canvas.Height())); err != nil {
				return err
			}
		}
		win.Backend.InvalidateCanvas(w)
	}
	for _, ch := range w.Children {
		if err := redrawDirtyCanvases(L, win, ch); err != nil {
			return err
		}
	}
	return nil
}

func dispatchEvents(L *lua.LState, win *Window, events []UIEvent) error {
	for _, ev := range events {
		switch ev.Kind {
		case "close":
			if win.OnClose != nil && win.OnClose != lua.LNil {
				if err := L.CallByParam(lua.P{
					Fn:      win.OnClose,
					NRet:    0,
					Protect: true,
				}); err != nil {
					return err
				}
			}
		case "click":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks["click"]; cb != nil && cb != lua.LNil {
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}); err != nil {
						return err
					}
				}
			}
		case "change":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks["change"]; cb != nil && cb != lua.LNil {
					var arg lua.LValue
					switch ev.Widget.Kind {
					case KindCheckbox:
						arg = lua.LBool(ev.Checked)
					case KindSlider, KindProgress:
						arg = lua.LNumber(ev.Value)
					case KindDropdown, KindListbox:
						if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, lua.LNumber(ev.Selected), lua.LString(ev.Text)); err != nil {
							return err
						}
						continue
					default:
						arg = lua.LString(ev.Text)
					}
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, arg); err != nil {
						return err
					}
				}
			}
		case "double_click":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks["double_click"]; cb != nil && cb != lua.LNil {
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, lua.LNumber(ev.Selected), lua.LString(ev.Text)); err != nil {
						return err
					}
				}
			}
		case "draw":
			if ev.Widget != nil && ev.Widget.Kind == KindCanvas {
				ev.Widget.Dirty = true
			}
		case "mouse_down", "mouse_up":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks[ev.Kind]; cb != nil && cb != lua.LNil {
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, lua.LString(ev.Button), lua.LNumber(ev.X), lua.LNumber(ev.Y)); err != nil {
						return err
					}
				}
			}
		case "mouse_move":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks["mouse_move"]; cb != nil && cb != lua.LNil {
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, lua.LNumber(ev.X), lua.LNumber(ev.Y)); err != nil {
						return err
					}
				}
			}
		case "mouse_wheel":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks["mouse_wheel"]; cb != nil && cb != lua.LNil {
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, lua.LNumber(ev.Delta)); err != nil {
						return err
					}
				}
			}
		case "key_down", "key_up":
			if ev.Widget != nil {
				if cb := ev.Widget.Callbacks[ev.Kind]; cb != nil && cb != lua.LNil {
					if err := L.CallByParam(lua.P{Fn: cb, NRet: 0, Protect: true}, lua.LString(ev.Key)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func makeRun(loop *eventloop.Loop, timeMgr *luatime.Manager) lua.LGFunction {
	return func(L *lua.LState) int {
		win := checkWindow(L, 1)
		prevHR := timeMgr.IsHighResolution()
		timeMgr.SetHighResolution(true)
		defer timeMgr.SetHighResolution(prevHR)

		// Ensure initial canvas draw happens right away
		if err := redrawDirtyCanvases(L, win, win.Content); err != nil {
			return pushErr(L, err)
		}

		for win.Open {
			evs := win.Backend.PollEvents(win)
			didWork := len(evs) > 0
			if err := dispatchEvents(L, win, evs); err != nil {
				return pushErr(L, err)
			}
			if loop.Step() {
				didWork = true
			}
			if win.Open {
				if err := redrawDirtyCanvases(L, win, win.Content); err != nil {
					return pushErr(L, err)
				}
			}
			if !didWork && win.Open {
				time.Sleep(8 * time.Millisecond)
			}
		}
		L.Push(lua.LTrue)
		return 1
	}
}

func makeMessageBox(backend Backend) lua.LGFunction {
	return func(L *lua.LState) int {
		opts := MessageBoxOpts{
			Title:   L.CheckString(1),
			Text:    L.CheckString(2),
			Buttons: "ok",
		}
		var owner *Window
		if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
			switch v := L.Get(3).(type) {
			case lua.LString:
				opts.Buttons = string(v)
			case *lua.LTable:
				if b := v.RawGetString("buttons"); b != lua.LNil {
					opts.Buttons = b.String()
				}
				if ic := v.RawGetString("icon"); ic != lua.LNil {
					opts.Icon = ic.String()
				}
				owner = optWindow(L, v)
			}
		}
		L.Push(lua.LString(backend.MessageBox(owner, opts)))
		return 1
	}
}

func parseFileDialogOpts(L *lua.LState) (*Window, FileDialogOpts) {
	var opts FileDialogOpts
	var owner *Window
	if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
		tbl := L.CheckTable(1)
		owner = optWindow(L, tbl)
		if v := tbl.RawGetString("title"); v != lua.LNil {
			opts.Title = v.String()
		}
		if v := tbl.RawGetString("dir"); v != lua.LNil {
			opts.Dir = v.String()
		}
		if v := tbl.RawGetString("default_name"); v != lua.LNil {
			opts.DefaultName = v.String()
		}
		if v := tbl.RawGetString("default_ext"); v != lua.LNil {
			opts.DefaultExt = v.String()
		}
		if ft, ok := tbl.RawGetString("filters").(*lua.LTable); ok {
			n := ft.Len()
			for i := 1; i <= n; i++ {
				if entry, ok := ft.RawGetInt(i).(*lua.LTable); ok {
					opts.Filters = append(opts.Filters, FileFilter{
						Name:    lua.LVAsString(entry.RawGetString("name")),
						Pattern: lua.LVAsString(entry.RawGetString("pattern")),
					})
				}
			}
		}
	}
	return owner, opts
}

func makeFileDialog(backend Backend, save bool) lua.LGFunction {
	return func(L *lua.LState) int {
		owner, opts := parseFileDialogOpts(L)
		var (
			p   string
			ok  bool
			err error
		)
		if save {
			p, ok, err = backend.SaveFileDialog(owner, opts)
		} else {
			p, ok, err = backend.OpenFileDialog(owner, opts)
		}
		if err != nil {
			return pushErr(L, err)
		}
		if !ok {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(lua.LString(p))
		return 1
	}
}

func makeFolderDialog(backend Backend) lua.LGFunction {
	return func(L *lua.LState) int {
		var opts FolderDialogOpts
		var owner *Window
		if L.GetTop() >= 1 && L.Get(1) != lua.LNil {
			switch v := L.Get(1).(type) {
			case lua.LString:
				opts.Title = string(v)
			case *lua.LTable:
				owner = optWindow(L, v)
				if t := v.RawGetString("title"); t != lua.LNil {
					opts.Title = t.String()
				}
			}
		}
		p, ok, err := backend.SelectFolderDialog(owner, opts)
		if err != nil {
			return pushErr(L, err)
		}
		if !ok {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(lua.LString(p))
		return 1
	}
}

func registerUIWindowMT(L *lua.LState, loop *eventloop.Loop, backend Backend) {
	mt := L.NewTypeMetatable(uiWindowTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		win := checkWindow(L, 1)
		state := "open"
		if !win.Open {
			state = "closed"
		}
		L.Push(lua.LString(fmt.Sprintf("ui.window (%q, %dx%d, %s)", win.Title, win.Width, win.Height, state)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"set_content": func(L *lua.LState) int {
			win := checkWindow(L, 1)
			root := checkWidget(L, 2)
			win.Content = root
			if err := mountAndLayout(win); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
		"relayout": func(L *lua.LState) int {
			win := checkWindow(L, 1)
			if win.Content != nil {
				p := win.Padding
				ComputeLayout(win.Content, p, p, win.Width-2*p, win.Height-2*p)
				backend.ApplyBounds(win, win.Content)
			}
			return 0
		},
		"title": func(L *lua.LState) int {
			L.Push(lua.LString(checkWindow(L, 1).Title))
			return 1
		},
		"set_title": func(L *lua.LState) int {
			backend.SetWindowTitle(checkWindow(L, 1), L.CheckString(2))
			return 0
		},
		"size": func(L *lua.LState) int {
			win := checkWindow(L, 1)
			L.Push(lua.LNumber(win.Width))
			L.Push(lua.LNumber(win.Height))
			return 2
		},
		"width": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkWindow(L, 1).Width))
			return 1
		},
		"height": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkWindow(L, 1).Height))
			return 1
		},
		"set_size": func(L *lua.LState) int {
			backend.SetWindowSize(checkWindow(L, 1), L.CheckInt(2), L.CheckInt(3))
			return 0
		},
		"show": func(L *lua.LState) int {
			backend.ShowWindow(checkWindow(L, 1), true)
			return 0
		},
		"hide": func(L *lua.LState) int {
			backend.ShowWindow(checkWindow(L, 1), false)
			return 0
		},
		"close": func(L *lua.LState) int {
			backend.DestroyWindow(checkWindow(L, 1))
			L.Push(lua.LTrue)
			return 1
		},
		"is_open": func(L *lua.LState) int {
			L.Push(lua.LBool(checkWindow(L, 1).Open))
			return 1
		},
		"poll_events": func(L *lua.LState) int {
			win := checkWindow(L, 1)
			evs := backend.PollEvents(win)
			if err := dispatchEvents(L, win, evs); err != nil {
				return pushErr(L, err)
			}
			loop.Step()
			if err := redrawDirtyCanvases(L, win, win.Content); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
	})
	mt.RawSetString("__index", index)
}

func registerUIWidgetMT(L *lua.LState, backend Backend) {
	mt := L.NewTypeMetatable(uiWidgetTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		w := checkWidget(L, 1)
		L.Push(lua.LString(fmt.Sprintf("ui.%s", w.Kind)))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"kind": func(L *lua.LState) int {
			L.Push(lua.LString(string(checkWidget(L, 1).Kind)))
			return 1
		},
		"add": func(L *lua.LState) int {
			parent := checkWidget(L, 1)
			if !isContainer(parent.Kind) {
				L.RaiseError("ui.%s cannot contain child widgets", parent.Kind)
			}
			top := L.GetTop()
			for i := 2; i <= top; i++ {
				ch := checkWidget(L, i)
				ch.Parent = parent
				parent.Children = append(parent.Children, ch)
				if parent.Window != nil && parent.Window.Open {
					if err := mountAndLayout(parent.Window); err != nil {
						return pushErr(L, err)
					}
				}
			}
			L.Push(L.Get(1))
			return 1
		},
		"text": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			L.Push(lua.LString(backend.ReadText(w)))
			return 1
		},
		"set_text": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			w.Text = L.CheckString(2)
			backend.SyncText(w)
			return 0
		},
		"checked": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			L.Push(lua.LBool(backend.ReadChecked(w)))
			return 1
		},
		"set_checked": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			w.Checked = L.CheckBool(2)
			backend.SyncChecked(w)
			return 0
		},
		"value": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			L.Push(lua.LNumber(backend.ReadValue(w)))
			return 1
		},
		"set_value": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			val := L.CheckInt(2)
			if val < w.Min {
				val = w.Min
			} else if val > w.Max {
				val = w.Max
			}
			w.Value = val
			backend.SyncValue(w)
			return 0
		},
		"items": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			tbl := L.CreateTable(len(w.Items), 0)
			for i, s := range w.Items {
				tbl.RawSetInt(i+1, lua.LString(s))
			}
			L.Push(tbl)
			return 1
		},
		"set_items": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			w.Items = readStringList(L.CheckTable(2))
			if w.Selected > len(w.Items) {
				w.Selected = 0
			}
			backend.SyncItems(w)
			return 0
		},
		"selected": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			sel := backend.ReadSelected(w)
			text := ""
			if sel >= 1 && sel <= len(w.Items) {
				text = w.Items[sel-1]
			}
			L.Push(lua.LNumber(sel))
			L.Push(lua.LString(text))
			return 2
		},
		"set_selected": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			sel := L.CheckInt(2)
			if sel < 0 {
				sel = 0
			} else if sel > len(w.Items) {
				sel = len(w.Items)
			}
			w.Selected = sel
			backend.SyncSelected(w)
			return 0
		},
		"enabled": func(L *lua.LState) int {
			L.Push(lua.LBool(checkWidget(L, 1).Enabled))
			return 1
		},
		"set_enabled": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			w.Enabled = L.CheckBool(2)
			backend.SyncEnabled(w)
			return 0
		},
		"visible": func(L *lua.LState) int {
			L.Push(lua.LBool(checkWidget(L, 1).Visible))
			return 1
		},
		"set_visible": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			w.Visible = L.CheckBool(2)
			backend.SyncVisible(w)
			if w.Window != nil && w.Window.Open {
				p := w.Window.Padding
				ComputeLayout(w.Window.Content, p, p, w.Window.Width-2*p, w.Window.Height-2*p)
				backend.ApplyBounds(w.Window, w.Window.Content)
			}
			return 0
		},
		"size": func(L *lua.LState) int {
			b := checkWidget(L, 1).Bounds
			L.Push(lua.LNumber(b.W))
			L.Push(lua.LNumber(b.H))
			return 2
		},
		"bounds": func(L *lua.LState) int {
			b := checkWidget(L, 1).Bounds
			L.Push(lua.LNumber(b.X))
			L.Push(lua.LNumber(b.Y))
			L.Push(lua.LNumber(b.W))
			L.Push(lua.LNumber(b.H))
			return 4
		},
		"on": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			ev := L.CheckString(2)
			w.Callbacks[ev] = L.CheckFunction(3)
			L.Push(L.Get(1))
			return 1
		},
		"canvas": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			if w.CanvasUD == nil {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(w.CanvasUD)
			return 1
		},
		"invalidate": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			if w.Kind == KindCanvas {
				w.Dirty = true
			}
			return 0
		},
		"redraw": func(L *lua.LState) int {
			w := checkWidget(L, 1)
			if w.Kind == KindCanvas && w.Window != nil {
				w.Dirty = true
				if err := redrawDirtyCanvases(L, w.Window, w); err != nil {
					return pushErr(L, err)
				}
			}
			return 0
		},
	})
	mt.RawSetString("__index", index)
}
