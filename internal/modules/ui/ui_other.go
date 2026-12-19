//go:build !windows

package ui

import "errors"

var errUnsupported = errors.New("ui backend is not yet implemented on this OS (planned: Linux/GTK)")

type stubBackend struct{}

func newPlatformBackend() Backend { return &stubBackend{} }

func (s *stubBackend) Name() string                                          { return "unsupported" }
func (s *stubBackend) CreateWindow(_ *Window) error                          { return errUnsupported }
func (s *stubBackend) DestroyWindow(_ *Window)                               {}
func (s *stubBackend) ShowWindow(_ *Window, _ bool)                          {}
func (s *stubBackend) SetWindowTitle(_ *Window, _ string)                    {}
func (s *stubBackend) SetWindowSize(_ *Window, _, _ int)                     {}
func (s *stubBackend) MountWidgetTree(_ *Window, _ *Widget) error            { return errUnsupported }
func (s *stubBackend) ApplyBounds(_ *Window, _ *Widget)                      {}
func (s *stubBackend) SyncText(_ *Widget)                                    {}
func (s *stubBackend) ReadText(w *Widget) string                             { return w.Text }
func (s *stubBackend) SyncChecked(_ *Widget)                                 {}
func (s *stubBackend) ReadChecked(w *Widget) bool                            { return w.Checked }
func (s *stubBackend) SyncValue(_ *Widget)                                   {}
func (s *stubBackend) ReadValue(w *Widget) int                               { return w.Value }
func (s *stubBackend) SyncItems(_ *Widget)                                   {}
func (s *stubBackend) SyncSelected(_ *Widget)                                {}
func (s *stubBackend) ReadSelected(w *Widget) int                            { return w.Selected }
func (s *stubBackend) SyncEnabled(_ *Widget)                                 {}
func (s *stubBackend) SyncVisible(_ *Widget)                                 {}
func (s *stubBackend) InvalidateCanvas(_ *Widget)                            {}
func (s *stubBackend) PollEvents(_ *Window) []UIEvent                        { return nil }
func (s *stubBackend) MessageBox(_ *Window, _ MessageBoxOpts) string         { return "ok" }
func (s *stubBackend) OpenFileDialog(_ *Window, _ FileDialogOpts) (string, bool, error) {
	return "", false, errUnsupported
}
func (s *stubBackend) SaveFileDialog(_ *Window, _ FileDialogOpts) (string, bool, error) {
	return "", false, errUnsupported
}
func (s *stubBackend) SelectFolderDialog(_ *Window, _ FolderDialogOpts) (string, bool, error) {
	return "", false, errUnsupported
}
