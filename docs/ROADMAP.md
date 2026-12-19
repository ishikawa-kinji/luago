# LuaGo — Roadmap & Architektur

Diese Roadmap dokumentiert die vereinbarten Leitplanken, zentralen Architekturentscheidungen und Umsetzungsphasen für LuaGo.

## Vereinbarte Leitplanken

- **Zero-CGO auf Windows:** Alle Komponenten werden in Pure Go umgesetzt, sodass `go build` (auch mit `CGO_ENABLED=0`) eine einzige, eigenständige `luago.exe` ohne C-Compiler oder externe DLLs erzeugt.
- **Lua Standard-Library:** Vollständige **Lua-5.1-Parität** (passend zur `gopher-lua`-VM) sowie gezielte moderne Ergänzungen (`utf8` und `bit32`). Alle Standard-Module bleiben wie in Standard-Lua **global** verfügbar.
- **LuaGo-Erweiterungsmodule:** Werden explizit über `require(...)` geladen (`luago`, `scope`, `async`, `path`, `fs`, `registry`, `process`, `buffer`, `json`, `base64`, `csv`, `xml`, `ini`, `yaml`, `toml`, `compress`, `archive`, `crypto`, `net`, `http`, `regex`, `template`, `cli`, `log`, `uuid`, `sqlite`, `clipboard`, `xlsx`, `audio`, `time`, `canvas`, `window`, `ui`). Ausnahmen auf ausdrücklichen Wunsch: `with` und `scoped` stehen zusätzlich global bereit.

## Zentrale Architekturentscheidungen

### 1. Async/Await & Concurrency (Phase 2)
Ein `*lua.LState` in `gopher-lua` ist **nicht thread-safe**. Goroutinen dürfen nicht gleichzeitig direkt auf denselben Lua-State zugreifen. Deshalb nutzt LuaGo:
- Einen **Single-Threaded Event-Loop** in Go, der ausschließlich den Lua-State steuert.
- **Lua-Coroutinen (`Yield` / `Resume`)** auf Skript-Seite für `async`/`await`.
- **Go-Goroutinen** für blockierende Arbeit (Timer, Netzwerk-I/O, Datei-I/O), die Ergebnisse über Go-Channels an den Event-Loop zurückliefern.

So entstehen keine Race Conditions, Lua-Code kann weiter normal auf gemeinsame Tabellen und Variablen zugreifen, und der Event-Loop lässt sich nahtlos in die Fenster-/Game-Loop integrieren.

### 2. Fenster & 2D-Canvas: Win32 + optionales Ebitengine-GPU-Backend (Phase 6a/6b)
Beide Ansätze sind auf Windows **100 % Pure Go** und lassen sich hinter einer gemeinsamen Lua-`canvas`-API vereinen:
- **Win32-Modus (Phase 6a):** `window` über die Win32-API (`golang.org/x/sys/windows`) + Software-`canvas` via `image.RGBA`-Backbuffer und `DIBSection` (`StretchDIBits`/`BitBlt`). Unterstützt mehrere Fenster, native Windows-Events und volle Kontrolle über die Message-Loop zusammen mit dem `async`-Event-Loop.
- **GPU-Spiel-Modus (Phase 6b):** Optionales Ebitengine-Backend hinter derselben `canvas`-Zeichen-API (`clear`, `rect`, `circle`, `line`, `draw_image`, `draw_text`) für GPU-beschleunigte 2D-Spiele (ein Hauptfenster, VSync, Sprites, Gamepad).
- **Audio ohne Konflikt:** Das `audio`-Modul nutzt `github.com/ebitengine/oto/v3` direkt (nicht `ebiten/v2/audio`), damit Audio in CLI-Skripten, im Win32-Modus und im GPU-Modus ohne Konflikte durch doppelte Audio-Kontexte funktioniert.

Ein Lua-Skript nutzt jeweils *entweder* den Win32-Modus *oder* den GPU-Modus — nicht beide Fenster-Loops gleichzeitig.

## Geplante Projektstruktur

```text
luago/
├── cmd/luago/              # CLI-Einstiegspunkt (Script-Ausführung, Flags, REPL)
├── internal/
│   ├── runtime/            # VM-Bootstrap, Modul-Registry, Event-Loop & Scheduler
│   ├── stdlib/             # Ergänzungen/Fixes für gopher-lua Standard-Library + utf8/bit32
│   └── modules/
│       ├── scope/          # Go-artiges scoped/defer & Python-artiges with (inkl. async)
│       ├── async/          # Goroutine-Bridge, Promises, async/await/sleep/all/race
│       ├── fs/             # Datei- & Verzeichnis-Handling + path
│       ├── registry/       # Windows Registry (//go:build windows)
│       ├── process/        # Subprozesse, Pipes & exec/spawn (sync & async)
│       ├── buffer/         # Byte-Puffer für Binärprotokolle (eigenständig)
│       ├── encoding/       # JSON & Base64 (eigenständig)
│       ├── formats/        # CSV, XML, INI/.env, YAML & TOML
│       ├── archive/        # ZIP, TAR/TAR.GZ & Kompression (gzip/zlib/deflate/zstd)
│       ├── crypto/         # Hashes, HMAC & Checksummen (eigenständig)
│       ├── net/            # TCP & UDP Client/Server (async-fähig)
│       ├── http/           # Async HTTP/HTTPS Client, URL-Helper & Server (Stdlib)
│       ├── regex/          # RE2 Reguläre Ausdrücke (Stdlib)
│       ├── template/       # text/template & html/template (Stdlib)
│       ├── cli/            # Flag-Parser, ANSI-Farben, Tabellen, Progress-Bar
│       ├── log/            # Strukturiertes Text-/JSON-Logging
│       ├── uuid/           # UUIDv4 & UUIDv7
│       ├── sqlite/         # Eingebettetes SQLite3 (modernc.org/sqlite, Zero-CGO)
│       ├── clipboard/      # Windows Zwischenablage (Pure Go, !windows Stub)
│       ├── xlsx/           # Excel .xlsx (excelize/v2, Pure Go)
│       ├── audio/          # WAV/MP3/OGG/FLAC + optionales ffmpeg + Mixer (oto/v3)
│       ├── time/           # Monotone Zeit, Stoppuhr, Timer & 1-ms-Auflösung (winmm)
│       ├── canvas/         # Gemeinsames 2D-Canvas-Interface + Software-Renderer
│       ├── window/         # Win32-Fenster + Ebitengine-GPU-Backend
│       └── ui/             # Natives UI-Modul (Phase 6c: Win32, später Linux/GTK)
├── examples/               # Beispielskripte pro Modul + kleines 2D-Demo-Spiel
├── scripts/build.ps1       # Release-Packaging (luago.exe, luagow.exe, ZIP, SHA256SUMS)
├── .github/workflows/      # CI (Windows + Linux-Cross-Check) & Release-Workflow
├── tests/lua/              # Lua-Test-Suite (Stdlib-Parität + Modul-Tests)
└── docs/                   # Architektur & Modul-Referenz (Einstieg: docs/INDEX.md)
```

## Phasen & Meilensteine

| Phase | Status | Inhalt | Abnahmekriterium |
|---|---|---|---|
| **0. Fundament & CLI** | **Umgesetzt** | `go.mod`, `gopher-lua`, `cmd/luago` (`-e`, `-v`, `-h`, Script, REPL), zentrale Modul-Registry (`internal/runtime`), eingebautes `luago`-Modul, Go-Test-Runner für `.lua`-Tests | `go test ./...` führt Lua-Tests aus; `luago.exe` startet Skripte, `-e` und REPL sauber |
| **1. Stdlib-Parität** | **Umgesetzt** | Audit von `gopher-lua` gegen Lua-5.1-Verhalten (`io`, `os`, `string`, `table`, `math`, `debug`, `package`), fehlende Funktionen nachgerüstet (`internal/stdlib`) + `utf8` & `bit32` — siehe [STDLIB.md](STDLIB.md) | Lua-5.1-Testsuite läuft grün; bekannte Lücken geschlossen oder dokumentiert |
| **2. Async/Await & Event-Loop** | **Umgesetzt** | Single-Threaded Event-Loop (`internal/eventloop`), Goroutine-Worker-Bridge (`Loop.Go`/`Post`/`Step`/`Run`), `require("async")`: `run`, `spawn`, `await`, `pawait`, `sleep`, `yield`, `all`, `race`, `resolve`, `reject`, `defer` — siehe [ASYNC.md](ASYNC.md) | Mehrere parallele Timer/Tasks laufen kooperativ ohne Race Conditions (`go test -race`) |
| **3. Filesystem, Registry & Process** | **Umgesetzt** | `path`, `fs` (sync & async), `registry` (Windows, alle Werttypen + Handle-API), `process` (`exec`/`exec_async`/`spawn` mit Pipes & Timeouts) — siehe [SYSTEM.md](SYSTEM.md) | Vollständige Unit-Tests (Temp-Dirs, isolierter Test-Key unter `HKCU`, Subprozess-Tests) |
| **4. Netzwerk, Buffer, Encoding & Crypto** | **Umgesetzt** | `net` (TCP/UDP Client & Server, async mit Timeouts) + eigenständige Module `buffer`, `json`, `base64`, `crypto` (MD5/SHA/HMAC/CRC32/CRC32C/Adler32/Streaming-Hasher) — siehe [NET_AND_DATA.md](NET_AND_DATA.md) | Framed JSON+CRC32 TCP Echo-Server mit parallelen Clients + UDP (unconnected & connected) getestet |
| **5. Audio** | **Umgesetzt** | `require("audio")` auf `oto/v3` mit eigenem Mixer (44100 Hz Stereo `s16le`), eingebauten Pure-Go-Decodern (**WAV, MP3, OGG, FLAC**), Synthese (`tone`/`from_pcm`) und optionalem **FFmpeg-Fallback** für alle weiteren Formate — siehe [AUDIO.md](AUDIO.md) | Go-Mixer-/Decoder-/FFmpeg-Mock-Tests + Lua-Audio-Tests bestanden |
| **6a. Zeitgeber, Win32-Fenster & 2D-Canvas** | **Umgesetzt** | `require("time")` (monotone Zeit, Stoppuhr, `after`/`every`, Windows 1-ms-Auflösung), `require("canvas")` (Formen, Alpha, Clipping, 8×8-Font inkl. Umlaute, PNG/JPEG/GIF, Sprites) & `require("window")` (Win32 via `user32`/`gdi32`, Event-Loop-Integration) — siehe [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md) | Unit-Tests (`time`, `canvas`, verstecktes Win32-Fenster mit `async` + `time.after` in `window.run`) + spielbares `examples/pong_demo.lua` |
| **6b. GPU-Backend (Ebitengine)** | **Umgesetzt** | `window.create({ backend = "gpu" })` / `window.run_gpu(...)` hinter derselben `canvas`-API (`ebiten/v2` + `vector` + `inpututil`, ohne `ebiten/v2/audio`), Textur-/Glyph-Cache, Rotation/Scale/Origin, VSync/Fullscreen, Gamepad — siehe [TIME_AND_GRAPHICS.md](TIME_AND_GRAPHICS.md) | `examples/pong_demo.lua` läuft mit und ohne `--gpu`; Zero-CGO Build & Tests grün |
| **6c. Natives `ui`-Modul** | **Umgesetzt** | Plattformunabhängiges Backend-Interface & Box-Layout (`ui.window`, `vbox`/`hbox`, `spacer`, `separator`, `label`, `button`, `input`, `textarea`, `checkbox`, `slider`, `progress`, `dropdown`, `listbox`), Custom-Control **`ui.canvas`**, native Dialoge (`message_box`, `open_file_dialog`, `save_file_dialog`, `select_folder_dialog`) & `eventloop.Step()`-Integration auf Win32 (Pure Go; vorbereitet für späteres Linux/GTK) — siehe [UI.md](UI.md) | Go-Layout-/Filter-Tests + verstecktes Win32-UI-Fenster mit allen Widgets, `ui.canvas` `on_draw`, `async` & `time.after` bestanden |
| **7. Doku & Packaging** | **Umgesetzt** | `luago build` Bundler (ZIP + `LUAGOBIN`-Footer, `luago.bundled`/`read_asset`/`list_assets`), `luago.exe` + `luagow.exe` (`-H=windowsgui`), Windows Per-Monitor v2 DPI-Awareness, `scripts/build.ps1` (`dist/*.zip` + `SHA256SUMS.txt`), GitHub Actions CI & Release (`windows-latest` + Linux-Cross-Check), zentrale Doku [INDEX.md](INDEX.md) & aktualisierte `README.md` | Alle Tests (inkl. Bundler-E2E-Test), `go vet`, Linux-Cross-Compile und `scripts/build.ps1` bestanden |
| **8. Ressourcen-Management (`scope`)** | **Umgesetzt** | Globale `with` & `scoped` (+ `require("scope")` inkl. `scope.using`), `defer`, `defer.close`, `token:cancel()`, `defer.count()`, volle `async.await`-Kompatibilität über `eventloop.Loop.IsTaskThread` — siehe [SCOPE.md](SCOPE.md) | `TestIsTaskThread`, `scope_test.lua` (sync & async/TCP) und `examples/scope_demo.lua` grün |
| **9. Daten, Config & Archive** | **Umgesetzt** | `csv`, `xml`, `ini`/`.env`, `yaml`, `toml`, `compress` (`gzip`/`zlib`/`flate`/`zstd`), `archive` (`zip` inkl. Handle-API für `with`/`defer.close`, `tar`/`tar.gz` mit Zip-Slip-Schutz) — siehe [FORMATS_AND_ARCHIVES.md](FORMATS_AND_ARCHIVES.md) | Go-Zip-Slip-Tests, `formats_test.lua`, `archive_compress_test.lua` & `examples/formats_archive_demo.lua` grün; Zero-CGO |
| **10. HTTP/HTTPS, Text & CLI** | **Umgesetzt** | `http` (Async-Client + TLS + URL-Helper + Async-Server), `regex` (RE2), `template` (`text`/`html`), `cli` (Parser, Farben, Tabellen, Progress-Bar), `log` (Text/JSON), `uuid` (`v4`/`v7`) — 100 % Go-Stdlib, siehe [WEB_AND_TOOLING.md](WEB_AND_TOOLING.md) | `TestHTTPClientTLSAndServer`, `http_test.lua`, `text_cli_log_uuid_test.lua` & integrierte Demos grün; Zero-CGO |
| **11. Datenbank & Desktop-Extras** | **Umgesetzt** | `sqlite` (Zero-CGO via `modernc.org/sqlite`, Transaktionen, BLOBs, `*_async`), `clipboard` (Pure-Go Win32 UTF-16LE + `!windows`-Stub), `xlsx` (Pure-Go `excelize/v2` mit Formeln, Styles & One-Shot-Helpern) — siehe [DATA_AND_DESKTOP.md](DATA_AND_DESKTOP.md) | `sqlite_test.lua`, `xlsx_test.lua`, `clipboard_test.lua` & `examples/sqlite_xlsx_demo.lua` grün; Zero-CGO |
