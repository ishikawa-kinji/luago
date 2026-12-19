-- Integriertes Praxisbeispiel für Phase 11:
-- SQLite (Transaktion + Aggregation) -> Excel (.xlsx mit Formeln & 2 Sheets) -> Rücklesen + CLI-Tabelle
--
-- Nutzung:
--   luago.exe examples\sqlite_xlsx_demo.lua
--   luago.exe examples\sqlite_xlsx_demo.lua -o umsatz.xlsx

local sqlite = require("sqlite")
local xlsx = require("xlsx")
local cli = require("cli")
local fs = require("fs")
local path = require("path")
local proc = require("process")

local parsed, perr, usage = cli.parse(arg, {
	name = "sqlite_xlsx_demo.lua",
	description = "Aggregiert Verkaufsdaten in SQLite und exportiert eine Excel-Arbeitsmappe.",
	flags = {
		{ name = "output", short = "o", type = "string", description = "Optionaler Ausgabepfad (.xlsx)" },
	},
})
if not parsed then
	io.stderr:write("Fehler: " .. perr .. "\n\n" .. usage)
	proc.exit(2)
end
if parsed.help then
	print(usage)
	proc.exit(0)
end

scoped(function(defer)
	local out_path = parsed.flags.output
	if not out_path then
		local tmp = assert(fs.temp_dir("", "luago-p11-demo-*"))
		defer(fs.remove_all, tmp)
		out_path = path.join(tmp, "umsatz.xlsx")
	end

	local detail_rows, summary_rows
	with(assert(sqlite.open(":memory:")), function(db)
		assert(db:exec([[
			CREATE TABLE sales (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				kategorie TEXT NOT NULL,
				produkt TEXT NOT NULL,
				betrag REAL NOT NULL
			)
		]]))

		db:transaction(function(tx)
			local data = {
				{ "Software", "LuaGo Pro",   149.0 },
				{ "Software", "Support-Abo",  79.0 },
				{ "Hardware", "USB-Stick",    24.5 },
				{ "Hardware", "Tastatur",     89.0 },
				{ "Buecher",  "Lua Guide",    39.0 },
			}
			for _, row in ipairs(data) do
				assert(tx:exec("INSERT INTO sales (kategorie, produkt, betrag) VALUES (?, ?, ?)", row))
			end
		end)

		detail_rows = assert(db:query("SELECT id, kategorie, produkt, betrag FROM sales ORDER BY id"))
		summary_rows = assert(db:query([[
			SELECT kategorie, COUNT(*) AS anzahl, SUM(betrag) AS summe
			FROM sales
			GROUP BY kategorie
			ORDER BY summe DESC
		]]))
	end)

	with(xlsx.new(), function(wb)
		assert(wb:rename_sheet("Sheet1", "Umsatz"))
		assert(wb:write_rows("Umsatz", detail_rows, {
			headers = { "id", "kategorie", "produkt", "betrag" },
			bold_header = true,
		}))
		assert(wb:set_col_width("Umsatz", "A", "A", 8))
		assert(wb:set_col_width("Umsatz", "B", "C", 18))
		assert(wb:set_col_width("Umsatz", "D", "D", 14))

		assert(wb:new_sheet("Zusammenfassung"))
		assert(wb:write_rows("Zusammenfassung", summary_rows, {
			headers = { "kategorie", "anzahl", "summe" },
			bold_header = true,
		}))
		local total_row = #summary_rows + 2
		assert(wb:set_cell("Zusammenfassung", "A" .. total_row, "Gesamt"))
		assert(wb:set_formula("Zusammenfassung", "C" .. total_row, "SUM(C2:C" .. (#summary_rows + 1) .. ")"))
		assert(wb:set_col_width("Zusammenfassung", "A", "C", 18))
		assert(wb:set_active_sheet("Zusammenfassung"))
		assert(wb:save(out_path))
	end)

	local total_calc
	with(assert(xlsx.open(out_path)), function(wb)
		local total_row = #summary_rows + 2
		total_calc = assert(wb:calc_cell("Zusammenfassung", "C" .. total_row))
	end)

	local tbl_rows = {}
	for _, r in ipairs(summary_rows) do
		tbl_rows[#tbl_rows + 1] = { r.kategorie, tostring(r.anzahl), string.format("%.2f EUR", r.summe) }
	end
	tbl_rows[#tbl_rows + 1] = { cli.color("Gesamt (Excel SUM)", "bold,green"), tostring(#detail_rows), string.format("%.2f EUR", tonumber(total_calc) or 0) }

	print(cli.table({ "Kategorie", "Positionen", "Summe" }, tbl_rows, { border = "ascii" }))
	print("Excel-Datei erzeugt:", out_path, "(" .. tostring(assert(fs.stat(out_path)).size) .. " Bytes)")
end)
