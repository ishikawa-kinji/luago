package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/runtime"
)

const (
	bundleMagic        = "LUAGOBIN"
	bundleFooterSize   = 16 // uint64 LE payloadLen + 8-byte magic
	bundleManifestName = "manifest.json"
	bundleFormatVer    = 1
)

type bundleManifest struct {
	Version int    `json:"version"`
	Entry   string `json:"entry"`
}

type embeddedBundle struct {
	file      *os.File
	zr        *zip.Reader
	manifest  bundleManifest
	files     map[string]*zip.File
	assetList []string
}

func (b *embeddedBundle) Close() error {
	if b == nil || b.file == nil {
		return nil
	}
	err := b.file.Close()
	b.file = nil
	return err
}

func normalizeAssetPath(name string) (string, error) {
	s := strings.ReplaceAll(name, "\\", "/")
	s = strings.TrimPrefix(s, "/")
	if s == "" {
		return "", fmt.Errorf("invalid empty asset path")
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("invalid asset path: %q", name)
	}
	return cleaned, nil
}

func (b *embeddedBundle) ReadAsset(name string) ([]byte, error) {
	norm, err := normalizeAssetPath(name)
	if err != nil {
		return nil, err
	}
	zf, ok := b.files[norm]
	if !ok {
		return nil, fmt.Errorf("embedded asset not found: %s", norm)
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (b *embeddedBundle) ListAssets() []string {
	out := make([]string, len(b.assetList))
	copy(out, b.assetList)
	return out
}

func (b *embeddedBundle) packageLoader(L *lua.LState) int {
	modName := L.CheckString(1)
	rel := strings.ReplaceAll(modName, ".", "/")

	candidates := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)
	addCandidate := func(p string) {
		norm, err := normalizeAssetPath(p)
		if err != nil {
			return
		}
		if _, exists := seen[norm]; exists {
			return
		}
		seen[norm] = struct{}{}
		candidates = append(candidates, norm)
	}

	addCandidate(rel + ".lua")
	addCandidate(rel + "/init.lua")
	if entryDir := path.Dir(b.manifest.Entry); entryDir != "." && entryDir != "" {
		addCandidate(entryDir + "/" + rel + ".lua")
		addCandidate(entryDir + "/" + rel + "/init.lua")
	}

	var notFound strings.Builder
	for _, cand := range candidates {
		zf, ok := b.files[cand]
		if !ok {
			fmt.Fprintf(&notFound, "\n\tno embedded file '%s'", cand)
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			L.RaiseError("error opening embedded module '%s' from '%s':\n\t%s", modName, cand, err.Error())
			return 0
		}
		src, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			L.RaiseError("error reading embedded module '%s' from '%s':\n\t%s", modName, cand, readErr.Error())
			return 0
		}
		fn, loadErr := L.Load(bytes.NewReader(src), "@"+cand)
		if loadErr != nil {
			L.RaiseError("error loading embedded module '%s' from '%s':\n\t%s", modName, cand, loadErr.Error())
			return 0
		}
		L.Push(fn)
		return 1
	}

	L.Push(lua.LString(notFound.String()))
	return 1
}

func readBundleFooter(f *os.File, size int64) (payloadLen uint64, ok bool, err error) {
	if size < bundleFooterSize {
		return 0, false, nil
	}
	var footer [bundleFooterSize]byte
	if _, err := f.ReadAt(footer[:], size-bundleFooterSize); err != nil {
		return 0, false, err
	}
	if string(footer[8:]) != bundleMagic {
		return 0, false, nil
	}
	n := binary.LittleEndian.Uint64(footer[:8])
	if n == 0 || n > uint64(size-bundleFooterSize) {
		return 0, false, fmt.Errorf("invalid bundle payload length: %d", n)
	}
	return n, true, nil
}

func openSelfBundle() (*embeddedBundle, error) {
	exePath, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return openBundleFromFile(exePath)
}

func openBundleFromFile(exePath string) (*embeddedBundle, error) {
	f, err := os.Open(exePath)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	payloadLen, ok, err := readBundleFooter(f, info.Size())
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !ok {
		_ = f.Close()
		return nil, nil
	}

	offset := info.Size() - bundleFooterSize - int64(payloadLen)
	sr := io.NewSectionReader(f, offset, int64(payloadLen))
	zr, err := zip.NewReader(sr, int64(payloadLen))
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("invalid embedded zip archive: %w", err)
	}

	files := make(map[string]*zip.File, len(zr.File))
	assetList := make([]string, 0, len(zr.File))
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		norm, err := normalizeAssetPath(zf.Name)
		if err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("invalid file in bundle: %w", err)
		}
		files[norm] = zf
		if norm != bundleManifestName {
			assetList = append(assetList, norm)
		}
	}
	sort.Strings(assetList)

	mfFile, ok := files[bundleManifestName]
	if !ok {
		_ = f.Close()
		return nil, fmt.Errorf("bundle missing %s", bundleManifestName)
	}
	rc, err := mfFile.Open()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	mfBytes, readErr := io.ReadAll(rc)
	_ = rc.Close()
	if readErr != nil {
		_ = f.Close()
		return nil, readErr
	}

	var manifest bundleManifest
	if err := json.Unmarshal(mfBytes, &manifest); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("invalid %s: %w", bundleManifestName, err)
	}
	if manifest.Entry == "" {
		_ = f.Close()
		return nil, fmt.Errorf("%s has empty entry", bundleManifestName)
	}
	normEntry, err := normalizeAssetPath(manifest.Entry)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("invalid manifest entry: %w", err)
	}
	manifest.Entry = normEntry
	if _, exists := files[manifest.Entry]; !exists {
		_ = f.Close()
		return nil, fmt.Errorf("bundle entry script %q not found in archive", manifest.Entry)
	}

	return &embeddedBundle{
		file:      f,
		zr:        zr,
		manifest:  manifest,
		files:     files,
		assetList: assetList,
	}, nil
}

func runBundle(b *embeddedBundle, argv []string) int {
	rt := runtime.New(runtime.Options{Assets: b})
	defer rt.Close()

	// Insert directly after package.preload so built-in LuaGo modules keep priority,
	// while embedded Lua modules resolve before the local filesystem.
	rt.InsertPackageLoader(2, b.packageLoader)

	exeName := "luago"
	var scriptArgs []string
	if len(argv) > 0 {
		exeName = argv[0]
		scriptArgs = argv[1:]
	}
	rt.SetArgs(exeName, b.manifest.Entry, scriptArgs)

	src, err := b.ReadAsset(b.manifest.Entry)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := rt.DoNamedString(string(src), "@"+b.manifest.Entry); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type buildOptions struct {
	EntryPath  string
	OutputPath string
	DirPath    string
	StubPath   string
	GUI        bool
}

func printBuildUsage(w io.Writer, exeName string) {
	fmt.Fprintf(w, "Usage: %s build [options] <entry.lua>\n\n", exeName)
	fmt.Fprintln(w, "Erstellt eine eigenständige ausführbare Datei mit eingebettetem Lua-Skript (und optionalen Assets/Modulen).")
	fmt.Fprintln(w, "\nOptions:")
	fmt.Fprintln(w, "  -o <path>       Ausgabepfad der erzeugten Datei (Standard: <entry>.exe)")
	fmt.Fprintln(w, "  --gui           GUI-Stub ohne Konsolenfenster verwenden (luagow.exe)")
	fmt.Fprintln(w, "  --dir <path>    Komplettes Verzeichnis (Module & Assets) einbetten")
	fmt.Fprintln(w, "  --stub <path>   Explizite Basis-Executable als Stub verwenden")
	fmt.Fprintln(w, "  -h, --help      Diese Hilfe anzeigen")
}

func parseBuildArgs(args []string) (buildOptions, bool, error) {
	var opts buildOptions
	var positional []string

	splitEq := func(arg string) (name, val string, hasEq bool) {
		if idx := strings.IndexByte(arg, '='); idx >= 0 {
			return arg[:idx], arg[idx+1:], true
		}
		return arg, "", false
	}

	takeValue := func(i int, name, inline string, hasEq bool) (string, int, error) {
		if hasEq {
			return inline, i, nil
		}
		if i+1 >= len(args) {
			return "", i, fmt.Errorf("option %s requires a value", name)
		}
		return args[i+1], i + 1, nil
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		name, inline, hasEq := splitEq(arg)
		switch name {
		case "-h", "--help", "-help":
			return opts, true, nil
		case "-gui", "--gui":
			if hasEq {
				switch strings.ToLower(inline) {
				case "1", "true", "yes":
					opts.GUI = true
				case "0", "false", "no":
					opts.GUI = false
				default:
					return opts, false, fmt.Errorf("invalid boolean value for %s: %q", name, inline)
				}
			} else {
				opts.GUI = true
			}
		case "-o", "--o", "--output", "-output":
			v, nextI, err := takeValue(i, name, inline, hasEq)
			if err != nil {
				return opts, false, err
			}
			opts.OutputPath = v
			i = nextI
		case "-dir", "--dir":
			v, nextI, err := takeValue(i, name, inline, hasEq)
			if err != nil {
				return opts, false, err
			}
			opts.DirPath = v
			i = nextI
		case "-stub", "--stub":
			v, nextI, err := takeValue(i, name, inline, hasEq)
			if err != nil {
				return opts, false, err
			}
			opts.StubPath = v
			i = nextI
		default:
			return opts, false, fmt.Errorf("unknown build option: %s", name)
		}
	}

	if len(positional) == 0 {
		return opts, false, errors.New("missing entry script (<entry.lua>)")
	}
	if len(positional) > 1 {
		return opts, false, fmt.Errorf("expected a single entry script, got %d", len(positional))
	}
	opts.EntryPath = positional[0]
	return opts, false, nil
}

func resolveStubPath(opts buildOptions, currentExe string) (string, error) {
	if opts.StubPath != "" {
		info, err := os.Stat(opts.StubPath)
		if err != nil {
			return "", fmt.Errorf("stub not found: %w", err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("stub path is a directory: %s", opts.StubPath)
		}
		return filepath.Abs(opts.StubPath)
	}
	if opts.GUI {
		guiName := "luagow"
		if goruntime.GOOS == "windows" || strings.EqualFold(filepath.Ext(currentExe), ".exe") {
			guiName = "luagow.exe"
		}
		candidate := filepath.Join(filepath.Dir(currentExe), guiName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return filepath.Abs(candidate)
		}
		return "", fmt.Errorf("GUI-Stub nicht gefunden (%s): luagow.exe muss neben luago.exe liegen oder via --stub angegeben werden", candidate)
	}
	return filepath.Abs(currentExe)
}

func baseExecutableLength(p string) (int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	payloadLen, ok, err := readBundleFooter(f, info.Size())
	if err != nil {
		return 0, err
	}
	if !ok {
		return info.Size(), nil
	}
	return info.Size() - bundleFooterSize - int64(payloadLen), nil
}

func sameFilePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if goruntime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func buildBundle(opts buildOptions, currentExe string) (writtenFiles int, totalBytes int64, outPath string, err error) {
	entryAbs, err := filepath.Abs(opts.EntryPath)
	if err != nil {
		return 0, 0, "", err
	}
	entryInfo, err := os.Stat(entryAbs)
	if err != nil {
		return 0, 0, "", fmt.Errorf("entry script not found: %w", err)
	}
	if entryInfo.IsDir() {
		return 0, 0, "", fmt.Errorf("entry script is a directory: %s", entryAbs)
	}

	stubAbs, err := resolveStubPath(opts, currentExe)
	if err != nil {
		return 0, 0, "", err
	}

	out := opts.OutputPath
	if out == "" {
		base := strings.TrimSuffix(entryAbs, filepath.Ext(entryAbs))
		if goruntime.GOOS == "windows" || strings.EqualFold(filepath.Ext(stubAbs), ".exe") {
			out = base + ".exe"
		} else {
			out = base
		}
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return 0, 0, "", err
	}
	if sameFilePath(outAbs, stubAbs) {
		return 0, 0, "", fmt.Errorf("output path must not overwrite stub executable: %s", outAbs)
	}

	baseLen, err := baseExecutableLength(stubAbs)
	if err != nil {
		return 0, 0, "", err
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	added := make(map[string]struct{})
	addFile := func(zipName, diskPath string) error {
		norm, normErr := normalizeAssetPath(zipName)
		if normErr != nil {
			return normErr
		}
		if norm == bundleManifestName {
			return fmt.Errorf("reserved file name in bundle: %s", bundleManifestName)
		}
		if _, exists := added[norm]; exists {
			return nil
		}
		data, readErr := os.ReadFile(diskPath)
		if readErr != nil {
			return readErr
		}
		w, createErr := zw.Create(norm)
		if createErr != nil {
			return createErr
		}
		if _, writeErr := w.Write(data); writeErr != nil {
			return writeErr
		}
		added[norm] = struct{}{}
		writtenFiles++
		return nil
	}

	var manifestEntry string
	if opts.DirPath != "" {
		dirAbs, absErr := filepath.Abs(opts.DirPath)
		if absErr != nil {
			return 0, 0, "", absErr
		}
		dirInfo, statErr := os.Stat(dirAbs)
		if statErr != nil {
			return 0, 0, "", fmt.Errorf("bundle directory not found: %w", statErr)
		}
		if !dirInfo.IsDir() {
			return 0, 0, "", fmt.Errorf("bundle dir is not a directory: %s", dirAbs)
		}

		walkErr := filepath.WalkDir(dirAbs, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				base := d.Name()
				if p != dirAbs && (base == ".git" || base == "dist") {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if sameFilePath(p, outAbs) {
				return nil
			}
			rel, relErr := filepath.Rel(dirAbs, p)
			if relErr != nil {
				return relErr
			}
			zipName := filepath.ToSlash(rel)
			if addErr := addFile(zipName, p); addErr != nil {
				return addErr
			}
			if sameFilePath(p, entryAbs) {
				manifestEntry = zipName
			}
			return nil
		})
		if walkErr != nil {
			return 0, 0, "", walkErr
		}

		if manifestEntry == "" {
			manifestEntry = filepath.ToSlash(filepath.Base(entryAbs))
			if addErr := addFile(manifestEntry, entryAbs); addErr != nil {
				return 0, 0, "", addErr
			}
		}
	} else {
		manifestEntry = filepath.ToSlash(filepath.Base(entryAbs))
		if addErr := addFile(manifestEntry, entryAbs); addErr != nil {
			return 0, 0, "", addErr
		}
	}

	manifestBytes, err := json.Marshal(bundleManifest{
		Version: bundleFormatVer,
		Entry:   manifestEntry,
	})
	if err != nil {
		return 0, 0, "", err
	}
	mw, err := zw.Create(bundleManifestName)
	if err != nil {
		return 0, 0, "", err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		return 0, 0, "", err
	}
	if err := zw.Close(); err != nil {
		return 0, 0, "", err
	}

	if err := os.MkdirAll(filepath.Dir(outAbs), 0o755); err != nil {
		return 0, 0, "", err
	}

	stubFile, err := os.Open(stubAbs)
	if err != nil {
		return 0, 0, "", err
	}
	defer stubFile.Close()

	outFile, err := os.OpenFile(outAbs, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return 0, 0, "", err
	}
	cleanupOut := true
	defer func() {
		if cleanupOut {
			_ = outFile.Close()
			_ = os.Remove(outAbs)
		}
	}()

	nBase, err := io.CopyN(outFile, stubFile, baseLen)
	if err != nil {
		return 0, 0, "", fmt.Errorf("failed copying stub executable: %w", err)
	}
	payloadBytes := zipBuf.Bytes()
	nZip, err := outFile.Write(payloadBytes)
	if err != nil {
		return 0, 0, "", fmt.Errorf("failed writing bundle payload: %w", err)
	}
	var footer [bundleFooterSize]byte
	binary.LittleEndian.PutUint64(footer[:8], uint64(len(payloadBytes)))
	copy(footer[8:], bundleMagic)
	nFooter, err := outFile.Write(footer[:])
	if err != nil {
		return 0, 0, "", fmt.Errorf("failed writing bundle footer: %w", err)
	}
	if err := outFile.Close(); err != nil {
		return 0, 0, "", err
	}
	cleanupOut = false

	totalBytes = nBase + int64(nZip) + int64(nFooter)
	return writtenFiles, totalBytes, outAbs, nil
}

func runBuildCommand(exeName string, args []string) int {
	opts, showHelp, err := parseBuildArgs(args)
	if showHelp {
		printBuildUsage(os.Stderr, exeName)
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "build error: %v\n\n", err)
		printBuildUsage(os.Stderr, exeName)
		return 2
	}

	currentExe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "build error:", err)
		return 1
	}

	filesCount, totalBytes, outPath, err := buildBundle(opts, currentExe)
	if err != nil {
		fmt.Fprintln(os.Stderr, "build error:", err)
		return 1
	}

	mode := "console"
	if opts.GUI {
		mode = "gui"
	}
	fmt.Printf("Built %s (%s, %d file(s), %.2f MB)\n",
		outPath, mode, filesCount, float64(totalBytes)/(1024*1024))
	return 0
}
