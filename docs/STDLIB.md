# LuaGo Standard Library

LuaGo baut auf `gopher-lua` auf und ergänzt die Standard-Library über `internal/stdlib` auf **Lua-5.1-Parität** plus die globalen Erweiterungen `utf8` (Lua 5.3/5.4) und `bit32` (Lua 5.2).

## Durchgeführte Paritäts-Fixes gegenüber `gopher-lua v1.1.2`

| Modul | Funktion | Änderung |
|---|---|---|
| `base` | `rawset(t, k, v)` | Gibt die geänderte Tabelle `t` zurück (statt 0 Rückgabewerte). |
| `base` | `tonumber(e [, base])` | Korrekte Unterstützung für wissenschaftliche Notation (`1e5`, `-2.5E-3`), Hex (`0xff`, `-0x10`), ASCII-Whitespace, Ablehnung von `_`/`inf`/`nan`, sowie strikte Integer-Basen `2..36` nach Lua 5.1. |
| `base` | `collectgarbage([opt])` | Unterstützt `"collect"`, `"count"` (in KB über `runtime.MemStats`), `"step"`, `"stop"`, `"restart"`, `"setpause"`, `"setstepmul"` und meldet Fehler bei ungültigen Optionen. |
| `math` | `math.huge` | Echtes `+Inf` (`math.Inf(1)`) statt `math.MaxFloat64`. |
| `math` | `math.random` / `randomseed` | Eigener PRNG pro `LState` (keine globale Race Condition), saubere Intervallprüfung. |
| `math` | `math.log(x [, base])` | Optionale Basis unterstützt (`base = 10`, `2` oder beliebig). |
| `string` | `string.byte(s [, i [, j]])` | Default für `j` ist `i` (nicht `-1`). |
| `string` | `string.char(...)` | Prüft Wertebereich `0..255`. |
| `string` | `string.format(fmt, ...)` | Vollständiger Lua-5.1-Format-Scanner (`%%`, `%c` inkl. High-Bytes, `%d`, `%i`, `%u`, `%o`, `%x`, `%X`, `%e`, `%E`, `%f`, `%g`, `%G`, `%q` Round-Trip-sicher, `%s`, Flags/Breite/Präzision). |
| `os` | `os.date([fmt [, time]])` | Setzt `yday` und `isdst` korrekt; erweiterte `strftime`-Unterstützung inkl. `%j`, `%u`, `%U`, `%W`, `%D`, `%R`, `%T`, `%n`, `%t`, `%%`. |
| `os` | `os.time([tbl])` | Prüft Pflichtfelder `year`, `month`, `day` wie Lua 5.1. |
| `os` | `os.execute([cmd])` | 0 Argumente gibt `1` (Shell verfügbar) zurück; liefert echte Prozess-Exit-Codes. |
| `os` | `os.setlocale([loc [, cat]])` | Validiert Kategorie; liefert `"C"` für `nil`/`""`/`"C"`/`"POSIX"`, sonst `nil` (statt `false`). |
| `io` | `io.lines` / `file:lines` | Wirft Fehler bei fehlenden Dateien; nutzt `file:read("*l")`, wodurch Zeilen > 4096 Bytes nicht abgeschnitten werden. |
| `debug` | `debug.traceback` / `debug.getinfo` / `debug.getmetatable` | Korrekte Stack-Level-Kompensation für Go-Wrapper, `short_src`-Feld, unveränderte Rückgabe nicht-stringiger Fehlerobjekte in `debug.traceback`, sowie Umgehung von `__metatable` in `debug.getmetatable` (für Tabellen und Userdata). |

## Dokumentierte Einschränkungen von `gopher-lua`

Diese Funktionen sind in der zugrunde liegenden `gopher-lua`-VM nicht vorgesehen bzw. aufgrund der Zero-CGO-Vorgabe bewusst nicht unterstützt:

- `string.dump`: Bytecode-Serialisierung wird von `gopher-lua` nicht unterstützt.
- `package.loadlib`: Das Laden nativer C-DLLs wird bewusst nicht unterstützt (Zero-CGO).
- `os.setlocale`: Es wird ausschließlich die `"C"`/`POSIX`-Locale unterstützt.

## Zusätzliche globale Standardmodule

Sowohl global als auch via `require(...)` verfügbar (`require("utf8") == utf8`, `require("bit32") == bit32`):

### `utf8`
- `utf8.charpattern`
- `utf8.char(...)`
- `utf8.len(s [, i [, j]])`
- `utf8.codepoint(s [, i [, j]])`
- `utf8.codes(s)`
- `utf8.offset(s, n [, i])`

### `bit32`
- `bit32.band(...)`, `bit32.bor(...)`, `bit32.bxor(...)`, `bit32.bnot(x)`, `bit32.btest(...)`
- `bit32.lshift(x, disp)`, `bit32.rshift(x, disp)`, `bit32.arshift(x, disp)`
- `bit32.lrotate(x, disp)`, `bit32.rrotate(x, disp)`
- `bit32.extract(n, field [, width])`, `bit32.replace(n, v, field [, width])`

## Tests

Alle Tests liegen unter `tests/lua/` und werden automatisch über `go test -v ./...` ausgeführt:
- `smoke_test.lua`
- `stdlib_base_test.lua`
- `stdlib_string_test.lua`
- `stdlib_table_math_test.lua`
- `stdlib_os_io_debug_test.lua`
- `stdlib_utf8_test.lua`
- `stdlib_bit32_test.lua`
