package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

const (
	zipReaderMT = "luago.archive.zip_reader"
	zipWriterMT = "luago.archive.zip_writer"
)

// ArchiveLoader returns the Lua module loader for `require("archive")`.
func ArchiveLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		registerZipReaderMT(L)
		registerZipWriterMT(L)

		mod := L.NewTable()
		L.SetField(mod, "zip_list", L.NewFunction(archiveZipList))
		L.SetField(mod, "zip_read", L.NewFunction(archiveZipRead))
		L.SetField(mod, "zip_extract", L.NewFunction(archiveZipExtract))
		L.SetField(mod, "zip_create", L.NewFunction(archiveZipCreate))
		L.SetField(mod, "open_zip", L.NewFunction(archiveOpenZip))
		L.SetField(mod, "create_zip", L.NewFunction(archiveCreateZip))
		L.SetField(mod, "tar_list", L.NewFunction(archiveTarList))
		L.SetField(mod, "tar_read", L.NewFunction(archiveTarRead))
		L.SetField(mod, "tar_extract", L.NewFunction(archiveTarExtract))
		L.SetField(mod, "tar_create", L.NewFunction(archiveTarCreate))
		L.Push(mod)
		return 1
	}
}

func normalizeEntryName(name string) string {
	s := strings.ReplaceAll(name, "\\", "/")
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	return path.Clean(s)
}

// safeExtractPath prevents Zip-Slip / path-traversal attacks when extracting
// ZIP or TAR entries into dstDir.
func safeExtractPath(dstDir, entryName string) (string, error) {
	if strings.ContainsRune(entryName, '\x00') {
		return "", fmt.Errorf("unsafe archive path (NUL byte): %q", entryName)
	}
	slash := strings.ReplaceAll(entryName, "\\", "/")
	if strings.HasPrefix(slash, "/") {
		return "", fmt.Errorf("unsafe archive path (absolute): %q", entryName)
	}
	// Reject Windows drive-letter prefixes like "C:" or "C:/foo".
	if len(slash) >= 2 && ((slash[0] >= 'A' && slash[0] <= 'Z') || (slash[0] >= 'a' && slash[0] <= 'z')) && slash[1] == ':' {
		return "", fmt.Errorf("unsafe archive path (drive letter): %q", entryName)
	}
	for _, seg := range strings.Split(slash, "/") {
		if seg == ".." {
			return "", fmt.Errorf("unsafe archive path (traversal): %q", entryName)
		}
	}

	dstAbs, err := filepath.Abs(dstDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(dstAbs, filepath.FromSlash(slash))
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}

	rel, err := filepath.Rel(dstAbs, targetAbs)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe archive path (escapes target dir): %q", entryName)
	}
	return targetAbs, nil
}

// --- ZIP Reader handle ---

type zipReaderHandle struct {
	rc     *zip.ReadCloser
	closed bool
}

func (h *zipReaderHandle) close() error {
	if h.closed {
		return nil
	}
	h.closed = true
	return h.rc.Close()
}

func (h *zipReaderHandle) find(name string) *zip.File {
	want := normalizeEntryName(name)
	for _, f := range h.rc.File {
		if normalizeEntryName(f.Name) == want {
			return f
		}
	}
	return nil
}

func (h *zipReaderHandle) list(L *lua.LState) *lua.LTable {
	tbl := L.CreateTable(len(h.rc.File), 0)
	for i, f := range h.rc.File {
		info := f.FileInfo()
		row := L.NewTable()
		row.RawSetString("name", lua.LString(strings.ReplaceAll(f.Name, "\\", "/")))
		row.RawSetString("size", lua.LNumber(f.UncompressedSize64))
		row.RawSetString("compressed_size", lua.LNumber(f.CompressedSize64))
		row.RawSetString("is_dir", lua.LBool(info.IsDir()))
		row.RawSetString("mod_time", lua.LNumber(f.Modified.Unix()))
		tbl.RawSetInt(i+1, row)
	}
	return tbl
}

func (h *zipReaderHandle) read(name string) ([]byte, error) {
	f := h.find(name)
	if f == nil {
		return nil, fmt.Errorf("zip entry not found: %s", name)
	}
	if f.FileInfo().IsDir() {
		return nil, fmt.Errorf("zip entry is a directory: %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (h *zipReaderHandle) extractTo(dstDir string) (int, error) {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return 0, err
	}
	count := 0
	for _, f := range h.rc.File {
		target, err := safeExtractPath(dstDir, f.Name)
		if err != nil {
			return count, err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return count, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return count, err
		}
		rc, err := f.Open()
		if err != nil {
			return count, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = rc.Close()
			return count, err
		}
		_, copyErr := io.Copy(out, rc)
		closeOut := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return count, copyErr
		}
		if closeOut != nil {
			return count, closeOut
		}
		count++
	}
	return count, nil
}

func checkZipReader(L *lua.LState) *zipReaderHandle {
	ud := L.CheckUserData(1)
	h, ok := ud.Value.(*zipReaderHandle)
	if !ok {
		L.ArgError(1, "zip_reader expected")
	}
	return h
}

func registerZipReaderMT(L *lua.LState) {
	mt := L.NewTypeMetatable(zipReaderMT)
	methods := L.NewTable()
	L.SetField(methods, "list", L.NewFunction(func(L *lua.LState) int {
		h := checkZipReader(L)
		if h.closed {
			return pushError(L, errors.New("zip reader is closed"))
		}
		L.Push(h.list(L))
		return 1
	}))
	L.SetField(methods, "exists", L.NewFunction(func(L *lua.LState) int {
		h := checkZipReader(L)
		if h.closed {
			return pushError(L, errors.New("zip reader is closed"))
		}
		L.Push(lua.LBool(h.find(L.CheckString(2)) != nil))
		return 1
	}))
	L.SetField(methods, "read", L.NewFunction(func(L *lua.LState) int {
		h := checkZipReader(L)
		if h.closed {
			return pushError(L, errors.New("zip reader is closed"))
		}
		data, err := h.read(L.CheckString(2))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LString(string(data)))
		return 1
	}))
	L.SetField(methods, "extract_to", L.NewFunction(func(L *lua.LState) int {
		h := checkZipReader(L)
		if h.closed {
			return pushError(L, errors.New("zip reader is closed"))
		}
		n, err := h.extractTo(L.CheckString(2))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LNumber(n))
		return 1
	}))
	L.SetField(methods, "close", L.NewFunction(func(L *lua.LState) int {
		h := checkZipReader(L)
		if err := h.close(); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(mt, "__index", methods)
}

// --- ZIP Writer handle ---

type zipWriterHandle struct {
	file   *os.File
	zw     *zip.Writer
	count  int
	closed bool
}

func (h *zipWriterHandle) close() error {
	if h.closed {
		return nil
	}
	h.closed = true
	zerr := h.zw.Close()
	ferr := h.file.Close()
	if zerr != nil {
		return zerr
	}
	return ferr
}

func (h *zipWriterHandle) addBytes(name string, data []byte) error {
	norm := normalizeEntryName(name)
	if norm == "." || norm == "" || strings.HasPrefix(norm, "..") {
		return fmt.Errorf("invalid zip entry name: %q", name)
	}
	w, err := h.zw.Create(norm)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	h.count++
	return nil
}

func (h *zipWriterHandle) addFile(name, diskPath string) error {
	data, err := os.ReadFile(diskPath)
	if err != nil {
		return err
	}
	return h.addBytes(name, data)
}

func (h *zipWriterHandle) addDir(dirPath, prefix string) (int, error) {
	dirAbs, err := filepath.Abs(dirPath)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(dirAbs)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("not a directory: %s", dirPath)
	}
	added := 0
	err = filepath.WalkDir(dirAbs, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dirAbs, p)
		if err != nil {
			return err
		}
		entryName := filepath.ToSlash(rel)
		if prefix != "" {
			entryName = normalizeEntryName(prefix + "/" + entryName)
		}
		if err := h.addFile(entryName, p); err != nil {
			return err
		}
		added++
		return nil
	})
	return added, err
}

func checkZipWriter(L *lua.LState) *zipWriterHandle {
	ud := L.CheckUserData(1)
	h, ok := ud.Value.(*zipWriterHandle)
	if !ok {
		L.ArgError(1, "zip_writer expected")
	}
	return h
}

func registerZipWriterMT(L *lua.LState) {
	mt := L.NewTypeMetatable(zipWriterMT)
	methods := L.NewTable()
	L.SetField(methods, "add_bytes", L.NewFunction(func(L *lua.LState) int {
		h := checkZipWriter(L)
		if h.closed {
			return pushError(L, errors.New("zip writer is closed"))
		}
		name := L.CheckString(2)
		data, ok := buffer.AsBytes(L.CheckAny(3))
		if !ok {
			L.ArgError(3, "string or buffer expected")
		}
		if err := h.addBytes(name, data); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "add_file", L.NewFunction(func(L *lua.LState) int {
		h := checkZipWriter(L)
		if h.closed {
			return pushError(L, errors.New("zip writer is closed"))
		}
		if err := h.addFile(L.CheckString(2), L.CheckString(3)); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(methods, "add_dir", L.NewFunction(func(L *lua.LState) int {
		h := checkZipWriter(L)
		if h.closed {
			return pushError(L, errors.New("zip writer is closed"))
		}
		n, err := h.addDir(L.CheckString(2), L.OptString(3, ""))
		if err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LNumber(n))
		return 1
	}))
	L.SetField(methods, "close", L.NewFunction(func(L *lua.LState) int {
		h := checkZipWriter(L)
		if err := h.close(); err != nil {
			return pushError(L, err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
	L.SetField(mt, "__index", methods)
}

func archiveOpenZip(L *lua.LState) int {
	rc, err := zip.OpenReader(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	ud := L.NewUserData()
	ud.Value = &zipReaderHandle{rc: rc}
	L.SetMetatable(ud, L.GetTypeMetatable(zipReaderMT))
	L.Push(ud)
	return 1
}

func archiveCreateZip(L *lua.LState) int {
	zipPath := L.CheckString(1)
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		return pushError(L, err)
	}
	f, err := os.OpenFile(zipPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return pushError(L, err)
	}
	ud := L.NewUserData()
	ud.Value = &zipWriterHandle{file: f, zw: zip.NewWriter(f)}
	L.SetMetatable(ud, L.GetTypeMetatable(zipWriterMT))
	L.Push(ud)
	return 1
}

func archiveZipList(L *lua.LState) int {
	rc, err := zip.OpenReader(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	defer rc.Close()
	h := &zipReaderHandle{rc: rc}
	L.Push(h.list(L))
	return 1
}

func archiveZipRead(L *lua.LState) int {
	rc, err := zip.OpenReader(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	defer rc.Close()
	h := &zipReaderHandle{rc: rc}
	data, err := h.read(L.CheckString(2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(data)))
	return 1
}

func archiveZipExtract(L *lua.LState) int {
	rc, err := zip.OpenReader(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	defer rc.Close()
	h := &zipReaderHandle{rc: rc}
	n, err := h.extractTo(L.CheckString(2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LNumber(n))
	return 1
}

func collectMapEntries(tbl *lua.LTable) ([]string, map[string][]byte, error) {
	var keys []string
	dataMap := make(map[string][]byte)
	var convErr error
	tbl.ForEach(func(k, v lua.LValue) {
		if convErr != nil {
			return
		}
		ks, ok := k.(lua.LString)
		if !ok {
			convErr = fmt.Errorf("archive entry key must be a string, got %s", k.Type().String())
			return
		}
		raw, ok := buffer.AsBytes(v)
		if !ok {
			convErr = fmt.Errorf("archive entry %q value must be string or buffer", string(ks))
			return
		}
		key := string(ks)
		keys = append(keys, key)
		dataMap[key] = raw
	})
	if convErr != nil {
		return nil, nil, convErr
	}
	sort.Strings(keys)
	return keys, dataMap, nil
}

func archiveZipCreate(L *lua.LState) int {
	zipPath := L.CheckString(1)
	src := L.CheckAny(2)

	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		return pushError(L, err)
	}
	f, err := os.OpenFile(zipPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return pushError(L, err)
	}
	h := &zipWriterHandle{file: f, zw: zip.NewWriter(f)}

	var buildErr error
	switch v := src.(type) {
	case lua.LString:
		_, buildErr = h.addDir(string(v), "")
	case *lua.LTable:
		keys, dataMap, err := collectMapEntries(v)
		if err != nil {
			buildErr = err
		} else {
			for _, k := range keys {
				if err := h.addBytes(k, dataMap[k]); err != nil {
					buildErr = err
					break
				}
			}
		}
	default:
		buildErr = fmt.Errorf("expected directory path string or map table, got %s", src.Type().String())
	}

	closeErr := h.close()
	if buildErr != nil {
		_ = os.Remove(zipPath)
		return pushError(L, buildErr)
	}
	if closeErr != nil {
		return pushError(L, closeErr)
	}
	L.Push(lua.LNumber(h.count))
	return 1
}

// --- TAR / TAR.GZ helpers ---

func openTarReader(tarPath string) (*tar.Reader, func() error, error) {
	f, err := os.Open(tarPath)
	if err != nil {
		return nil, nil, err
	}
	var magic [2]byte
	n, _ := io.ReadFull(f, magic[:])
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if n == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gr, err := gzip.NewReader(f)
		if err != nil {
			_ = f.Close()
			return nil, nil, err
		}
		closer := func() error {
			gerr := gr.Close()
			ferr := f.Close()
			if gerr != nil {
				return gerr
			}
			return ferr
		}
		return tar.NewReader(gr), closer, nil
	}
	return tar.NewReader(f), f.Close, nil
}

func archiveTarList(L *lua.LState) int {
	tr, closeFn, err := openTarReader(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	defer closeFn()

	tbl := L.NewTable()
	idx := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return pushError(L, err)
		}
		idx++
		row := L.NewTable()
		row.RawSetString("name", lua.LString(strings.ReplaceAll(hdr.Name, "\\", "/")))
		row.RawSetString("size", lua.LNumber(hdr.Size))
		row.RawSetString("is_dir", lua.LBool(hdr.Typeflag == tar.TypeDir))
		row.RawSetString("mod_time", lua.LNumber(hdr.ModTime.Unix()))
		tbl.RawSetInt(idx, row)
	}
	L.Push(tbl)
	return 1
}

func archiveTarRead(L *lua.LState) int {
	tarPath := L.CheckString(1)
	want := normalizeEntryName(L.CheckString(2))

	tr, closeFn, err := openTarReader(tarPath)
	if err != nil {
		return pushError(L, err)
	}
	defer closeFn()

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return pushError(L, err)
		}
		if normalizeEntryName(hdr.Name) == want {
			if hdr.Typeflag == tar.TypeDir {
				return pushError(L, fmt.Errorf("tar entry is a directory: %s", hdr.Name))
			}
			data, err := io.ReadAll(tr)
			if err != nil {
				return pushError(L, err)
			}
			L.Push(lua.LString(string(data)))
			return 1
		}
	}
	return pushError(L, fmt.Errorf("tar entry not found: %s", want))
}

func extractTarTo(tarPath, dstDir string) (int, error) {
	tr, closeFn, err := openTarReader(tarPath)
	if err != nil {
		return 0, err
	}
	defer closeFn()

	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return 0, err
	}
	count := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return count, err
		}
		target, err := safeExtractPath(dstDir, hdr.Name)
		if err != nil {
			return count, err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return count, err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return count, err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
			if err != nil {
				return count, err
			}
			_, copyErr := io.Copy(out, tr)
			closeOut := out.Close()
			if copyErr != nil {
				return count, copyErr
			}
			if closeOut != nil {
				return count, closeOut
			}
			count++
		}
	}
	return count, nil
}

func archiveTarExtract(L *lua.LState) int {
	n, err := extractTarTo(L.CheckString(1), L.CheckString(2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LNumber(n))
	return 1
}

func writeTarBytes(tw *tar.Writer, name string, data []byte, modTime time.Time) error {
	norm := normalizeEntryName(name)
	if norm == "." || norm == "" || strings.HasPrefix(norm, "..") {
		return fmt.Errorf("invalid tar entry name: %q", name)
	}
	hdr := &tar.Header{
		Name:    norm,
		Mode:    0o644,
		Size:    int64(len(data)),
		ModTime: modTime,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func archiveTarCreate(L *lua.LState) int {
	tarPath := L.CheckString(1)
	src := L.CheckAny(2)

	lower := strings.ToLower(tarPath)
	useGzip := strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
	if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
		opts := L.CheckTable(3)
		if gv := opts.RawGetString("gzip"); gv != lua.LNil {
			useGzip = lua.LVAsBool(gv)
		}
	}

	if err := os.MkdirAll(filepath.Dir(tarPath), 0o755); err != nil {
		return pushError(L, err)
	}
	f, err := os.OpenFile(tarPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return pushError(L, err)
	}

	var gw *gzip.Writer
	var dest io.Writer = f
	if useGzip {
		gw = gzip.NewWriter(f)
		dest = gw
	}
	tw := tar.NewWriter(dest)

	count := 0
	var buildErr error
	switch v := src.(type) {
	case lua.LString:
		dirAbs, err := filepath.Abs(string(v))
		if err != nil {
			buildErr = err
		} else {
			buildErr = filepath.WalkDir(dirAbs, func(p string, d fs.DirEntry, werr error) error {
				if werr != nil {
					return werr
				}
				if d.IsDir() || !d.Type().IsRegular() {
					return nil
				}
				rel, err := filepath.Rel(dirAbs, p)
				if err != nil {
					return err
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				modTime := time.Now()
				if info, ierr := d.Info(); ierr == nil {
					modTime = info.ModTime()
				}
				if err := writeTarBytes(tw, filepath.ToSlash(rel), data, modTime); err != nil {
					return err
				}
				count++
				return nil
			})
		}
	case *lua.LTable:
		keys, dataMap, err := collectMapEntries(v)
		if err != nil {
			buildErr = err
		} else {
			now := time.Now()
			for _, k := range keys {
				if err := writeTarBytes(tw, k, dataMap[k], now); err != nil {
					buildErr = err
					break
				}
				count++
			}
		}
	default:
		buildErr = fmt.Errorf("expected directory path string or map table, got %s", src.Type().String())
	}

	terr := tw.Close()
	var gerr error
	if gw != nil {
		gerr = gw.Close()
	}
	ferr := f.Close()

	if buildErr != nil {
		_ = os.Remove(tarPath)
		return pushError(L, buildErr)
	}
	if terr != nil {
		return pushError(L, terr)
	}
	if gerr != nil {
		return pushError(L, gerr)
	}
	if ferr != nil {
		return pushError(L, ferr)
	}
	L.Push(lua.LNumber(count))
	return 1
}
