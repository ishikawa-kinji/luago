# LuaGo — Dokumentations- & Modul-Index

Zentraler Einstiegspunkt für die LuaGo-Runtime, alle eingebauten Module, die CLI-Werkzeuge (inkl. `luago build`-Bundler) und die mitgelieferten Beispielskripte.

## Architektur & Überblick

- [GUIDE.md](GUIDE.md) — **Ausführliches Anwender-Handbuch** (Einstieg, Lua 5.1, `with`/`defer`, Async, Praxisbeispiele zu allen 33 Modulen, Bundler, Plattform-Matrix & Troubleshooting).
- [AI_ASSISTANT_GUIDE.md](AI_ASSISTANT_GUIDE.md) — **Eigenständiger Leitfaden für KI-Assistenten** (selbsttragende API-Landkarte aller 33 Module, Anti-Halluzinations-Regeln & Entscheidungsmatrix für Interpreter-Erweiterungen).
- [ROADMAP.md](ROADMAP.md) — Vereinbarte Leitplanken (Zero-CGO, Pure Go, Single-Threaded Event-Loop), Projektstruktur und Status aller Phasen (0–11).
- **Standard-Bibliothek (global):** Vollständige Lua-5.1-Parität plus `utf8` und `bit32` — siehe [STDLIB.md](STDLIB.md).
- **Erweiterungsmodule (`require(...)`):** Alle 33 LuaGo-Module sind direkt in `luago.exe` und `luagow.exe` einkompiliert (keine externen DLLs nötig).

## Eingebaute Module (`require(...)`)

| Modul | Kurzbeschreibung | Referenz |
|---|---|---|
| `luago` | Laufzeit-Metadaten (`version`, `os`, `arch`, `go_version`) & Bundle-Zugriff (`bundled`, `read_asset`, `list_assets`) | unten |
| `scope` | Ressourcen-Management: Go-artiges `scoped`/`defer` & Python-artiges `with` (auch global verfügbar!), `scope.using`, volle `async`-Kompatibilität | [SCOPE.md](SCOPE.md) |
| `async` | Goroutinen-basierter Single-Threaded Event-Loop: `run`, `spawn`, `await`, `pawait`, `sleep`, `yield`, `all`, `race`, `resolve`, `reject`, `defer` | [ASYNC.md](ASYNC.md) |
| `path` | Plattformunabhängige Pfad-Hilfsfunktionen (`join`, `dir`, `base`, `ext`, `clean`, `abs`, …) | [SYSTEM.md](SYSTEM.md) |
| `fs` | Datei- & Verzeichnis-Operationen (synchron und `*_async` über den Event-Loop) | [SYSTEM.md](SYSTEM.md) |
| `registry` | Windows-Registry lesen/schreiben (`SZ`, `EXPAND_SZ`, `DWORD`, `QWORD`, `BINARY`, `MULTI_SZ`, `NONE`, Handle-API) | [SYSTEM.md](SYSTEM.md) |
| `process` | Subprozess-Steuerung: `exec`, `exec_async` (Timeouts, `stdin`, `env`, `dir`) & streaming `spawn` mit Pipes | [SYSTEM.md](SYSTEM.md) |
| `buffer` | Veränderbarer Byte-Puffer für Binärprotokolle (Cursor, BE/LE-Integers/Floats, `read_line`, `compact`, Hex) | [NET_AND_DATA.md](NET_AND_DATA.md) |
| `json` | Eigenständiger JSON-Encoder/-Decoder (`json.null`, `json.array`, Pretty-Print, Zyklus-/NaN-Schutz) | [NET_AND_DATA.md](NET_AND_DATA.md) |
| `base64` | Eigenständiges Base64-Encoding (`std`, `raw`, `url`, `raw_url`) | [NET_AND_DATA.md](NET_AND_DATA.md) |
| `csv` | CSV lesen/schreiben (`headers`, Custom-Delimiter, `read_file`/`write_file`) | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `xml` | XML-DOM (`decode`, `encode`, `find`, `find_all`, `read_file`/`write_file`) | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `ini` | INI/CFG-Parser (optional `parse_types`) & `.env`-Helfer (`parse_dotenv`, `load_dotenv`) | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `yaml` | YAML (`decode`, `decode_all`, `encode`, `read_file`/`write_file`, `yaml.v3`) | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `toml` | TOML (`decode`, `encode`, `read_file`/`write_file`, `go-toml/v2`) | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `compress` | Kompression & Dekompression: `gzip`, `zlib`, `deflate`/`inflate` & `zstd` | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `archive` | `zip` (High-Level + Handle-API für `with`) & `tar`/`tar.gz` mit Zip-Slip-Schutz | [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) |
| `crypto` | Hashes (MD5, SHA-1/256/512), HMAC, Checksummen (CRC32, CRC32C, Adler32), `random_bytes`, `constant_time_eq`, Streaming-Hasher | [NET_AND_DATA.md](NET_AND_DATA.md) |
| `net` | Async TCP Client/Server (`read`, `read_exact`, `read_line`, `write`, `set_nodelay`) & UDP (unconnected & connected) mit Timeouts | [NET_AND_DATA.md](NET_AND_DATA.md) |
| `http` | Async HTTP/HTTPS Client (TLS, JSON, Form, Multipart, Download, Streaming NDJSON/SSE) & Async Server + URL-Helper | [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) |
| `regex` | RE2 reguläre Ausdrücke (benannte Gruppen, Callback-Replace, Split) | [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) |
| `template` | `text/template` & XSS-sicheres `html/template` mit Built-in-Funktionen | [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) |
| `cli` | Deklarativer Flag-Parser, ANSI-Farben (`NO_COLOR`), Tabellen, Progress-Bar, Prompt/Confirm | [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) |
| `log` | Strukturiertes Logging (Text/JSON, Level-Filter, Datei-Ausgabe, Child-Logger) | [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) |
| `uuid` | `uuid.v4()` (RFC 4122) & zeitlich sortierbare `uuid.v7()` (RFC 9562) | [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) |
| `sqlite` | Eingebettetes SQLite3 (Zero-CGO, `:memory:`/Datei, Transaktionen, BLOBs, `*_async`) | [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) |
| `xlsx` | Excel `.xlsx` lesen/schreiben, Formeln (`calc_cell`), Styles & One-Shot-Helper | [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) |
| `clipboard` | Windows-Zwischenablage (Unicode UTF-16LE: `get_text`, `set_text`, `clear`) | [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) |
| `audio` | Mixer auf `oto/v3` (44100 Hz Stereo `s16le`), Pure-Go-Decoder (**WAV, MP3, OGG, FLAC**), Synthese (`tone`/`from_pcm`) & optionales `ffmpeg`-Fallback | [AUDIO.md](AUDIO.md) |
| `time` | Monotone Uhr, Wanduhrzeit (RFC3339), Stoppuhr, `sleep`/`sleep_async`, Timer (`after`/`every`) & Windows 1-ms-Auflösung | [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md) |
| `canvas` | 2D-Software-Canvas (Alpha-Blending, Clipping, Formen, 8×8-Font inkl. Umlaute, PNG/JPEG/GIF-Import, PNG-Export, Sprites) | [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md) |
| `window` | Fenster & Game-Loop: Win32-Software-Backend (`user32`/`gdi32`) **oder** Ebitengine-GPU-Backend (`backend = "gpu"` / `run_gpu`) hinter derselben `canvas`-API | [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md) |
| `ui` | Natives UI-Modul (Win32 Pure Go; Linux/GTK-vorbereitet): Box-Layout, Standard-Controls, `ui.canvas`-Custom-Control & Datei-/Ordner-/MessageBox-Dialoge | [UI.md](UI.md) |

### Globale Standard-Bibliothek

Alle Standard-Lua-5.1-Module (`base`, `coroutine`, `package`, `string`, `table`, `math`, `io`, `os`, `debug`) sowie `utf8` und `bit32` stehen global bereit. Details zu Fixes und Abweichungen stehen in [STDLIB.md](STDLIB.md).

## CLI, `luagow.exe`, Bundler & HiDPI

### Binaries

- **`luago.exe`** — Standard-CLI-Runtime (Konsolen-Subsystem) für Skripte, `-e`-Einzeiler, REPL und `luago build`.
- **`luagow.exe`** — GUI-Runtime (`-H=windowsgui`, ohne Konsolenfenster) für `window`- und `ui`-Anwendungen.

Beide Binaries aktivieren unter Windows beim Start automatisch **Per-Monitor v2 DPI-Awareness** (Fallback: `SetProcessDpiAwareness` → `SetProcessDPIAware`), damit native Win32-UIs, `canvas`- und GPU-Fenster auf HiDPI-Displays scharf dargestellt werden.

### Aufruf & Flags

```powershell
# Skript mit Argumenten ausführen
.\luago.exe app.lua arg1 arg2

# Einzeiler ausführen
.\luago.exe -e "print(require('luago').version)"

# Version anzeigen / Hilfe anzeigen
.\luago.exe -v
.\luago.exe -h

# Interaktive Multi-Line-REPL (.exit / .quit zum Beenden)
.\luago.exe

# GUI-App ohne Konsolenfenster starten
.\luagow.exe examples\ui_demo.lua
```

### Eigenständige `.exe` bauen (`luago build`)

Mit `luago build` lässt sich ein Lua-Skript samt optionalen Modulen und Assets **ohne Go-Compiler** zu einer einzelnen, eigenständigen `.exe` bündeln (Pure-Go-ZIP-Payload + 16-Byte-Footer `LUAGOBIN`):

```powershell
# Einzelnes Konsolen-Skript bündeln (Ausgabe: app.exe)
.\luago.exe build app.lua

# Komplettes Projektverzeichnis (Module + Assets) als Konsolen-App bündeln
.\luago.exe build src\main.lua --dir src -o myapp.exe

# GUI-Anwendung ohne Konsolenfenster (nutzt benachbarte luagow.exe)
.\luago.exe build examples\ui_demo.lua --gui -o ui_demo.exe

# Expliziten Stub-Pfad angeben
.\luago.exe build app.lua --stub dist\luagow.exe -o app.exe
```

Im gebündelten Zustand gilt:
- `require("a.b")` sucht nach `a/b.lua` und `a/b/init.lua` zuerst im eingebetteten Archiv (unmittelbar nach `package.preload`, sodass eingebaute LuaGo-Module Vorrang behalten).
- `luago.bundled` ist `true`.
- `luago.read_asset(path)` liefert den Inhalt einer eingebetteten Datei als String (oder `nil, err`).
- `luago.list_assets()` liefert eine sortierte Liste aller eingebetteten Dateipfade (ohne `manifest.json`).
- `arg[0]` enthält den Pfad des Entry-Skripts im Archiv, `arg[1..n]` die übergebenen Kommandozeilenargumente.

### Release-Packaging & Installer (`scripts/build.ps1`, `installer/luago.iss`)

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.0
```

Erzeugt mit `CGO_ENABLED=0` im Ordner `dist/`:
- `luago.exe` (CLI)
- `luagow.exe` (GUI, `-H=windowsgui`)
- Offline-HTML-Dokumentation via `scripts/render_docs.lua` (`docs/html/*.html` zusätzlich zu den Markdown-Quellen `docs/*.md`)
- `luago-<version>-windows-amd64.zip` (enthält `luago.exe`, `luagow.exe`, `README.md`, `docs/` inkl. Markdown + HTML, `examples/`)
- `luago-<version>-windows-amd64-setup.exe` (Inno-Setup-6-Installer, sofern `ISCC.exe` installiert ist):
  - Benutzer- oder System-Installation (Auswahldialog, `/CURRENTUSER` / `/ALLUSERS`)
  - Optional: `PATH` erweitern (mit sauberem Uninstall)
  - Optional: `.lua` → `luago.exe`, `.wlua` → `luagow.exe` sowie `.LUA`/`.WLUA` → `PATHEXT`
  - Startmenü-Verknüpfungen zur HTML- & Markdown-Dokumentation und zu den Beispielen
- `SHA256SUMS.txt`

Automatisierte Builds und Releases laufen über `.github/workflows/ci.yml` und `.github/workflows/release.yml` (inkl. Linux-Cross-Compile-Prüfung `GOOS=linux CGO_ENABLED=0`).

## Beispielskripte (`examples/`)

### Modul-Demos

| Beispiel | Themen | Startbefehl |
|---|---|---|
| [`hello.lua`](../examples/hello.lua) | Laufzeit-Info (`luago`), CLI-Argumente | `.\luago.exe examples\hello.lua hallo welt` |
| [`scope_demo.lua`](../examples/scope_demo.lua) | `with`, `scoped`/`defer`, `defer.close`, `scope.using` & `async` | `.\luago.exe examples\scope_demo.lua` |
| [`async_demo.lua`](../examples/async_demo.lua) | `async.spawn`, `async.await`, `async.all`, `async.race` | `.\luago.exe examples\async_demo.lua` |
| [`system_demo.lua`](../examples/system_demo.lua) | `path`, `fs` (sync/async), `process` (`exec`/`spawn`) | `.\luago.exe examples\system_demo.lua` |
| [`net_demo.lua`](../examples/net_demo.lua) | `net` (TCP/UDP), `buffer`, `json`, `base64`, `crypto` | `.\luago.exe examples\net_demo.lua` |
| [`formats_archive_demo.lua`](../examples/formats_archive_demo.lua) | `csv`, `xml`, `ini`, `yaml`, `toml`, `compress` (`zstd`), `archive` | `.\luago.exe examples\formats_archive_demo.lua` |
| [`http_api_demo.lua`](../examples/http_api_demo.lua) | `http`, `cli`, `log`, `regex`, `template`, `uuid`, `scope`, `async` | `.\luago.exe examples\http_api_demo.lua --self-test` |
| [`http_stream_demo.lua`](../examples/http_stream_demo.lua) | `http` (Streaming `read_line`/Ollama NDJSON & `read_sse`/SSE), `async`, `json`, `cli` | `.\luago.exe examples\http_stream_demo.lua` |
| [`report_template_demo.lua`](../examples/report_template_demo.lua) | `regex`, `template`, `cli`, `log`, `fs` | `.\luago.exe examples\report_template_demo.lua -o report.html` |
| [`sqlite_xlsx_demo.lua`](../examples/sqlite_xlsx_demo.lua) | `sqlite`, `xlsx`, `cli`, `scope`, `fs` | `.\luago.exe examples\sqlite_xlsx_demo.lua -o umsatz.xlsx` |
| [`audio_demo.lua`](../examples/audio_demo.lua) | `audio` (Synthese, Formate, optionales `ffmpeg`) | `.\luago.exe examples\audio_demo.lua` |
| [`pong_demo.lua`](../examples/pong_demo.lua) | Spielbares 2D-Pong (`window` Win32 **und** Ebitengine GPU) | `.\luago.exe examples\pong_demo.lua` oder mit `--gpu` |
| [`ui_demo.lua`](../examples/ui_demo.lua) | Natives `ui`-Fenster, Standard-Controls, Dialoge & `ui.canvas` | `.\luagow.exe examples\ui_demo.lua` |

### Praxis-Skripte & Vorlagen

| Beispiel | Module | Startbefehl |
|---|---|---|
| [`file_hasher.lua`](../examples/file_hasher.lua) | `fs`, `path`, `crypto`, `json`, `time`, `process` | `.\luago.exe examples\file_hasher.lua docs --write manifest.json` / `--verify manifest.json` |
| [`parallel_runner.lua`](../examples/parallel_runner.lua) | `async`, `process`, `time`, `json`, `fs` | `.\luago.exe examples\parallel_runner.lua --concurrency 3` |
| [`win_system_report.lua`](../examples/win_system_report.lua) | `luago`, `registry`, `process`, `fs`, `json`, `time` | `.\luago.exe examples\win_system_report.lua --json` |
| [`http_static_server.lua`](../examples/http_static_server.lua) | `net`, `async`, `fs`, `path`, `json`, `time` | `.\luago.exe examples\http_static_server.lua --port 8080 --dir docs` |
| [`port_scanner.lua`](../examples/port_scanner.lua) | `net`, `async`, `time`, `json`, `process` | `.\luago.exe examples\port_scanner.lua 127.0.0.1 80,443,8080-8085` |
| [`image_generator.lua`](../examples/image_generator.lua) | `canvas`, `json`, `fs`, `time`, `process` | `.\luago.exe examples\image_generator.lua -o report_chart.png` |
| [`bundled_app/`](../examples/bundled_app/main.lua) | `luago` (`bundled`, `read_asset`, `list_assets`), `fs`, `path` | `.\luago.exe build examples\bundled_app\main.lua --dir examples\bundled_app -o bundled_app.exe` |
| [`ui_file_inspector.lua`](../examples/ui_file_inspector.lua) | `ui`, `async`, `fs`, `path`, `crypto`, `json`, `time` | `.\luagow.exe examples\ui_file_inspector.lua` (oder `build --gui`) |
