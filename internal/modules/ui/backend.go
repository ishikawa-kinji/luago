package ui

import (
	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/canvas"
)

// Rect describes widget bounds in client-area pixels.
type Rect struct {
	X, Y, W, H int
}

// WidgetKind identifies a platform-independent widget or layout container type.
type WidgetKind string

const (
	KindVBox      WidgetKind = "vbox"
	KindHBox      WidgetKind = "hbox"
	KindSpacer    WidgetKind = "spacer"
	KindSeparator WidgetKind = "separator"
	KindLabel     WidgetKind = "label"
	KindButton    WidgetKind = "button"
	KindInput     WidgetKind = "input"
	KindTextarea  WidgetKind = "textarea"
	KindCheckbox  WidgetKind = "checkbox"
	KindSlider    WidgetKind = "slider"
	KindProgress  WidgetKind = "progress"
	KindDropdown  WidgetKind = "dropdown"
	KindListbox   WidgetKind = "listbox"
	KindCanvas    WidgetKind = "canvas"
)

func isContainer(kind WidgetKind) bool {
	return kind == KindVBox || kind == KindHBox
}

// FileFilter describes a file-type entry for native Open/Save dialogs.
type FileFilter struct {
	Name    string
	Pattern string
}

// FileDialogOpts configures native Open/Save file dialogs.
type FileDialogOpts struct {
	Title       string
	Dir         string
	DefaultName string
	DefaultExt  string
	Filters     []FileFilter
}

// FolderDialogOpts configures native folder selection dialogs.
type FolderDialogOpts struct {
	Title string
}

// MessageBoxOpts configures native message box dialogs.
type MessageBoxOpts struct {
	Title   string
	Text    string
	Buttons string // "ok", "ok_cancel", "yes_no", "yes_no_cancel"
	Icon    string // "", "info", "warning", "error", "question"
}

// UIEvent is produced by a platform Backend and dispatched strictly on the main Lua thread.
type UIEvent struct {
	Kind     string
	Widget   *Widget
	Text     string
	Checked  bool
	Value    int
	Selected int // 1-based; 0 = none
	X, Y     int
	W, H     int
	Button   string
	Delta    float64
	Key      string
}

// Widget represents a platform-independent UI control or layout container.
type Widget struct {
	Kind     WidgetKind
	Parent   *Widget
	Children []*Widget
	Window   *Window

	// Layout properties
	Width       int
	Height      int
	MinWidth    int
	MinHeight   int
	Padding     int
	Spacing     int
	Flex        float64
	Align       string // "stretch", "start", "center", "end"
	Orientation string // for separator: "horizontal" | "vertical"
	Bounds      Rect

	// Widget state
	Text        string
	Placeholder string
	Password    bool
	ReadOnly    bool
	Checked     bool
	Min         int
	Max         int
	Value       int
	Items       []string
	Selected    int // 1-based; 0 = none
	Enabled     bool
	Visible     bool

	// Custom drawing surface (KindCanvas only)
	Canvas   *canvas.Canvas
	CanvasUD *lua.LUserData
	Dirty    bool

	// Event callbacks
	Callbacks map[string]lua.LValue

	// Opaque OS handle managed by Backend
	Native any
}

// Window represents a native top-level UI window hosting a widget tree.
type Window struct {
	Title     string
	Width     int
	Height    int
	Padding   int
	Resizable bool
	Visible   bool
	Open      bool

	Content *Widget
	OnClose lua.LValue
	Backend Backend
	Native  any
}

// Backend abstracts OS-specific native UI toolkits (Win32 now, Linux/GTK later).
type Backend interface {
	Name() string
	CreateWindow(win *Window) error
	DestroyWindow(win *Window)
	ShowWindow(win *Window, visible bool)
	SetWindowTitle(win *Window, title string)
	SetWindowSize(win *Window, w, h int)
	MountWidgetTree(win *Window, root *Widget) error
	ApplyBounds(win *Window, root *Widget)

	SyncText(w *Widget)
	ReadText(w *Widget) string
	SyncChecked(w *Widget)
	ReadChecked(w *Widget) bool
	SyncValue(w *Widget)
	ReadValue(w *Widget) int
	SyncItems(w *Widget)
	SyncSelected(w *Widget)
	ReadSelected(w *Widget) int
	SyncEnabled(w *Widget)
	SyncVisible(w *Widget)
	InvalidateCanvas(w *Widget)

	PollEvents(win *Window) []UIEvent

	MessageBox(owner *Window, opts MessageBoxOpts) string
	OpenFileDialog(owner *Window, opts FileDialogOpts) (string, bool, error)
	SaveFileDialog(owner *Window, opts FileDialogOpts) (string, bool, error)
	SelectFolderDialog(owner *Window, opts FolderDialogOpts) (string, bool, error)
}
