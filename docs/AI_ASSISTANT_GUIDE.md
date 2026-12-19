# LuaGo — Leitfaden & API-Referenz für KI-Assistenten

> **Verwendung:** Diese Datei ist bewusst **vollständig selbsttragend**. Gib sie einer beliebigen KI als Kontext (oder System-Prompt), damit sie ohne weitere Dateien fehlerfreie LuaGo-Skripte schreiben **und** zuverlässig beurteilen kann, wann der Go-Interpreter selbst erweitert werden muss.

---

## 1. Rolle & Arbeitsanweisung für die KI

Wenn der Anwender dich bittet, ein Skript oder Tool mit **LuaGo** zu erstellen:
1. **Nutze ausschließlich die unten dokumentierten realen APIs.** Erfinde keine LuaRocks-Pakete, keine C-Bindings (`ffi`, `luasocket`, `lfs`, `lsqlite3`, `cjson`, `lpeg`) und keine nicht existierenden Funktionen.
2. **Schreibe striktes Lua 5.1** (kompatibel mit `github.com/yuin/gopher-lua v1.1.2`) plus die eingebauten Erweiterungen (`utf8`, `bit32`, globales `with`/`scoped`, 33 `require(...)`-Module).
3. **Wähle Ressourcen-Sicherheit als Standard:** nutze `with(...)` für `:close()`-Handles und `scoped(function(defer) ... end)` für Temp-Ordner und mehrstufiges Aufräumen.
4. **Prüfe vorab die Machbarkeit:** Entscheide anhand von Abschnitt 5, ob die Aufgabe
   - direkt mit LuaGo-Bordmitteln lösbar ist (**Stufe 1**),
   - sauber an ein vorhandenes CLI-Tool über `process.exec`/`spawn` delegiert werden sollte (**Stufe 2**), oder
   - eine echte **Erweiterung des Go-Interpreters** erfordert (**Stufe 3**). Wenn Stufe 3 zutrifft, sage das dem Anwender offen und schlage die konkrete Go-Erweiterung nach Abschnitt 6 vor, statt Workarounds zu halluzinieren.

---

## 2. Harte Laufzeit- & Sprachregeln (Anti-Halluzinations-Checkliste)

- **Laufzeit:** Pure Go, **Zero-CGO** auf Windows (`luago.exe` für CLI, `luagow.exe` ohne Konsole für GUI). Statisch gelinkt — **keine DLLs/SOs nachladbar**, kein `package.loadlib`, kein LuaJIT-`ffi`, kein `string.dump` (Bytecode).
- **Lua-5.1-Syntax (häufigste Fehlerquellen!):**
  - ❌ `a // b` (Lua 5.3) → ✅ `math.floor(a / b)`
  - ❌ `goto label` / `::label::` (Lua 5.2) → ✅ strukturierte Schleifen/Funktionen
  - ❌ `"\xFF"` Hex-Escapes (Lua 5.2) → ✅ `"\255"` (dezimal) oder `string.char(0xff)`
  - ❌ `table.unpack(t)` / `table.pack(...)` (Lua 5.2) → ✅ `unpack(t, i, j)` / `{ n = select("#", ...), ... }`
  - ❌ `a & b`, `a | b`, `a ~ b`, `a << b` (Lua 5.3) → ✅ `bit32.band`, `bit32.bor`, `bit32.bxor`, `bit32.lshift`
  - ❌ `require("bit")` → ✅ `bit32` (global oder `require("bit32")`)
  - ❌ `os.setlocale("de_DE.UTF-8")` → ✅ nur `"C"` / `"POSIX"` unterstützt
- **Globale Symbole:** Standard-Lua-5.1-Bibliothek (`base`, `coroutine`, `package`, `string`, `table`, `math`, `io`, `os`, `debug`) + **`utf8`** + **`bit32`** + **`with`** + **`scoped`**. Alle übrigen 33 Module werden explizit per `require("...")` geladen.
- **Single-Threaded VM & Async-Regeln:**
  - `async.await(p)` darf **nur** innerhalb von `async.run(...)`, `async.spawn(...)`, `http.listen(...)`-Handlern, `window.run(...)` oder `ui.run(...)` stehen.
  - **NIEMALS** `pcall(...)` um `async.await(...)` legen (Lua-5.1-C-Call-Boundary!). Stattdessen **`async.pawait(p)`**, **`with(...)`** oder **`scoped(...)`** verwenden (diese erkennen Task-Coroutinen automatisch!).
  - Ein Skript nutzt entweder `window` im **Win32-Modus** (`backend = "win32"`) **oder** im **GPU-Modus** (`backend = "gpu"` / `run_gpu`), niemals beide gleichzeitig.
- **Fehlerkonventionen:**
  - Synchrone Funktionen: `wert` (bzw. `true`) oder `nil, err_string`. Bei `with(...)` immer `assert(...)` um Open-Aufrufe setzen!
  - Asynchrone Funktionen: liefern ein `Promise` (`p:status()` → `"pending"|"fulfilled"|"rejected"`).
  - `sqlite` `db:transaction(fn)`: führt bei Fehler automatisch `ROLLBACK` aus und wirft den Fehler als Lua-Error weiter.
- **Plattform:** Windows ist Primärplattform. Auf Linux/macOS sind `registry`, `clipboard`, `window` (Win32) und `ui` (Win32) nur Stubs (Linux/GTK-Backend für `ui` ist zukünftig geplant).

---

## 3. Vollständige API-Landkarte aller 33 `require(...)`-Module

*(Legende: `[with]` = Handle unterstützt `:close()` / `with(...)` / `defer.close(...)`; `[Win]` = aktuell Windows-only, sonst Stub; `[async]` = liefert `Promise`)*

### Laufzeit, Ressourcen & Concurrency
1. **`luago`**
   - Felder: `version`, `os`, `arch`, `go_version`, `bundled` (`bool`)
   - Funktionen: `read_asset(path)` → `string | nil, err`, `list_assets()` → `string[]` (sortiert, ohne `manifest.json`)
2. **`scope`** *(zusätzlich global: `with`, `scoped`)*
   - `with(res1 [, res2, ...], fn)` — LIFO-Cleanup für Context-Manager (`__enter`/`__exit` bzw. `enter`/`exit`; `return true` in `__exit` unterdrückt Fehler), `:close()`-Handles oder `{ value, cleanup_fn }`. Async-sicher!
   - `scoped(fn, ...)` — übergibt `defer` an `fn`: `defer(cleanup_fn, ...)` (liefert `{ cancel() }`), `defer.close(handle)` (gibt `handle` zurück), `defer.count()`. Async-sicher!
   - `scope.using(enter_fn, exit_fn)` — erzeugt Context-Manager-Objekt.
3. **`async`**
   - `run(fn, ...)`, `spawn(fn, ...)` → `Promise`, `await(p)`, `pawait(p)` → `ok, ...`, `sleep(ms)` `[async]`, `yield()`, `all(list)` `[async]`, `race(list)` `[async]`, `resolve(...)`, `reject(err)`, `defer()` → `promise, resolve, reject`.

### System, Dateien, Prozesse & Desktop
4. **`path`**
   - `sep`, `list_sep`, `join(...)`, `clean(p)`, `dir(p)`, `base(p)`, `ext(p)`, `abs(p)`, `rel(base, target)`, `is_abs(p)`, `split(p)`, `to_slash(p)`, `from_slash(p)`, `match(pattern, name)`.
5. **`fs`**
   - Sync: `read_file`, `write_file`, `append_file`, `exists`, `is_dir`, `is_file`, `stat`, `lstat`, `mkdir`, `mkdir_all`, `remove`, `remove_all`, `rename`, `copy_file`, `list_dir`, `walk(root, cb)` (`return false` überspringt Verzeichnis/Rest), `glob`, `cwd`, `chdir`, `temp_dir`, `temp_file`.
   - Async `[async]`: `read_file_async`, `write_file_async`, `append_file_async`, `stat_async`, `list_dir_async`, `copy_file_async`, `remove_all_async`.
6. **`registry`** `[Win]` `[with]`
   - Roots: `HKCR`, `HKCU`, `HKLM`, `HKU`, `HKCC`. Typen: `SZ`, `EXPAND_SZ`, `DWORD`, `QWORD`, `BINARY`, `MULTI_SZ`, `NONE`.
   - Direkt: `create_key`, `key_exists`, `delete_key`, `delete_tree`, `get(root, subkey, name)` → `val, type`, `set(root, subkey, name, val [, type])`, `delete_value`, `list_subkeys`, `list_values`, `expand_string`.
   - Handle: `open(root, subkey [, "read"|"write"|"all"])` → `:get`, `:set`, `:delete_value`, `:subkeys`, `:values`, `:close`.
7. **`process`**
   - Prozess: `pid`, `ppid`, `exe`, `cwd`, `chdir`, `getenv`, `setenv`, `unsetenv`, `environ`, `look_path`, `exit([code])`.
   - One-Shot: `exec(cmd [, args [, opts]])`, `exec_async(...)` `[async]` → `{ stdout, stderr, exit_code, ok, timed_out }`. `opts`: `args`, `dir`, `env`, `clear_env`, `stdin`, `timeout_ms`, `shell`.
   - Streaming: `spawn(cmd [, args [, opts]])` (`stdin_mode`/`stdout`/`stderr`: `"pipe"|"inherit"|"null"`), Methoden: `:pid`, `:running`, `:write`, `:write_async`, `:close_stdin`, `:read_stdout[_line][_async]`, `:read_stderr[_line][_async]`, `:wait`, `:wait_async`, `:kill`.
8. **`clipboard`** `[Win]`
   - `available()`, `has_text()`, `get_text()`, `set_text(str)`, `clear()`.

### Daten-, Konfigurations-, Kompressions- & Archivformate
9. **`buffer`**
   - Erzeugen: `new([str_or_cap_or_buf])`, `from_hex`, `from_bytes`.
   - Lesen/Schreiben: `len`, `remaining`, `pos`, `seek`, `reset`, `compact`, `to_string`, `to_hex`, `to_bytes`, `byte`, `set_byte`, `slice`, `write`, `read`, `read_all`, `read_line`, `{read,write}_{u8,u16_be,u16_le,u32_be,u32_le,i32_be,i32_le,f32_be,f32_le,f64_be,f64_le}`.
10. **`json`**
    - `null`, `array([tbl])`, `encode(val [, { pretty, indent }])`, `decode(str_or_buf)`.
11. **`base64`**
    - `encode`/`decode`, `encode_raw`/`decode_raw`, `encode_url`/`decode_url`, `encode_raw_url`/`decode_raw_url` (akzeptieren `string` und `buffer`).
12. **`crypto`**
    - Hashes: `md5`, `sha1`, `sha256`, `sha512` (optional `raw = true`).
    - Checksummen: `crc32`, `crc32c`, `adler32`.
    - Helfer: `hmac(algo, key, data [, raw])`, `constant_time_eq(a, b)`, `random_bytes(n)`, `hex_encode`, `hex_decode`, `hasher(algo)` (`:update`, `:digest`, `:sum32`, `:reset`).
    - *Hinweis:* **Keine** symmetrische/asymmetrische Verschlüsselung (AES/RSA/Ed25519) oder Passwort-KDF (Argon2/Bcrypt) eingebaut!
13. **`csv`**
    - `decode(data [, { delimiter, comment, lazy_quotes, trim_leading_space, headers }])` (mit `headers=true` → `rows, headers`), `encode(rows [, { delimiter, crlf, headers }])`, `read_file`, `write_file`.
14. **`xml`**
    - DOM `{ tag, attrs, text, children }`: `decode`, `encode(node [, { pretty, indent, header }])`, `find(node, tag)`, `find_all(node, tag)`, `read_file`, `write_file`.
15. **`ini`**
    - `decode(data [, { parse_types }])`, `encode(tbl)`, `read_file`, `write_file`, `parse_dotenv(data)`, `load_dotenv(path [, { override }])`.
16. **`yaml`**
    - `decode`, `decode_all`, `encode(val [, { indent }])`, `read_file`, `write_file`.
17. **`toml`**
    - `decode`, `encode(tbl)`, `read_file`, `write_file` (Root muss Key-Value-Tabelle sein).
18. **`compress`**
    - `gzip`/`gunzip`, `zlib_compress`/`zlib_decompress`, `deflate`/`inflate`, `zstd_compress(data [, "fastest"|"default"|"better"|"best"|1..4])`/`zstd_decompress`.
19. **`archive`** `[with]` (Handles)
    - ZIP: `zip_list`, `zip_read`, `zip_extract` (Zip-Slip-geschützt), `zip_create(path, dir_or_map)`. Handles: `open_zip(path)` (`:list`, `:exists`, `:read`, `:extract_to`, `:close`), `create_zip(path)` (`:add_bytes`, `:add_file`, `:add_dir`, `:close`).
    - TAR/TAR.GZ (Auto-Gzip-Erkennung): `tar_list`, `tar_read`, `tar_extract`, `tar_create(path, dir_or_map [, { gzip }])`.

### Netzwerk, Web, Text & CLI
20. **`net`** `[with]`
    - `tcp_connect(addr [, { timeout_ms }])` `[async]`, `tcp_listen(addr)`, `udp_bind(addr)`, `udp_connect(addr)`, `split_host_port`, `join_host_port`, `resolve_host` `[async]`.
    - `TcpListener`: `:addr`, `:accept([opts])` `[async]`, `:close`.
    - `TcpConn`: `:local_addr`, `:remote_addr`, `:read`, `:read_exact`, `:read_line`, `:write` (alle `[async]`), `:set_nodelay`, `:close_write`, `:close`.
    - `UdpSocket`: `:local_addr`, `:remote_addr`, `:send_to`, `:send`, `:recv_from`, `:recv` (alle `[async]`), `:close`.
21. **`http`** `[with]` (Server & Stream-Response)
    - Client `[async]`: `request(opts)`, `stream(url_or_opts [, opts])`, `get(url [, opts])`, `head`, `delete`, `post(url [, body [, opts]])`, `put`, `patch`.
      - `opts`: `method`, `url`, `headers`, `query`, `body`, `json`, `form`, `multipart`, `basic_auth`, `bearer`, `timeout_ms`, `follow_redirects`, `insecure_skip_verify`, `save_to`, `stream`.
      - `resp`: `{ status, status_text, ok, url, headers (lowercase), body, bytes_written, :json() }`.
      - Streaming (`stream = true` oder `http.stream(...)`, `timeout_ms` nur für Connect+Header): `:read([max [, { timeout_ms }]])` `[async]`, `:read_line([{ timeout_ms }])` `[async]` (Ollama/NDJSON), `:read_sse([{ timeout_ms }])` `[async]` (`{ event, data, id, retry } | nil`), `:read_all([{ timeout_ms }])` `[async]`, `:close()`.
    - URL (sync): `parse_url`, `encode_query`, `decode_query`.
    - Server: `listen(addr, handler [, { max_body_bytes }])` → `:addr`, `:url`, `:wait` `[async]`, `:close`; `serve(addr, handler [, opts])` `[async]`.
      - `handler(req, res)` läuft in einer Coroutine (`async.await` erlaubt!).
      - `req`: `{ method, path, raw_query, query, headers, body, remote_addr, :json() }`.
      - `res`: `:status`, `:header`, `:text`, `:html`, `:json`, `:bytes`, `:redirect`, `:file`, `:write_chunk(data)`, `:send_sse(ev_or_str)`.
22. **`regex`** *(Go RE2 — kein Backreference/Lookaround!)*
    - `compile(pat)` → Pattern mit `:pattern`, `:match`, `:find` (1-basiert!), `:find_all`, `:captures` (Array + benannte `(?P<name>...)`-Keys), `:captures_all`, `:replace(s, repl_or_fn)`, `:replace_literal`, `:split`.
    - Direkt: dieselben Namen + `quote_meta(s)`.
23. **`template`**
    - `compile(src [, opts])` (`:render(data)`), `render(src, data [, opts])`, `render_file(path, data [, opts])`.
    - `opts`: `html` (`bool`), `missing_key` (`"default"|"zero"|"error"`), `delims`.
    - Built-in-Funcs: `upper`, `lower`, `trim`, `join`, `replace`, `contains`, `has_prefix`, `has_suffix`, `default`, `json`.
24. **`cli`**
    - `parse(argv, { name, description, usage, flags = { { name, short, type = "string"|"int"|"number"|"bool", default, required, description } } })` → `{ flags, args, help, usage } | nil, err, usage`.
    - `usage(spec)`, `color(text, style)` (`NO_COLOR`-respektierend), `strip_ansi`, `table(headers, rows [, { padding, border = "simple"|"ascii"|"none" }])`, `progress_bar(cur, total [, width])`, `prompt(q [, def])`, `confirm(q [, def])`.
25. **`log`** `[with]` (Instanzen)
    - Standard-Logger (pro `LState` isoliert): `debug/info/warn/error(msg [, fields])`, `set_level`, `get_level`, `set_format("text"|"json")`, `set_output("stderr"|"stdout"|path)`, `close`.
    - Instanzen: `new([{ level, format, output, fields }])` → `:debug/info/warn/error`, `:with(extra_fields)`, `:set_level`, `:get_level`, `:set_format`, `:set_output`, `:close`.
26. **`uuid`**
    - `v4()`, `v7()` (zeitlich sortierbar), `is_valid(str)`, `version(str)`.

### Datenbank & Excel
27. **`sqlite`** `[with]`
    - `open([dsn])` (Default `":memory:"`).
    - DB: `:exec(sql [, params...])` → `{ rows_affected, last_insert_id }`, `:query` → `rows, cols`, `:query_one` → `row | nil`, `:query_value`, `:exec_async` `[async]`, `:query_async` `[async]`, `:transaction(function(tx) ... end)` (Auto-Commit/Rollback), `:is_open`, `:close`. Parameter als Varargs oder einzelnes Array-Table; `buffer` = BLOB.
28. **`xlsx`** `[with]`
    - `new()`, `open(path)`, `open_bytes(str_or_buf)`, `read_sheet(path [, sheet [, { headers }]])`, `write_sheet(path, rows [, { sheet, headers, start_row, bold_header }])`.
    - WB: `:sheets`, `:new_sheet`, `:delete_sheet`, `:rename_sheet`, `:set_active_sheet`, `:set_cell`, `:get_cell`, `:set_formula`, `:get_formula`, `:calc_cell`, `:get_rows`, `:set_row`, `:write_rows`, `:set_col_width`, `:save`, `:to_bytes`, `:close`.

### Audio, Zeit, Grafik & UI
29. **`audio`**
    - Eingebaut: **WAV, MP3, OGG, FLAC** + optionales `ffmpeg` (`set_ffmpeg(path|false|nil)`, `has_ffmpeg`, `ffmpeg_path`).
    - `load(path [, opts])`, `load_bytes(data [, opts])`, `stream(path [, opts])`, `from_pcm(data, sr [, ch])`, `tone(freq, ms [, { wave, volume }])`, `play(s_or_v [, opts])`, `master_volume`/`set_master_volume`, `active_voices`, `stop_all`, `pause_all`, `resume_all`, `sample_rate`, `supported_formats`.
    - `Sound`: `:play`, `:duration`, `:sample_rate`, `:channels`, `:samples`, `:format`, `:to_pcm`.
    - `Voice`: `:play`, `:pause`, `:resume`, `:stop`, `:close`, `:is_playing`, `:is_paused`, `:volume`/`set_volume`, `:pan`/`set_pan`, `:loop`/`set_loop`, `:position`, `:duration`, `:seek`.
30. **`time`**
    - `monotonic_ns/ms/sec`, `unix/unix_ms/unix_ns`, `format_rfc3339([sec])`, `parse_rfc3339(str)`, `sleep(ms)`, `sleep_async(ms)` `[async]`, `stopwatch()` (`:elapsed_ns/ms/sec`, `:lap`, `:reset`), `after(ms, fn)` (`:cancel`, `:active`), `every(ms, fn(dt, tick))` (`:stop`, `:active`), `set_high_resolution(bool)`, `is_high_resolution()`.
31. **`canvas`**
    - `new(w, h)`, `load_image(path)`, `load_image_bytes(data)`, `rgb`, `rgba`, `hex`.
    - Methoden: `:width`, `:height`, `:size`, `:resize`, `:get_pixel`, `:set_pixel`, `:set_color`, `:set_line_width`, `:set_clip`, `:reset_clip`, `:clear`, `:fill_rect`, `:stroke_rect`, `:fill_rounded_rect`, `:fill_circle`, `:stroke_circle`, `:draw_line`, `:fill_triangle`, `:fill_polygon`, `:stroke_polygon`, `:draw_text(s, x, y [, scale])`, `:measure_text`, `:draw_image(src, dx, dy [, opts])` (GPU zusätzlich: `rotation`, `origin_x/y`, `scale_x/y`), `:save_png`, `:to_png_bytes`.
32. **`window`** `[Win]` (Win32) / Cross-Platform (GPU)
    - `create({ title, width, height, backend = "win32"|"gpu", resizable, visible, vsync, ... })`, `run(win, { on_event, on_update, on_draw } [, { fps }])`, `run_gpu(win_opts, callbacks)`, `message_box(title, text [, buttons])`.
    - Methoden: `:backend`, `:canvas`, `:present`, `:poll_events`, `:is_open`, `:close`, `:title`/`set_title`, `:size`/`width`/`height`/`set_size`, `:set_pos`, `:show`/`hide`, `:is_key_down`, `:mouse_pos`, `:is_mouse_down`. GPU zusätzlich: `:set_fullscreen`/`is_fullscreen`, `:set_vsync`/`is_vsync`, `:fps`, `:tps`, `:is_key_just_pressed`, `:gamepads`, `:gamepad_name`, `:gamepad_axis`, `:gamepad_button`.
33. **`ui`** `[Win]` *(Linux/GTK-vorbereitet)*
    - `backend()`, `window({ title, width, height, padding, resizable, visible, content, on_close })`, `run(win)`.
    - Layout: `vbox`, `hbox`, `spacer`, `separator("horizontal"|"vertical")`.
    - Widgets: `label`, `button`, `input`, `textarea`, `checkbox`, `slider`, `progress`, `dropdown`/`select`, `listbox`, Custom-Control **`ui.canvas`** (`on_draw(c, w, h)`, `on_mouse_*`, `on_key_*`, `:redraw`, `:invalidate`, `:canvas`).
    - Dialoge: `message_box(title, text [, { owner, buttons, icon }])`, `open_file_dialog`, `save_file_dialog`, `select_folder_dialog`.

---

## 4. Kanonische Startvorlagen für KI-generierte Skripte

### CLI-Tool (`cli` + `scoped`/`defer` + `log` + `process.exit`)
```lua
local cli = require("cli")
local log = require("log")
local fs = require("fs")
local proc = require("process")

local parsed, err, usage = cli.parse(arg, {
    name = "mytool.lua",
    flags = {
        { name = "output", short = "o", type = "string", required = true, description = "Zieldatei" },
    },
})
if not parsed then io.stderr:write(err .. "\n" .. usage); proc.exit(2) end
if parsed.help then print(usage); proc.exit(0) end

scoped(function(defer)
    local tmp = assert(fs.temp_dir("", "work-*"))
    defer(fs.remove_all, tmp)
    log.info("Verarbeitung gestartet", { out = parsed.flags.output })
    -- ... Logik ...
end)
```

### Async HTTP/API-Client (`async` + `http` + `pawait`)
```lua
local async = require("async")
local http = require("http")

async.run(function()
    local ok, resp = async.pawait(http.get("https://example.com/api", { timeout_ms = 5000 }))
    if not ok or not resp.ok then
        io.stderr:write("HTTP-Fehler: " .. tostring(ok and resp.status or resp) .. "\n")
        return
    end
    local data, jerr = resp:json()
    assert(data, jerr)
end)
```

### Bundled Multi-File-App (läuft direkt & als `luago build`-`.exe`)
```lua
local lg = require("luago")
local fs = require("fs")
local path = require("path")

local script_dir = "."
if not lg.bundled then
    script_dir = path.dir(path.abs(arg[0] or "main.lua") or (arg[0] or "main.lua"))
    package.path = path.to_slash(path.join(script_dir, "?.lua")) .. ";" .. package.path
end

local function load_asset(rel)
    if lg.bundled then return lg.read_asset(rel) end
    return fs.read_file(path.join(script_dir, path.from_slash(rel)))
end
```

---

## 5. Entscheidungsmatrix: Skript vs. CLI-Delegation vs. Interpreter-Erweiterung

### Stufe 1 — Direkt in LuaGo lösbar (kein Umbau nötig)
- Dateiverwaltung, Hashing, Backups, ZIP/TAR.GZ/Zstd-Archive, CSV/XML/INI/`.env`/YAML/TOML/JSON/XLSX-Verarbeitung, SQLite-Datenbanken.
- HTTP/HTTPS-Clients & REST-APIs, eigene TCP/UDP-Protokolle, Regex-Textverarbeitung (RE2), HTML-/Text-Templates, CLI-Tools, strukturiertes Logging.
- Windows-Registry & Clipboard, einfache Audio-Player/-Synthese (WAV/MP3/OGG/FLAC), 2D-Grafik/Diagramme/Mini-Spiele, native Windows-Formulare inkl. `ui.canvas`-Custom-Controls.
- Standalone-Auslieferung per `luago build [--dir ...] [--gui]`.

### Stufe 2 — Delegation an externes CLI-Tool (`process.exec` / `process.spawn`)
Sinnvoll, wenn das Tool oft vorhanden ist oder der Anwender es selbst bereitstellen kann (Vorbild: optionales `ffmpeg` in `audio`):
- Video-/Bildkonvertierung (`ffmpeg`, `magick`), Git/Build-Tools (`git`, `cmake`, `docker`), OCR (`tesseract`), Spezial-Archive (`7z`, `rar`), System-Utilities (`robocopy`, `powershell`, `ssh`).
- **Regel für die KI:** Immer vorab mit `process.look_path("tool")` prüfen und bei Fehlen eine klare Installationsmeldung ausgeben. Shell nur explizit (`{ shell = true }`) und niemals unescaped User-Input in Shell-Strings einbetten!

### Stufe 3 — Der Go-Interpreter muss erweitert werden
Empfiehl dem Anwender explizit eine Erweiterung des LuaGo-Interpreters in Go, sobald eine dieser Grenzen erreicht ist:

| Kategorie | Konkrete Lücken im aktuellen Stand |
|---|---|
| **Kryptografie & Auth** | Symmetrische/Asymmetrische Verschlüsselung (`AES-GCM`, `ChaCha20-Poly1305`, `RSA`, `Ed25519`), Passwort-Hashing (`Argon2`, `bcrypt`, `scrypt`), X.509-Zertifikatserzeugung, JWT-Signatur mit RS256/ES256. *(Aktuell nur Hashes, HMAC, Checksummen & `random_bytes`.)* |
| **Spezielle Netzwerkprotokolle** | WebSockets, gRPC, HTTP/2-Server-Push, SSH/SFTP, MQTT, SMTP/IMAP mit STARTTLS, Postgres/MySQL/Redis-Treiber. *(Manuelles Nachbauen von TLS-Upgrades/HTTP2/Binär-Frames in Lua ist fragil.)* |
| **Hardware & OS-APIs** | Serielle Schnittstellen (COM/UART), USB/HID, Bluetooth, Raw-ICMP/Packet-Capture, System-Tray/Toast-Notifications, globale Hotkeys, Windows-Dienste, **Linux-GTK-Backend für `ui`**, **Linux/macOS `clipboard`**. |
| **Erweiterte UI-Widgets** | Native `TreeView`, `TabControl`, `MenuBar`, `DataGrid`/Tabelle, `DatePicker`, Color-Picker (sofern nicht sinnvoll als `ui.canvas`-Custom-Control baubar). |
| **Dokumente & Medien** | Native PDF-Erzeugung/Parsing, DOCX/PPTX, echte 3D-Grafik/Shader, Echtzeit-Audio-DSP/Mikrofon-Aufnahme, Webcam. |
| **CPU-Performance / Multi-Core** | Die Lua-VM ist single-threaded. Bild-/Video-Encodierung, große ML-Inferenz, hochfrequente numerische Simulationen oder massive Parallelität auf allen CPU-Kernen gehören in Go (`loop.Go`). |
| **Native C-/DLL-Bibliotheken** | Dynamisches Laden von `.dll`/`.so` ist durch Zero-CGO bewusst ausgeschlossen. |
| **Sprach-Features > Lua 5.1** | `goto`, Lua-5.3-Integer-Operatoren (`//`, `&`, `|`), `package.loadlib` — `gopher-lua` ist Lua 5.1. |

---

## 6. Checkliste, wenn eine Go-Erweiterung vorgeschlagen wird

Wenn Stufe 3 vorliegt, beschreibe dem Anwender kurz:
1. **Warum** ein reines Lua-Skript (und ggf. `process.exec`) nicht ausreicht.
2. **Neues Pure-Go-/Zero-CGO-Paket:** `internal/modules/<name>/` (keine CGO-Bibliothek wählen, damit `CGO_ENABLED=0` erhalten bleibt).
3. **Sicheres Threading:** `*lua.LState` niemals aus Goroutinen berühren — blockierende Arbeit über `eventloop.Loop.Go(...)`, Ergebnisse via `loop.Post(...)` zurückgeben.
4. **Plattform-Trennung:** OS-spezifischen Code in `*_windows.go` (`//go:build windows`) + `*_other.go` (`//go:build !windows`) Stubs kapseln.
5. **Ressourcen-Kompatibilität:** Handles mit `:close()`-Methode ausstatten, damit `with(...)` und `defer.close(...)` automatisch funktionieren.
6. **Registrierung & Abnahme:** Modul in `internal/runtime/runtime.go` registrieren, Tests in `tests/lua/<name>_test.lua` anlegen, danach `go vet ./...`, `go test ./...` und `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/luago` prüfen.
7. **Doku:** Neue/aktualisierte Referenz in `docs/`, Nachtrag in `docs/INDEX.md`, `docs/GUIDE.md`, `docs/ROADMAP.md` und dieser Datei (`docs/AI_ASSISTANT_GUIDE.md`).
