package tests

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"luago/internal/runtime"
)

func TestLuaSuite(t *testing.T) {
	luaDir := "lua"
	absLuaDir, err := filepath.Abs(luaDir)
	if err != nil {
		t.Fatalf("resolve lua test dir: %v", err)
	}

	var testFiles []string
	err = filepath.WalkDir(absLuaDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), "_test.lua") {
			testFiles = append(testFiles, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk lua test dir: %v", err)
	}

	if len(testFiles) == 0 {
		t.Fatalf("no *_test.lua files found in %s", absLuaDir)
	}

	for _, absPath := range testFiles {
		rel, err := filepath.Rel(absLuaDir, absPath)
		if err != nil {
			rel = filepath.Base(absPath)
		}
		t.Run(filepath.ToSlash(rel), func(t *testing.T) {
			rt := runtime.New(runtime.Options{
				PackagePaths: []string{filepath.Join(absLuaDir, "?.lua")},
			})
			defer rt.Close()

			rt.SetArgs("luago-test", absPath, nil)
			if err := rt.DoFile(absPath); err != nil {
				t.Fatalf("lua test failed: %v", err)
			}
		})
	}
}
