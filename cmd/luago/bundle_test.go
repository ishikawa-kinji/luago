package main

import (
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func TestBundleRoundTripAndStrip(t *testing.T) {
	tmp := t.TempDir()
	stubPath := filepath.Join(tmp, "stub.bin")
	stubContent := []byte("FAKE-EXE-HEADER-BYTES-1234567890")
	if err := os.WriteFile(stubPath, stubContent, 0o755); err != nil {
		t.Fatal(err)
	}

	projDir := filepath.Join(tmp, "proj")
	if err := os.MkdirAll(filepath.Join(projDir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	entryPath := filepath.Join(projDir, "main.lua")
	if err := os.WriteFile(entryPath, []byte(`print("ok")`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "lib", "mod.lua"), []byte(`return 42`), 0o644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(tmp, "bundled.bin")
	count, total, gotOut, err := buildBundle(buildOptions{
		EntryPath:  entryPath,
		OutputPath: outPath,
		DirPath:    projDir,
		StubPath:   stubPath,
	}, stubPath)
	if err != nil {
		t.Fatalf("buildBundle failed: %v", err)
	}
	if count != 2 || gotOut != outPath || total <= int64(len(stubContent)) {
		t.Fatalf("unexpected build result: count=%d total=%d out=%s", count, total, gotOut)
	}

	b, err := openBundleFromFile(outPath)
	if err != nil {
		t.Fatalf("openBundleFromFile failed: %v", err)
	}
	if b == nil {
		t.Fatal("expected non-nil bundle")
	}
	defer b.Close()

	if b.manifest.Entry != "main.lua" {
		t.Fatalf("expected entry main.lua, got %q", b.manifest.Entry)
	}
	modBytes, err := b.ReadAsset("lib\\mod.lua")
	if err != nil || string(modBytes) != "return 42" {
		t.Fatalf("ReadAsset failed: %q, err=%v", string(modBytes), err)
	}
	if _, err := b.ReadAsset("../secret"); err == nil {
		t.Fatal("expected path traversal error")
	}
	assets := b.ListAssets()
	if len(assets) != 2 || assets[0] != "lib/mod.lua" || assets[1] != "main.lua" {
		t.Fatalf("unexpected assets list: %#v", assets)
	}

	baseLen, err := baseExecutableLength(outPath)
	if err != nil {
		t.Fatalf("baseExecutableLength failed: %v", err)
	}
	if baseLen != int64(len(stubContent)) {
		t.Fatalf("expected stripped baseLen=%d, got %d", len(stubContent), baseLen)
	}
}

func TestParseBuildArgs(t *testing.T) {
	opts, help, err := parseBuildArgs([]string{"app.lua", "-o", "out.exe", "--gui", "--dir", "assets"})
	if err != nil || help {
		t.Fatalf("parseBuildArgs failed: help=%v err=%v", help, err)
	}
	if opts.EntryPath != "app.lua" || opts.OutputPath != "out.exe" || !opts.GUI || opts.DirPath != "assets" {
		t.Fatalf("unexpected opts (flags after entry): %+v", opts)
	}

	opts2, help2, err2 := parseBuildArgs([]string{"-o=out2.exe", "--gui=true", "--dir=src", "--stub=custom.exe", "src/main.lua"})
	if err2 != nil || help2 {
		t.Fatalf("parseBuildArgs failed: help=%v err=%v", help2, err2)
	}
	if opts2.EntryPath != "src/main.lua" || opts2.OutputPath != "out2.exe" || !opts2.GUI || opts2.DirPath != "src" || opts2.StubPath != "custom.exe" {
		t.Fatalf("unexpected opts (flags before entry): %+v", opts2)
	}

	if _, h, err := parseBuildArgs([]string{"--help"}); err != nil || !h {
		t.Fatalf("expected help=true, err=nil; got h=%v err=%v", h, err)
	}
	if _, _, err := parseBuildArgs([]string{}); err == nil {
		t.Fatal("expected error when entry script is missing")
	}
}

func TestResolveStubMissingGUI(t *testing.T) {
	tmp := t.TempDir()
	fakeExe := filepath.Join(tmp, "luago.exe")
	if err := os.WriteFile(fakeExe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := resolveStubPath(buildOptions{GUI: true}, fakeExe)
	if err == nil {
		t.Fatal("expected error when sibling luagow.exe is missing")
	}
	if !strings.Contains(err.Error(), "luagow.exe") {
		t.Fatalf("expected helpful error mentioning luagow.exe, got: %v", err)
	}
}

func TestBuildAndExecuteStandaloneBinary(t *testing.T) {
	tmp := t.TempDir()
	exeSuffix := ""
	if goruntime.GOOS == "windows" {
		exeSuffix = ".exe"
	}

	luagoExe := filepath.Join(tmp, "luago"+exeSuffix)
	buildCmd := exec.Command("go", "build", "-o", luagoExe, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build luago CLI: %v\n%s", err, string(out))
	}

	projDir := filepath.Join(tmp, "app")
	if err := os.MkdirAll(filepath.Join(projDir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}

	mainLua := `
local lg = require("luago")
local greet = require("lib.greet")
assert(lg.bundled == true, "expected lg.bundled == true")
local msg, err = lg.read_asset("assets/msg.txt")
assert(err == nil, tostring(err))
io.write(greet.hello(arg[1] or "world") .. "|" .. msg .. "|" .. tostring(#lg.list_assets()))
`
	if err := os.WriteFile(filepath.Join(projDir, "main.lua"), []byte(mainLua), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "lib", "greet.lua"), []byte(`return { hello = function(name) return "Hello, " .. name .. "!" end }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "assets", "msg.txt"), []byte("hello-asset"), 0o644); err != nil {
		t.Fatal(err)
	}

	bundledExe := filepath.Join(tmp, "myapp"+exeSuffix)
	bundleCmd := exec.Command(luagoExe, "build", filepath.Join(projDir, "main.lua"), "--dir", projDir, "-o", bundledExe)
	if out, err := bundleCmd.CombinedOutput(); err != nil {
		t.Fatalf("luago build failed: %v\n%s", err, string(out))
	}

	// Remove source project to prove the output binary is self-contained.
	if err := os.RemoveAll(projDir); err != nil {
		t.Fatal(err)
	}

	runDir := filepath.Join(tmp, "empty_cwd")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runCmd := exec.Command(bundledExe, "LuaGo")
	runCmd.Dir = runDir
	out, err := runCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("running bundled exe failed: %v\n%s", err, string(out))
	}
	const want = "Hello, LuaGo!|hello-asset|3"
	if string(out) != want {
		t.Fatalf("bundled output = %q, want %q", string(out), want)
	}
}
