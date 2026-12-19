# LuaGo — Anwender-Handbuch

Willkommen bei **LuaGo** — einer **Zero-CGO** Lua-5.1-Laufzeitumgebung in Pure Go (`github.com/yuin/gopher-lua`). Eine einzige ausführbare Datei (`luago.exe` bzw. `luagow.exe`) bringt vollständige Lua-5.1-Parität (inkl. `utf8` & `bit32`), Go-artiges `scoped`/`defer`, Python-artiges `with` sowie **33 fest eingebaute Module** mit — ohne C-Compiler, ohne externe DLLs und ohne Installation auf dem Zielsystem.

> **Tipp:** Für KI-Assistenten gibt es die eigenständige, selbsttragende Referenzdatei **[AI_ASSISTANT_GUIDE.md](AI_ASSISTANT_GUIDE.md)**. Gib sie einer KI als Kontext, um sofort fehlerfreie LuaGo-Skripte zu erhalten.

---

## 1. Einstieg: Build, CLI, `luagow.exe` & REPL

### Bauen (Zero-CGO)

```powershell
# Standard-CLI-Runtime (Konsolen-Subsystem)
$env:CGO_ENABLED = "0"
go build -o luago.exe ./cmd/luago

# GUI-Runtime ohne Konsolenfenster (-H=windowsgui)
go build -ldflags "-H=windowsgui" -o luagow.exe ./cmd/luago
```

Für fertige Release-Pakete (`dist/luago.exe`, `dist/luagow.exe`, `dist/luago-<version>-windows-amd64.zip`, optional `dist/luago-<version>-windows-amd64-setup.exe` via Inno Setup 6 inkl. HTML- & Markdown-Doku, `dist/SHA256SUMS.txt`):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.0
```

Der Installer ([`installer/luago.iss`](../installer/luago.iss)) unterstützt Benutzer- oder System-Installation, `PATH`, optionale Dateizuordnungen (`.lua` → `luago.exe`, `.wlua` → `luagow.exe`), optionales `PATHEXT` (`.LUA`/`.WLUA`) sowie Startmenü-Verknüpfungen zur Offline-HTML- und Markdown-Dokumentation.

### Aufruf, Flags & Argumente

```powershell
.\luago.exe skript.lua arg1 arg2              # Skript mit Argumenten ausführen
.\luago.exe -e "print(require('luago').version)"  # Lua-Einzeiler ausführen
.\luago.exe -v                                # Version & Go-/OS-Infos anzeigen
.\luago.exe -h                                # Hilfe anzeigen
.\luago.exe                                   # Interaktive Multi-Line-REPL starten
.\luagow.exe examples\ui_demo.lua             # GUI-App ohne Konsolenfenster starten
```

- **`arg`-Tabelle:** `arg[-1]` = Executable, `arg[0]` = Skriptpfad (bzw. Entry-Name im Bundle), `arg[1..n]` = übergebene Argumente.
- **REPL:** Unterstützt mehrzeilige Blöcke (`.. ` Prompt) und beendet sich mit `.exit`, `.quit` oder `Strg+Z`.
- **HiDPI (Windows):** Beide Binaries aktivieren automatisch **Per-Monitor v2 DPI-Awareness** (Fallback: `SetProcessDpiAwareness` → `SetProcessDPIAware`).

---

## 2. Lua 5.1 in LuaGo (Wichtige Sprachdetails)

LuaGo bietet vollständige **Lua-5.1-Parität** (inkl. gezielter Fixes an `gopher-lua v1.1.2`) sowie die modernen globalen Module **`utf8`** (Lua 5.3/5.4) und **`bit32`** (Lua 5.2). Details siehe [STDLIB.md](STDLIB.md).

**Wichtige Unterschiede zu Lua 5.3/5.4:**
- **Ganzzahldivision:** `math.floor(a / b)` (es gibt keinen `//`-Operator).
- **Entpacken/Packen:** `unpack(t, i, j)` (nicht `table.unpack`); für `nil`-sichere Argumentlisten `select("#", ...)`.
- **Byte-Escapes in Strings:** Dezimal-Escapes wie `"\000"` oder `"\255"` bzw. `string.char(0xff)` (kein `"\xFF"`).
- **Kein `goto`, keine nativen DLLs:** `string.dump` und `package.loadlib` werden bewusst nicht unterstützt (Zero-CGO); `os.setlocale` kennt nur `"C"`/`"POSIX"`.
- **Bitoperationen:** `bit32.band`, `bit32.bor`, `bit32.lshift`, … (global und via `require("bit32")`).
- **UTF-8:** `utf8.len`, `utf8.codes`, `utf8.codepoint`, `utf8.char`, `utf8.offset` (global und via `require("utf8")`).

---

## 3. Fehlerbehandlung & Ressourcen-Management (`with`, `scoped`, `defer`)

### Standard-Fehlerkonvention
- **Synchrone Module:** geben bei Erfolg `wert` (bzw. `true`) zurück, bei Fehlern `nil, fehlermeldung`. Mit `assert(...)` lässt sich das knapp prüfen.
- **Asynchrone Funktionen:** geben ein `Promise` zurück. Mit `async.await(p)` wird der Fehler geworfen, mit `async.pawait(p)` erhältst du `ok, wert_oder_fehler` (kein `pcall` nötig!).
- **Transaktionen (`db:transaction`):** werfen bei Fehlern nach automatischem `ROLLBACK` einen Lua-Fehler.

### Python-artiges `with(...)` (global & `require("scope")`)
Schließt Handles (`:close()`), Context-Manager (`__enter`/`__exit`) oder `{ wert, cleanup_fn }`-Paare garantiert in **LIFO-Reihenfolge** — auch bei Fehlern und auch mit `async.await`:

```lua
-- Einzelne Datei
local text = with(assert(io.open("daten.txt", "r")), function(f)
    return f:read("*a")
end)

-- Mehrere Ressourcen (dst wird vor src geschlossen)
with(assert(io.open("in.bin", "rb")), assert(io.open("out.bin", "wb")), function(src, dst)
    dst:write(src:read("*a"))
end)

-- Eigener Context-Manager
local scope = require("scope")
local temp_dir = scope.using(
    function() return assert(require("fs").temp_dir("", "work-*")) end,
    function(dir) require("fs").remove_all(dir) end
)
with(temp_dir, function(dir)
    print("Arbeite in:", dir)
end)
```

### Go-artiges `scoped(fn)` mit `defer` (global & `require("scope")`)

```lua
local fs = require("fs")
local path = require("path")

local result = scoped(function(defer)
    local tmp = assert(fs.temp_dir("", "job-*"))
    defer(fs.remove_all, tmp)              -- wird zuletzt ausgeführt (LIFO)

    local f = defer.close(assert(io.open(path.join(tmp, "out.txt"), "w")))
    f:write("Hallo LuaGo!\n")              -- wird zuerst geschlossen

    local tok = defer(function() print("abgebrochen") end)
    tok:cancel()                           -- optionales Abbrechen

    return "ok"
end)
```

Vollständige Details & Fehlerregeln: [SCOPE.md](SCOPE.md) · Beispiel: [`examples/scope_demo.lua`](../examples/scope_demo.lua).

---

## 4. Asynchrones Programmieren & Event-Loop (`require("async")`)

LuaGo nutzt einen **Single-Threaded Event-Loop** mit Go-Goroutinen für blockierendes I/O (`timer`, `fs.*_async`, `process.exec_async`, `net`, `http`, `sqlite.*_async`). Lua-Code bleibt komplett frei von Race Conditions!

```lua
local async = require("async")
local http = require("http")

async.run(function()
    local responses = async.await(async.all({
        http.get("https://httpbin.org/get?n=1"),
        http.get("https://httpbin.org/get?n=2"),
    }))
    for i, r in ipairs(responses) do
        print(i, r.status, #r.body)
    end
end)
```

**Wichtige Regeln:**
- `async.await(p)` darf nur innerhalb von `async.run(...)`, `async.spawn(...)`, `http.listen(...)`-Handlern, `window.run(...)` oder `ui.run(...)` genutzt werden.
- In Lua 5.1 darf `async.await` **nicht** innerhalb eines `pcall(...)` stehen — nutze stattdessen **`async.pawait(p)`**, **`with(...)`** oder **`scoped(...)`**!

Vollständige Referenz: [ASYNC.md](ASYNC.md) · Beispiel: [`examples/async_demo.lua`](../examples/async_demo.lua), [`examples/parallel_runner.lua`](../examples/parallel_runner.lua).

---

## 5. Module nach Anwendungsfall (alle 33 Module)

### 5.1 Laufzeit, CLI, Logging & IDs
- **`luago`** — `version`, `os`, `arch`, `go_version`, `bundled`, `read_asset(path)`, `list_assets()`.
- **`cli`** — Deklarativer Flag-Parser (`cli.parse`, `cli.usage`), ANSI-Farben (`cli.color`, respektiert `NO_COLOR`), UTF-8-/ANSI-korrekte Tabellen (`cli.table`), `cli.progress_bar`, `cli.prompt`, `cli.confirm`.
- **`log`** — Strukturiertes Text-/JSON-Logging (`log.debug/info/warn/error`, `set_level`, `set_format`, `set_output`, `log.new` + `:with(fields)` Child-Logger).
- **`uuid`** — `uuid.v4()` (zufällig) & `uuid.v7()` (zeitlich sortierbar), `is_valid`, `version`.

```lua
local cli = require("cli")
local log = require("log")
local uuid = require("uuid")

local parsed, err, usage = cli.parse(arg, {
    name = "tool.lua",
    flags = {
        { name = "verbose", short = "v", type = "bool", default = false, description = "Mehr Ausgabe" },
        { name = "limit", short = "l", type = "int", default = 10, description = "Maximale Anzahl" },
    },
})
if not parsed then io.stderr:write(err .. "\n" .. usage); return end
if parsed.help then print(usage); return end
log.set_level(parsed.flags.verbose and "debug" or "info")
log.info("Gestartet", { run_id = uuid.v7(), limit = parsed.flags.limit })
```

Doku: [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) · Beispiele: [`hello.lua`](../examples/hello.lua), [`report_template_demo.lua`](../examples/report_template_demo.lua).

### 5.2 Dateisystem, Prozesse, Registry & Clipboard
- **`path`** — `join`, `clean`, `dir`, `base`, `ext`, `abs`, `rel`, `is_abs`, `split`, `to_slash`, `from_slash`, `match`, `sep`, `list_sep`.
- **`fs`** — Sync (`read_file`, `write_file`, `append_file`, `exists`, `is_dir`, `is_file`, `stat`, `lstat`, `mkdir`/`mkdir_all`, `remove`/`remove_all`, `rename`, `copy_file`, `list_dir`, `walk`, `glob`, `cwd`/`chdir`, `temp_dir`/`temp_file`) & Async (`read_file_async`, `write_file_async`, `append_file_async`, `stat_async`, `list_dir_async`, `copy_file_async`, `remove_all_async`).
- **`process`** — `pid`, `ppid`, `exe`, `cwd`/`chdir`, `getenv`/`setenv`/`unsetenv`/`environ`, `look_path`, `exit`, One-Shot `exec`/`exec_async` (inkl. `timeout_ms`, `stdin`, `env`, `dir`, `shell`), Streaming-Subprozesse `spawn` (Pipes sync & async).
- **`registry`** *(Windows)* — `HKCR`/`HKCU`/`HKLM`/`HKU`/`HKCC`, alle Typen (`SZ`, `EXPAND_SZ`, `DWORD`, `QWORD`, `BINARY`, `MULTI_SZ`, `NONE`), `get`/`set`/`delete_*`/`list_*`/`expand_string`, Handle-API `open(...)` (`with`-kompatibel).
- **`clipboard`** *(Windows)* — `available()`, `has_text()`, `get_text()`, `set_text(str)`, `clear()` (Unicode UTF-16LE).

Doku: [SYSTEM.md](SYSTEM.md), [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) · Beispiele: [`system_demo.lua`](../examples/system_demo.lua), [`file_hasher.lua`](../examples/file_hasher.lua), [`parallel_runner.lua`](../examples/parallel_runner.lua), [`win_system_report.lua`](../examples/win_system_report.lua).

### 5.3 Daten-, Konfigurations- & Binärformate
- **`json`** — `encode`/`decode`, `json.null`, `json.array`, Pretty-Print, Zyklus-/NaN-Schutz.
- **`csv`** — `decode` (optional `headers = true`, `delimiter`), `encode`, `read_file`/`write_file`.
- **`xml`** — DOM (`{ tag, attrs, text, children }`), `decode`, `encode` (`pretty`, `header`), `find`/`find_all`, `read_file`/`write_file`.
- **`ini`** — INI/CFG (`decode` optional `parse_types`, `encode`, `read_file`/`write_file`) sowie `.env` (`parse_dotenv`, `load_dotenv`).
- **`yaml`** — `decode`, `decode_all` (Multi-Document), `encode`, `read_file`/`write_file`.
- **`toml`** — `decode`, `encode`, `read_file`/`write_file`.
- **`buffer`** — Veränderbarer Byte-Puffer (Cursor, BE/LE `u8`/`u16`/`u32`/`i32`/`f32`/`f64`, `read_line`, `compact`, `slice`, `to_hex`/`from_hex`).
- **`base64`** — `encode`/`decode` in `std`, `raw`, `url` und `raw_url`.
- **`crypto`** — `md5`, `sha1`, `sha256`, `sha512`, `crc32`, `crc32c`, `adler32`, `hmac`, `constant_time_eq`, `random_bytes`, `hex_encode`/`hex_decode`, Streaming-`hasher`.

Doku: [NET_AND_DATA.md](NET_AND_DATA.md), [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) · Beispiele: [`net_demo.lua`](../examples/net_demo.lua), [`formats_archive_demo.lua`](../examples/formats_archive_demo.lua).

### 5.4 Kompression & Archive
- **`compress`** — `gzip`/`gunzip`, `zlib_compress`/`zlib_decompress`, `deflate`/`inflate`, `zstd_compress`/`zstd_decompress` (Level `"fastest"`/`"default"`/`"better"`/`"best"` oder `1..4`). Akzeptiert `string` und `buffer`.
- **`archive`** — `zip_list`/`read`/`extract`/`create`, `with`-fähige Handle-API `open_zip`/`create_zip`, `tar_list`/`read`/`extract`/`create` (Auto-Gzip bei `.tar.gz`/`.tgz`). Alle Entpack-Funktionen sind gegen **Zip-Slip** geschützt.

```lua
local archive = require("archive")
with(assert(archive.create_zip("backup.zip")), function(zw)
    assert(zw:add_dir("docs", "docs"))
end)
```

Doku: [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) · Beispiel: [`formats_archive_demo.lua`](../examples/formats_archive_demo.lua).

### 5.5 Netzwerk, HTTP/HTTPS, Regex & Templates
- **`net`** — Async TCP (`tcp_listen`, `tcp_connect`, `read`, `read_exact`, `read_line`, `write`, `set_nodelay`, `close_write`) & UDP (`udp_bind`, `udp_connect`, `send_to`/`recv_from`, `send`/`recv`) mit Timeouts, plus DNS/Adress-Helfer.
- **`http`** — Async HTTP/HTTPS-Client (`get`, `post`, `put`, `patch`, `delete`, `head`, `request`, `stream`: JSON, Form, Multipart, Basic/Bearer-Auth, Redirects, `insecure_skip_verify`, `save_to`, `stream = true` mit `resp:read`/`read_line`/`read_sse`/`read_all`/`close` für Ollama NDJSON & SSE, `resp:json()`), URL-Helper (`parse_url`, `encode_query`, `decode_query`), sowie race-freier Async-Server (`http.listen`, `http.serve`, inkl. `res:write_chunk` & `res:send_sse`, Handler darf `async.await` nutzen!).
- **`regex`** — Go RE2 (`compile`, `match`, `find`, `find_all`, `captures` inkl. benannter Gruppen `(?P<name>...)`, `captures_all`, `replace` mit `$1`/`${name}` oder Lua-Callback, `replace_literal`, `split`, `quote_meta`).
- **`template`** — Go `text/template` & XSS-sicheres `html/template` (`compile`, `render`, `render_file`, Built-ins `upper`/`lower`/`trim`/`join`/`replace`/`contains`/`has_prefix`/`has_suffix`/`default`/`json`).

Doku: [NET_AND_DATA.md](NET_AND_DATA.md), [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) · Beispiele: [`http_api_demo.lua`](../examples/http_api_demo.lua), [`http_static_server.lua`](../examples/http_static_server.lua), [`port_scanner.lua`](../examples/port_scanner.lua), [`report_template_demo.lua`](../examples/report_template_demo.lua).

### 5.6 Datenbank & Excel
- **`sqlite`** — Eingebettetes Pure-Go SQLite3 (`open(":memory:")` oder Datei, `with`-kompatibel, `exec`, `query`, `query_one`, `query_value`, `exec_async`, `query_async`, `transaction` mit Auto-Commit/Rollback, BLOBs via `buffer`).
- **`xlsx`** — Pure-Go Excel `.xlsx` (`new`, `open`, `open_bytes`, `read_sheet`, `write_sheet`, Sheet-Verwaltung, `set_cell`/`get_cell`, Formeln `set_formula`/`get_formula`/`calc_cell`, `write_rows` inkl. `bold_header`, `set_col_width`, `save`, `to_bytes`, `with`-kompatibel).

Doku: [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) · Beispiel: [`sqlite_xlsx_demo.lua`](../examples/sqlite_xlsx_demo.lua).

### 5.7 Audio
- **`audio`** — Pure-Go Mixer auf `oto/v3` (Stereo 44100 Hz `s16le`), lazy Initialisierung.
- **Eingebaute Decoder:** **WAV, MP3, OGG, FLAC** + Synthese (`tone`, `from_pcm`).
- **Optionales `ffmpeg`-Fallback:** Für `.opus`, `.m4a`, `.aac`, `.wma`, `.aiff` u. a. — Suchreihenfolge: `audio.set_ffmpeg(path)` → `LUAGO_FFMPEG` → `PATH`.

Doku: [AUDIO.md](AUDIO.md) · Beispiel: [`audio_demo.lua`](../examples/audio_demo.lua).

### 5.8 Zeit, 2D-Canvas, Fenster (Win32 & GPU) & Native UI
- **`time`** — Monotone Uhr, RFC3339-Wall-Clock, `sleep`/`sleep_async`, `stopwatch`, abbrechbare Event-Loop-Timer `after`/`every`, Windows 1-ms-Auflösung (`set_high_resolution`).
- **`canvas`** — Headless 2D-Software-Canvas (Alpha-Blending, Clipping, Formen, 8×8-Font inkl. `ÄÖÜäöüß`, PNG/JPEG/GIF laden, PNG speichern).
- **`window`** — Win32-Software-Backend (`backend = "win32"`) **oder** Ebitengine-GPU-Backend (`backend = "gpu"` / `window.run_gpu`) hinter derselben `canvas`-API (mit Rotation/Scale/Origin, VSync/Fullscreen, Gamepad im GPU-Modus). *Hinweis: Ein Skript nutzt entweder Win32 oder GPU — nicht beide Loops gleichzeitig.*
- **`ui`** *(Win32; Linux/GTK-vorbereitet)* — Box-Layout (`vbox`/`hbox`/`spacer`/`separator`), Standard-Widgets (`label`, `button`, `input`, `textarea`, `checkbox`, `slider`, `progress`, `dropdown`/`select`, `listbox`), Custom-Control **`ui.canvas`**, native Dialoge (`message_box`, `open_file_dialog`, `save_file_dialog`, `select_folder_dialog`) und kooperative `eventloop.Step()`-Integration.

Doku: [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md), [UI.md](UI.md) · Beispiele: [`pong_demo.lua`](../examples/pong_demo.lua), [`image_generator.lua`](../examples/image_generator.lua), [`ui_demo.lua`](../examples/ui_demo.lua), [`ui_file_inspector.lua`](../examples/ui_file_inspector.lua).

---

## 6. Eigene Apps bündeln (`luago build`)

Mit `luago build` erzeugst du aus jedem Lua-Projekt **ohne Go-Compiler** eine eigenständige `.exe` (ZIP-Payload + 16-Byte-Footer `LUAGOBIN`):

```powershell
# Einzelnes Konsolen-Skript bündeln
.\luago.exe build app.lua -o app.exe

# Mehrdatei-Projekt (Module + Assets) bündeln
.\luago.exe build src\main.lua --dir src -o myapp.exe

# GUI-App ohne Konsolenfenster bündeln (nutzt benachbarte luagow.exe)
.\luago.exe build examples\ui_file_inspector.lua --gui -o file_inspector.exe
```

**Empfohlenes Projektmuster (siehe [`examples/bundled_app/`](../examples/bundled_app/main.lua)):**

```lua
local lg = require("luago")
local fs = require("fs")
local path = require("path")

local function load_asset(rel)
    if lg.bundled then
        return lg.read_asset(rel)
    end
    return fs.read_file(path.join(script_dir, path.from_slash(rel)))
end
```

Im gebündelten Zustand gilt:
- `require("a.b")` sucht zuerst im eingebetteten Archiv (direkt nach `package.preload`).
- `luago.bundled == true`, `luago.read_asset(path)` liest Dateien, `luago.list_assets()` listet alle eingebetteten Pfade auf.
- `arg[0]` ist der Entry-Pfad im Archiv, `arg[1..n]` sind die CLI-Argumente.

---

## 7. Plattform-Matrix

| Bereich | Windows (`amd64`) | Linux / macOS |
|---|---|---|
| Stdlib + `utf8`, `bit32`, `scope`, `async`, `path`, `fs`, `process` | Voll | Voll |
| `buffer`, `json`, `base64`, `crypto`, `net`, `http`, `regex`, `template`, `cli`, `log`, `uuid` | Voll | Voll |
| `csv`, `xml`, `ini`/`.env`, `yaml`, `toml`, `compress`, `archive`, `sqlite`, `xlsx` | Voll | Voll |
| `audio`, `time`, `canvas` | Voll (inkl. 1-ms-Timer) | Voll (ohne WinMM) |
| `window` (`backend = "gpu"` / Ebitengine) | Voll | Voll (mit Grafik-Backend) |
| `registry`, `clipboard`, `window` (Win32), `ui` (Win32) | Voll | Stubs (`available() == false` / Fehler) — GTK-Backend für `ui` geplant |

---

## 8. Häufige Fehler & Troubleshooting

- **`attempt to yield across C-call boundary`:** Du hast `async.await(...)` innerhalb eines `pcall(...)` aufgerufen. Ersetze `pcall` durch `async.pawait(...)`, `with(...)` oder `scoped(...)`.
- **`with: resource #1 is nil (did you forget assert()?)`:** Ein `io.open(...)`, `sqlite.open(...)` o. ä. schlug fehl und gab `nil, err` zurück. Immer mit `assert(...)` absichern.
- **`GUI-Stub nicht gefunden` bei `luago build --gui`:** Lege `luagow.exe` neben `luago.exe` ab oder übergib `--stub pfad\zu\luagow.exe`.
- **`audio.stream`/`load` lehnt `.m4a`/`.opus` ab:** Diese Formate laufen über das optionale `ffmpeg`-Fallback. Prüfe `audio.has_ffmpeg()` oder setze `audio.set_ffmpeg(...)` / `LUAGO_FFMPEG`.
- **HTTPS-Fehler bei lokalem Testserver (selbstsigniertes Zertifikat):** Nur für lokale Tests `{ insecure_skip_verify = true }` übergeben.
- **SQLite-Transaktion wirft einen Lua-Fehler:** Das ist beabsichtigt — `db:transaction` führt automatisch `ROLLBACK` aus und wirft den Fehler weiter. Bei Bedarf außerhalb mit `pcall` abfangen.
- **Fehlende `require`-Module beim direkten Aufruf aus einem anderen Ordner:** Ergänze den Skript-Ordner in `package.path` (Muster siehe [`examples/bundled_app/main.lua`](../examples/bundled_app/main.lua)).

---

## 9. Alle Referenz-Dokumente

- [INDEX.md](INDEX.md) — Kompakte Modultabelle & Beispiel-Übersicht
- [AI_ASSISTANT_GUIDE.md](AI_ASSISTANT_GUIDE.md) — Eigenständiger Leitfaden für KI-Assistenten
- [STDLIB.md](STDLIB.md) — Lua-5.1-Parität, `utf8`, `bit32` & VM-Einschränkungen
- [SCOPE.md](SCOPE.md) — `with`, `scoped`, `defer`, `scope.using`
- [ASYNC.md](ASYNC.md) — Event-Loop, Promises & `async`/`await`
- [SYSTEM.md](SYSTEM.md) — `path`, `fs`, `registry`, `process`
- [NET_AND_DATA.md](NET_AND_DATA.md) — `net`, `buffer`, `json`, `base64`, `crypto`
- [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) — `csv`, `xml`, `ini`/`.env`, `yaml`, `toml`, `compress`, `archive`
- [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) — `http`, `regex`, `template`, `cli`, `log`, `uuid`
- [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) — `sqlite`, `xlsx`, `clipboard`
- [AUDIO.md](AUDIO.md) — `audio` & optionales `ffmpeg`
- [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md) — `time`, `canvas`, `window` (Win32 & GPU)
- [UI.md](UI.md) — Natives `ui`-Modul & `ui.canvas`
- [ROADMAP.md](ROADMAP.md) — Architektur & Projektstatus (Phasen 0–11)
