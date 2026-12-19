//go:build windows

package ui

import (
	"reflect"
	"testing"
	"unicode/utf16"
)

func TestBuildFilterUTF16(t *testing.T) {
	got := buildFilterUTF16([]FileFilter{
		{Name: "Lua", Pattern: "*.lua"},
		{Name: "All", Pattern: "*.*"},
	})
	want := utf16.Encode([]rune("Lua\x00*.lua\x00All\x00*.*\x00\x00"))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filter UTF-16 = %v, want %v", got, want)
	}
	if buildFilterUTF16(nil) != nil {
		t.Fatalf("expected nil for empty filters")
	}
}
