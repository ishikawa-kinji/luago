# LuaGo Datenbank, Excel & Clipboard (`sqlite`, `xlsx`, `clipboard`)

Alle drei Module von Phase 11 sind **100 % Pure Go (Zero-CGO)**.

---

## `require("sqlite")` *(`modernc.org/sqlite`, Pure Go / Zero-CGO)*

Eingebettetes SQLite3 ohne C-Compiler oder externe DLLs. `DB`-Handles sind vollständig mit `with(...)` und `defer.close(...)` kompatibel.

- **Öffnen:** `local db = assert(sqlite.open(dsn))` (Default: `":memory:"`).
  - Nutzt `MaxOpenConns(1)`, sodass `:memory:`-Datenbanken geteilt bleiben und `SQLITE_BUSY` bei `*_async` vermieden wird.
- **Parameter:** Als Varargs (`db:exec(sql, a, b)`) oder als einzelnes Array-Table (`db:exec(sql, { a, b })`). Unterstützt `nil`, `boolean`, `number` (`int64`/`float64`), `string` und `buffer` (BLOB).
- **Methoden auf `db`:**
  - `db:exec(sql [, params...])` → `{ rows_affected, last_insert_id } | nil, err`
  - `db:query(sql [, params...])` → `rows_array, cols_array | nil, err` (jede Zeile als `{ col = val }`)
  - `db:query_one(sql [, params...])` → `row_table | nil` (oder `nil, err` bei SQL-Fehler)
  - `db:query_value(sql [, params...])` → erster Spaltenwert der 1. Zeile (oder `nil`)
  - `db:exec_async(sql [, params...])` → `Promise<{ rows_affected, last_insert_id }>`
  - `db:query_async(sql [, params...])` → `Promise<rows_array, cols_array>`
  - `db:transaction(function(tx) ... end)` → automatisches `COMMIT` (gibt alle Rückgabewerte weiter) oder `ROLLBACK` bei Fehler (`tx` unterstützt `:exec`, `:query`, `:query_one`, `:query_value`).
  - `db:is_open()` → `bool`, `db:close()` → `true | nil, err` (idempotent).

```lua
with(assert(sqlite.open("app.db")), function(db)
	assert(db:exec("CREATE TABLE IF NOT EXISTS notes (id INTEGER PRIMARY KEY, text TEXT)"))
	db:transaction(function(tx)
		assert(tx:exec("INSERT INTO notes (text) VALUES (?)", "Hallo SQLite"))
	end)
	local rows = assert(db:query("SELECT * FROM notes"))
	print(#rows, rows[1].text)
end)
```

## `require("xlsx")` *(`github.com/xuri/excelize/v2`, Pure Go)*

Lesen, Schreiben, Formatieren und Formel-Auswertung für Excel-Arbeitsmappen (`.xlsx`). `Workbook`-Handles sind `with`-/`defer.close`-kompatibel.

- **Modul-Funktionen:**
  - `xlsx.new()` → neues `Workbook`
  - `xlsx.open(path)` → `Workbook | nil, err`
  - `xlsx.open_bytes(str_or_buf)` → `Workbook | nil, err`
  - `xlsx.read_sheet(path [, sheet [, { headers = false }]])` → One-Shot-Lesen (erstes Sheet als Default)
  - `xlsx.write_sheet(path, rows [, { sheet = "Sheet1", headers, start_row, bold_header }])` → One-Shot-Export
- **Workbook-Methoden:**
  - Sheets: `sheets()`, `new_sheet(name)`, `delete_sheet(name)`, `rename_sheet(old, new)`, `set_active_sheet(name_or_index)`
  - Zellen & Formeln: `set_cell(sheet, cell, val)`, `get_cell(sheet, cell)`, `set_formula(sheet, cell, formula)`, `get_formula(sheet, cell)`, `calc_cell(sheet, cell)`
  - Zeilen & Layout: `get_rows(sheet [, { headers }])`, `set_row(sheet, row_num, arr)`, `write_rows(sheet, rows [, { headers, start_row, bold_header }])`, `set_col_width(sheet, start_col, end_col, width)`
  - Ausgabe: `save(path)`, `to_bytes()`, `close()`

## `require("clipboard")` *(Pure Go Win32; Stubs auf Nicht-Windows)*

- `clipboard.available()` → `true` (Windows) / `false` (andere Plattformen)
- `clipboard.has_text()` → `bool`
- `clipboard.get_text()` → `string | nil, err` (Unicode UTF-16LE)
- `clipboard.set_text(str)` → `true | nil, err`
- `clipboard.clear()` → `true | nil, err`

---

Integriertes Praxisbeispiel: `examples/sqlite_xlsx_demo.lua` (optional `-o umsatz.xlsx`).
