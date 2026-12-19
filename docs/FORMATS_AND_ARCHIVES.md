# LuaGo Daten-, Konfigurations- & Archiv-Module

Alle 7 Module dieser Phase (`csv`, `xml`, `ini`, `yaml`, `toml`, `compress`, `archive`) sind **100 % Pure Go (Zero-CGO)** und akzeptieren beim Dekodieren bzw. Komprimieren sowohl Lua-`string` als auch `buffer`-Userdata.

---

## `require("csv")` *(Go-Stdlib `encoding/csv`)*
- `csv.decode(data [, { delimiter, comment, lazy_quotes, trim_leading_space, headers }])`
  - Ohne `headers`: Array von Zeilen-Arrays (`{ { "a", "b" }, ... }`).
  - Mit `headers = true`: Gibt `rows, headers` zurück (`rows[i][spaltenname]`).
- `csv.encode(rows [, { delimiter, crlf, headers }])` → `string | nil, err` (unterstützt Array- und Map-Zeilen; ohne explizite `headers` werden Keys aus der ersten Map-Zeile alphabetisch sortiert).
- `csv.read_file(path [, opts])` / `csv.write_file(path, rows [, opts])`.

## `require("xml")` *(Go-Stdlib `encoding/xml`)*
Einheitliche DOM-Knotenstruktur: `{ tag = "name", attrs = { ... }, text = "...", children = { ... } }`.
- `xml.decode(data)` → `node | nil, err`
- `xml.encode(node [, { pretty = false, indent = "  ", header = false }])` → `string | nil, err`
- `xml.find(node, tag)` → erster passender Nachkomme oder `nil`
- `xml.find_all(node, tag)` → Array aller passenden Nachkommen in Dokumentreihenfolge
- `xml.read_file(path)` / `xml.write_file(path, node [, opts])`

## `require("ini")` *(Pure Go, 0 Dependencies)*
Unterstützt klassische `.ini`/`.cfg`-Dateien (Sektionen, `#`/`;`-Kommentare, Quotes) sowie `.env`-Dateien:
- `ini.decode(data [, { parse_types = false }])` → `table | nil, err` (mit `parse_types = true` werden Booleans und Zahlen konvertiert).
- `ini.encode(tbl)` → `string`
- `ini.read_file(path [, opts])` / `ini.write_file(path, tbl)`
- `ini.parse_dotenv(data)` → `{ KEY = "VALUE" }` (unterstützt `export `, Single-/Double-Quotes und Escapes).
- `ini.load_dotenv(path [, { override = false }])` → lädt Variablen in die Prozessumgebung und gibt die Map zurück.

## `require("yaml")` *(`gopkg.in/yaml.v3`, Pure Go)*
- `yaml.decode(data)` → `value | nil, err`
- `yaml.decode_all(data)` → Array aller Dokumente (`---`-getrennt)
- `yaml.encode(value [, { indent = 2 }])` → `string | nil, err` (erkennt zyklische Referenzen)
- `yaml.read_file(path)` / `yaml.write_file(path, value [, opts])`

## `require("toml")` *(`github.com/pelletier/go-toml/v2`, Pure Go)*
- `toml.decode(data)` → `table | nil, err`
- `toml.encode(tbl)` → `string | nil, err` (Root muss eine Key-Value-Tabelle sein)
- `toml.read_file(path)` / `toml.write_file(path, tbl)`

---

## `require("compress")` *(Stdlib + `klauspost/compress/zstd`)*
- `compress.gzip(data [, level])` / `compress.gunzip(data)`
- `compress.zlib_compress(data [, level])` / `compress.zlib_decompress(data)`
- `compress.deflate(data [, level])` / `compress.inflate(data)`
- `compress.zstd_compress(data [, level])` / `compress.zstd_decompress(data)`
  - `level`: `"fastest"`/`1`, `"default"`/`2` (Standard), `"better"`/`3`, `"best"`/`4`.

## `require("archive")` *(Go-Stdlib `archive/zip`, `archive/tar`, `compress/gzip`)*

Alle Entpack-Funktionen sind über `safeExtractPath` gegen **Zip-Slip / Path-Traversal** (`..`, absolute Pfade, Laufwerksbuchstaben, NUL-Bytes) geschützt.

- **ZIP (High-Level):**
  - `archive.zip_list(path)` → `{ { name, size, compressed_size, is_dir, mod_time }, ... }`
  - `archive.zip_read(path, name)` → `string | nil, err`
  - `archive.zip_extract(path, dst_dir)` → `count | nil, err`
  - `archive.zip_create(path, dir_or_map)` → `count | nil, err` (`map`: `entry_name -> string|buffer`)
- **ZIP Handle-API (`with` & `defer.close`-kompatibel):**
  - `with(assert(archive.create_zip(path)), function(zw) zw:add_bytes(...); zw:add_file(...); zw:add_dir(...) end)`
  - `with(assert(archive.open_zip(path)), function(zr) zr:list(); zr:exists(...); zr:read(...); zr:extract_to(...) end)`
- **TAR / TAR.GZ:**
  - Automatische Gzip-Erkennung beim Lesen (Magic Bytes `0x1f 0x8b`); beim Schreiben automatisch bei `.tar.gz`/`.tgz` oder per `{ gzip = true|false }`.
  - `archive.tar_list(path)`, `archive.tar_read(path, name)`, `archive.tar_extract(path, dst_dir)`, `archive.tar_create(path, dir_or_map [, opts])`.

Ein kombiniertes Beispiel findest du in `examples/formats_archive_demo.lua`.
