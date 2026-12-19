package fs

import (
	"context"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/eventloop"
)

// Loader returns the Lua module loader for `require("fs")`.
func Loader(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()

		L.SetField(mod, "read_file", L.NewFunction(fsReadFile))
		L.SetField(mod, "write_file", L.NewFunction(fsWriteFile))
		L.SetField(mod, "append_file", L.NewFunction(fsAppendFile))
		L.SetField(mod, "exists", L.NewFunction(fsExists))
		L.SetField(mod, "is_dir", L.NewFunction(fsIsDir))
		L.SetField(mod, "is_file", L.NewFunction(fsIsFile))
		L.SetField(mod, "stat", L.NewFunction(fsStat))
		L.SetField(mod, "lstat", L.NewFunction(fsLstat))
		L.SetField(mod, "mkdir", L.NewFunction(fsMkdir))
		L.SetField(mod, "mkdir_all", L.NewFunction(fsMkdirAll))
		L.SetField(mod, "remove", L.NewFunction(fsRemove))
		L.SetField(mod, "remove_all", L.NewFunction(fsRemoveAll))
		L.SetField(mod, "rename", L.NewFunction(fsRename))
		L.SetField(mod, "copy_file", L.NewFunction(fsCopyFile))
		L.SetField(mod, "list_dir", L.NewFunction(fsListDir))
		L.SetField(mod, "walk", L.NewFunction(fsWalk))
		L.SetField(mod, "glob", L.NewFunction(fsGlob))
		L.SetField(mod, "cwd", L.NewFunction(fsCwd))
		L.SetField(mod, "chdir", L.NewFunction(fsChdir))
		L.SetField(mod, "temp_dir", L.NewFunction(fsTempDir))
		L.SetField(mod, "temp_file", L.NewFunction(fsTempFile))

		// Async variants backed by the event loop
		L.SetField(mod, "read_file_async", L.NewFunction(makeReadFileAsync(loop)))
		L.SetField(mod, "write_file_async", L.NewFunction(makeWriteFileAsync(loop)))
		L.SetField(mod, "append_file_async", L.NewFunction(makeAppendFileAsync(loop)))
		L.SetField(mod, "stat_async", L.NewFunction(makeStatAsync(loop)))
		L.SetField(mod, "list_dir_async", L.NewFunction(makeListDirAsync(loop)))
		L.SetField(mod, "copy_file_async", L.NewFunction(makeCopyFileAsync(loop)))
		L.SetField(mod, "remove_all_async", L.NewFunction(makeRemoveAllAsync(loop)))

		L.Push(mod)
		return 1
	}
}

func pushError(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

type fileStat struct {
	name      string
	size      int64
	mode      string
	modTime   int64
	isDir     bool
	isFile    bool
	isSymlink bool
}

func makeFileStat(info os.FileInfo) fileStat {
	mode := info.Mode()
	return fileStat{
		name:      info.Name(),
		size:      info.Size(),
		mode:      mode.String(),
		modTime:   info.ModTime().Unix(),
		isDir:     info.IsDir(),
		isFile:    mode.IsRegular(),
		isSymlink: mode&os.ModeSymlink != 0,
	}
}

func fileStatToTable(L *lua.LState, st fileStat) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("name", lua.LString(st.name))
	tbl.RawSetString("size", lua.LNumber(st.size))
	tbl.RawSetString("mode", lua.LString(st.mode))
	tbl.RawSetString("mod_time", lua.LNumber(st.modTime))
	tbl.RawSetString("is_dir", lua.LBool(st.isDir))
	tbl.RawSetString("is_file", lua.LBool(st.isFile))
	tbl.RawSetString("is_symlink", lua.LBool(st.isSymlink))
	return tbl
}

type dirEntryInfo struct {
	name    string
	isDir   bool
	isFile  bool
	size    int64
	modTime int64
}

func readDirEntries(dirPath string) ([]dirEntryInfo, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}
	out := make([]dirEntryInfo, 0, len(entries))
	for _, e := range entries {
		item := dirEntryInfo{
			name:   e.Name(),
			isDir:  e.IsDir(),
			isFile: e.Type().IsRegular(),
		}
		if info, infoErr := e.Info(); infoErr == nil {
			item.size = info.Size()
			item.modTime = info.ModTime().Unix()
			item.isFile = info.Mode().IsRegular()
		}
		out = append(out, item)
	}
	return out, nil
}

func dirEntriesToTable(L *lua.LState, entries []dirEntryInfo) *lua.LTable {
	tbl := L.CreateTable(len(entries), 0)
	for i, e := range entries {
		item := L.NewTable()
		item.RawSetString("name", lua.LString(e.name))
		item.RawSetString("is_dir", lua.LBool(e.isDir))
		item.RawSetString("is_file", lua.LBool(e.isFile))
		item.RawSetString("size", lua.LNumber(e.size))
		item.RawSetString("mod_time", lua.LNumber(e.modTime))
		tbl.RawSetInt(i+1, item)
	}
	return tbl
}

func appendFileData(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, perm)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func copyFileData(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return 0, err
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return 0, err
	}

	n, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return 0, copyErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	return n, nil
}

func fsReadFile(L *lua.LState) int {
	data, err := os.ReadFile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(string(data)))
	return 1
}

func fsWriteFile(L *lua.LState) int {
	path := L.CheckString(1)
	data := L.CheckString(2)
	perm := os.FileMode(L.OptInt(3, 0644))
	if err := os.WriteFile(path, []byte(data), perm); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsAppendFile(L *lua.LState) int {
	path := L.CheckString(1)
	data := L.CheckString(2)
	perm := os.FileMode(L.OptInt(3, 0644))
	if err := appendFileData(path, []byte(data), perm); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsExists(L *lua.LState) int {
	_, err := os.Stat(L.CheckString(1))
	L.Push(lua.LBool(err == nil))
	return 1
}

func fsIsDir(L *lua.LState) int {
	info, err := os.Stat(L.CheckString(1))
	L.Push(lua.LBool(err == nil && info.IsDir()))
	return 1
}

func fsIsFile(L *lua.LState) int {
	info, err := os.Stat(L.CheckString(1))
	L.Push(lua.LBool(err == nil && info.Mode().IsRegular()))
	return 1
}

func fsStat(L *lua.LState) int {
	info, err := os.Stat(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(fileStatToTable(L, makeFileStat(info)))
	return 1
}

func fsLstat(L *lua.LState) int {
	info, err := os.Lstat(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(fileStatToTable(L, makeFileStat(info)))
	return 1
}

func fsMkdir(L *lua.LState) int {
	path := L.CheckString(1)
	perm := os.FileMode(L.OptInt(2, 0755))
	if err := os.Mkdir(path, perm); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsMkdirAll(L *lua.LState) int {
	path := L.CheckString(1)
	perm := os.FileMode(L.OptInt(2, 0755))
	if err := os.MkdirAll(path, perm); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsRemove(L *lua.LState) int {
	if err := os.Remove(L.CheckString(1)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsRemoveAll(L *lua.LState) int {
	if err := os.RemoveAll(L.CheckString(1)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsRename(L *lua.LState) int {
	if err := os.Rename(L.CheckString(1), L.CheckString(2)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsCopyFile(L *lua.LState) int {
	n, err := copyFileData(L.CheckString(1), L.CheckString(2))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LNumber(n))
	return 1
}

func fsListDir(L *lua.LState) int {
	entries, err := readDirEntries(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	L.Push(dirEntriesToTable(L, entries))
	return 1
}

func fsWalk(L *lua.LState) int {
	root := L.CheckString(1)
	var cb *lua.LFunction
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		cb = L.CheckFunction(2)
	}

	var results *lua.LTable
	count := 0
	if cb == nil {
		results = L.NewTable()
	}

	err := filepath.WalkDir(root, func(p string, d iofs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(root, p)
		var size int64
		var modTime int64
		if info, infoErr := d.Info(); infoErr == nil {
			size = info.Size()
			modTime = info.ModTime().Unix()
		}

		entry := L.NewTable()
		entry.RawSetString("path", lua.LString(p))
		entry.RawSetString("rel", lua.LString(rel))
		entry.RawSetString("name", lua.LString(d.Name()))
		entry.RawSetString("is_dir", lua.LBool(d.IsDir()))
		entry.RawSetString("size", lua.LNumber(size))
		entry.RawSetString("mod_time", lua.LNumber(modTime))

		if cb == nil {
			count++
			results.RawSetInt(count, entry)
			return nil
		}

		if err := L.CallByParam(lua.P{
			Fn:      cb,
			NRet:    1,
			Protect: true,
		}, entry); err != nil {
			return err
		}
		ret := L.Get(-1)
		L.Pop(1)
		if ret == lua.LFalse {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return pushError(L, err)
	}

	if cb == nil {
		L.Push(results)
		return 1
	}
	L.Push(lua.LTrue)
	return 1
}

func fsGlob(L *lua.LState) int {
	matches, err := filepath.Glob(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	tbl := L.CreateTable(len(matches), 0)
	for i, m := range matches {
		tbl.RawSetInt(i+1, lua.LString(m))
	}
	L.Push(tbl)
	return 1
}

func fsCwd(L *lua.LState) int {
	dir, err := os.Getwd()
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(dir))
	return 1
}

func fsChdir(L *lua.LState) int {
	if err := os.Chdir(L.CheckString(1)); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func fsTempDir(L *lua.LState) int {
	dir := L.OptString(1, "")
	pattern := L.OptString(2, "luago-*")
	created, err := os.MkdirTemp(dir, pattern)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(created))
	return 1
}

func fsTempFile(L *lua.LState) int {
	dir := L.OptString(1, "")
	pattern := L.OptString(2, "luago-*")
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return pushError(L, err)
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(name))
	return 1
}

// --- Async helpers ---

func makeReadFileAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return os.ReadFile(path)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LString(string(res.([]byte)))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func makeWriteFileAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		data := []byte(L.CheckString(2))
		perm := os.FileMode(L.OptInt(3, 0644))
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return nil, os.WriteFile(path, data, perm)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LTrue}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func makeAppendFileAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		data := []byte(L.CheckString(2))
		perm := os.FileMode(L.OptInt(3, 0644))
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return nil, appendFileData(path, data, perm)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LTrue}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func makeStatAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				info, err := os.Stat(path)
				if err != nil {
					return nil, err
				}
				return makeFileStat(info), nil
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{fileStatToTable(L, res.(fileStat))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func makeListDirAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return readDirEntries(path)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{dirEntriesToTable(L, res.([]dirEntryInfo))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func makeCopyFileAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		src := L.CheckString(1)
		dst := L.CheckString(2)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return copyFileData(src, dst)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LNumber(res.(int64))}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}

func makeRemoveAllAsync(loop *eventloop.Loop) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		p := loop.Go(
			func(ctx context.Context) (any, error) {
				return nil, os.RemoveAll(path)
			},
			func(L *lua.LState, res any) ([]lua.LValue, error) {
				return []lua.LValue{lua.LTrue}, nil
			},
		)
		L.Push(p.UserData(L))
		return 1
	}
}
