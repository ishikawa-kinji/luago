# LuaGo System-Module (`path`, `fs`, `registry`, `process`)

Alle System-Module sind in **Pure Go (Zero-CGO)** umgesetzt und werden über `require(...)` geladen.

## Fehlerkonvention
- **Synchron:** Gibt bei Erfolg das Ergebnis (bzw. `true`) zurück, bei Fehlern `nil, err_string`.
- **Asynchron (`*_async`):** Nutzt den Event-Loop (`internal/eventloop`) und gibt ein `Promise` zurück.

---

## `require("path")`
- Konstanten: `sep`, `list_sep`
- Funktionen: `join(...)`, `clean(p)`, `dir(p)`, `base(p)`, `ext(p)`, `abs(p)`, `rel(base, target)`, `is_abs(p)`, `split(p)`, `to_slash(p)`, `from_slash(p)`, `match(pattern, name)`

## `require("fs")`
- **Synchron:**
  - `read_file(path)`, `write_file(path, data [, perm])`, `append_file(path, data [, perm])`
  - `exists(path)`, `is_dir(path)`, `is_file(path)`, `stat(path)`, `lstat(path)`
  - `mkdir(path [, perm])`, `mkdir_all(path [, perm])`, `remove(path)`, `remove_all(path)`
  - `rename(old, new)`, `copy_file(src, dst)`
  - `list_dir(path)`, `walk(root [, callback])` (Rückgabe `false` überspringt Verzeichnis/Rest), `glob(pattern)`
  - `cwd()`, `chdir(dir)`, `temp_dir([dir [, pattern]])`, `temp_file([dir [, pattern]])`
- **Asynchron (via `eventloop`):**
  - `read_file_async`, `write_file_async`, `append_file_async`, `stat_async`, `list_dir_async`, `copy_file_async`, `remove_all_async`

## `require("registry")` *(Windows; auf anderen Plattformen Stubs)*
- **Root-Konstanten:** `HKCR`, `HKCU`, `HKLM`, `HKU`, `HKCC` (lange Namen wie `HKEY_CURRENT_USER` werden ebenfalls akzeptiert)
- **Typ-Konstanten:** `SZ`, `EXPAND_SZ`, `DWORD`, `QWORD`, `BINARY`, `MULTI_SZ`, `NONE`
- **Direkte Funktionen:**
  - `create_key(root, subkey)`, `key_exists(root, subkey)`, `delete_key(root, subkey)`, `delete_tree(root, subkey)`
  - `get(root, subkey, name)` → `value, type_str`
  - `set(root, subkey, name, value [, type_str])` (Typ wird optional automatisch abgeleitet)
  - `delete_value(root, subkey, name)`, `list_subkeys(root, subkey)`, `list_values(root, subkey)`
  - `expand_string(s)`
- **Handle-API (`open(root, subkey [, access])`):**
  - `access`: `"read"` (Default), `"write"`, `"all"`
  - Methoden: `key:get(name)`, `key:set(name, value [, type])`, `key:delete_value(name)`, `key:subkeys()`, `key:values()`, `key:close()` (direkt mit `with(...)` / `defer.close(...)` nutzbar).
- **Hinweis zu Tests:** `tests/lua/registry_test.lua` führt Read-Only-Prüfungen immer aus und testet volles HKCU-Schreiben/Löschen, sobald Schreibrechte vorhanden sind (mit `LUAGO_REQUIRE_REGISTRY_WRITE=1` wird der Schreibtest verbindlich erzwungen).

## `require("process")`
- **Aktueller Prozess:** `pid()`, `ppid()`, `exe()`, `cwd()`, `chdir(dir)`, `getenv(key)` (`""` ≠ `nil`), `setenv(key, val)`, `unsetenv(key)`, `environ()`, `look_path(file)`, `exit([code])`
- **One-Shot-Ausführung:**
  - `exec(cmd [, args [, opts]])` → `{ stdout, stderr, exit_code, ok, timed_out }`
  - `exec_async(cmd [, args [, opts]])` → `Promise<{ stdout, stderr, exit_code, ok, timed_out }>`
  - Unterstützte Optionen: `args`, `dir`, `env`, `clear_env`, `stdin`, `timeout_ms`, `shell`
- **Streaming-Subprozesse (`spawn(cmd [, args [, opts]])`):**
  - Pipe-Modi über `stdin_mode`/`stdout`/`stderr`: `"pipe"` (Default), `"inherit"`, `"null"`
  - Methoden: `pid()`, `running()`, `write(data)`, `write_async(data)`, `close_stdin()`, `read_stdout([max])`, `read_stdout_line()`, `read_stdout_async([max])`, `read_stdout_line_async()`, `read_stderr([max])`, `read_stderr_line()`, `read_stderr_async([max])`, `read_stderr_line_async()`, `wait()`, `wait_async()`, `kill()`
