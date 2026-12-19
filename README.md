# LuaGo

LuaGo ist eine Lua-5.1-Laufzeitumgebung in **Pure Go** (**Zero-CGO** auf Windows) auf Basis von `github.com/yuin/gopher-lua`. Sie verbindet vollständige Lua-5.1-Standardbibliotheks-Parität (inkl. `utf8` & `bit32`) mit 33 direkt integrierten Modulen (inkl. globalem `with` & `scoped`/`defer`).

> **[Anwender-Handbuch](docs/GUIDE.md)** · **[Modul-Index](docs/INDEX.md)** · **[KI-Assistenten-Leitfaden](docs/AI_ASSISTANT_GUIDE.md)** · **[Roadmap](docs/ROADMAP.md)**

## Highlights & Module

- **Zero-CGO / Eine Binary:** `luago.exe` (CLI) und `luagow.exe` (GUI ohne Konsolenfenster) kommen ohne C-Compiler und ohne externe DLLs aus.
- **HiDPI-Ready:** Per-Monitor v2 DPI-Awareness wird unter Windows automatisch aktiviert.
- **Script-Bundler (`luago build`):** Macht aus Lua-Skripten (plus Modulen/Assets) eigenständige `.exe`-Dateien — ganz ohne Go-Installation auf dem Zielsystem.
- **Globale Stdlib:** Vollständige Lua-5.1-Parität + `utf8` & `bit32` ([docs/STDLIB.md](docs/STDLIB.md)).

| Bereich | Module (`require(...)`) | Doku |
|---|---|---|
| Laufzeit & Assets | `luago` (`version`, `os`, `arch`, `go_version`, `bundled`, `read_asset`, `list_assets`) | [docs/INDEX.md](docs/INDEX.md) |
| Ressourcen | `scope` (auch global: `with`, `scoped`/`defer`, `scope.using`, async-fähig) | [docs/SCOPE.md](docs/SCOPE.md) |
| Concurrency | `async` (Single-Threaded Event-Loop, Coroutinen, Goroutine-Bridge) | [docs/ASYNC.md](docs/ASYNC.md) |
| System | `path`, `fs` (sync/async), `registry` (Windows), `process` (`exec`/`spawn`) | [docs/SYSTEM.md](docs/SYSTEM.md) |
| Netzwerk & Daten | `net` (TCP/UDP async), `buffer`, `json`, `base64`, `crypto` | [docs/NET_AND_DATA.md](docs/NET_AND_DATA.md) |
| Formate & Archive | `csv`, `xml`, `ini`/`.env`, `yaml`, `toml`, `compress` (`gzip`/`zlib`/`flate`/`zstd`), `archive` (`zip`, `tar`/`tar.gz`) | [docs/FORMATS_AND_ARCHIVES.md](docs/FORMATS_AND_ARCHIVES.md) |
| Web, Text & CLI | `http` (HTTPS Client + Server), `regex`, `template`, `cli`, `log`, `uuid` | [docs/WEB_AND_TOOLING.md](docs/WEB_AND_TOOLING.md) |
| DB, Excel & Desktop | `sqlite` (Zero-CGO), `xlsx` (Excel), `clipboard` (Windows) | [docs/DATA_AND_DESKTOP.md](docs/DATA_AND_DESKTOP.md) |
| Audio | `audio` (WAV, MP3, OGG, FLAC via `oto/v3` + optionales `ffmpeg`-Fallback) | [docs/AUDIO.md](docs/AUDIO.md) |
| Zeit & 2D-Grafik | `time`, `canvas`, `window` (Win32-Software & Ebitengine-GPU) | [docs/TIME_AND_GRAPHICS.md](docs/TIME_AND_GRAPHICS.md) |
| Native UI | `ui` (Box-Layout, Standard-Controls, Dialoge, `ui.canvas`) | [docs/UI.md](docs/UI.md) |

## Quickstart

```powershell
# CLI & GUI bauen (Zero-CGO)
$env:CGO_ENABLED = "0"
go build -o luago.exe ./cmd/luago
go build -ldflags "-H=windowsgui" -o luagow.exe ./cmd/luago

# Beispielskript ausführen
.\luago.exe examples\hello.lua hallo welt

# Interaktive REPL starten
.\luago.exe

# Spielbare 2D-Demo (Win32 oder GPU)
.\luago.exe examples\pong_demo.lua
.\luago.exe examples\pong_demo.lua --gpu

# Native UI-Demo ohne Konsolenfenster
.\luagow.exe examples\ui_demo.lua

# Eigenständige .exe aus der Bundler-Vorlage erstellen
.\luago.exe build examples\bundled_app\main.lua --dir examples\bundled_app -o bundled_app.exe
.\luago.exe build examples\ui_file_inspector.lua --gui -o file_inspector.exe

# Release-Paket (dist/*.zip + SHA256SUMS.txt) erstellen
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.0

# Alle Go- & Lua-Tests ausführen
go test -v ./...
```

Weitere praxisnahe Beispielskripte (SHA-256-Hasher, paralleler Task-Runner, HTTP-Server, Port-Scanner, PNG-Diagramm-Generator, Windows-Inventar, Datei-Inspektor-GUI) sowie Details zu allen CLI-Flags und Modulen findest du im [Anwender-Handbuch](docs/GUIDE.md) und im [Modul-Index](docs/INDEX.md).

**Tipp für KI-gestütztes Scripting:** Gib [docs/AI_ASSISTANT_GUIDE.md](docs/AI_ASSISTANT_GUIDE.md) als Kontext in einen KI-Assistenten — die Datei enthält die komplette API-Landkarte aller 33 Module, Lua-5.1-Regeln und eine klare Entscheidungsmatrix, ab wann der Go-Interpreter selbst erweitert werden sollte.

## Lizenz

MIT — siehe [LICENSE](LICENSE).
