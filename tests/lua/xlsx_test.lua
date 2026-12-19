local xlsx = require("xlsx")
local fs = require("fs")
local path = require("path")

scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "luago-xlsx-*"))
	defer(fs.remove_all, tmp)

	local xlsx_path = path.join(tmp, "report.xlsx")
	local bytes

	-- 1. Build workbook with sheets, formulas, bold header & styles
	with(xlsx.new(), function(wb)
		assert(wb:rename_sheet("Sheet1", "Umsatz"))
		local idx = assert(wb:new_sheet("Temp"))
		assert(idx == 2)
		assert(wb:delete_sheet("Temp"))
		local sheets = assert(wb:sheets())
		assert(#sheets == 1 and sheets[1] == "Umsatz")

		assert(wb:write_rows("Umsatz", {
			{ Produkt = "Apfel", Betrag = 10 },
			{ Produkt = "Birne", Betrag = 25 },
		}, { headers = { "Produkt", "Betrag" }, bold_header = true }))
		assert(wb:set_cell("Umsatz", "A4", "Summe"))
		assert(wb:set_formula("Umsatz", "B4", "SUM(B2:B3)"))
		assert(assert(wb:get_formula("Umsatz", "B4")) == "SUM(B2:B3)")
		assert(assert(wb:calc_cell("Umsatz", "B4")) == "35")
		assert(wb:set_col_width("Umsatz", "A", "B", 18))
		assert(wb:set_active_sheet("Umsatz"))

		assert(wb:save(xlsx_path))
		bytes = assert(wb:to_bytes())
	end)

	-- 2. Reopen from disk
	with(assert(xlsx.open(xlsx_path)), function(wb)
		assert(assert(wb:get_cell("Umsatz", "A2")) == "Apfel")
		assert(assert(wb:calc_cell("Umsatz", "B4")) == "35")
		local rows, headers = assert(wb:get_rows("Umsatz", { headers = true }))
		assert(#headers == 2 and headers[1] == "Produkt" and headers[2] == "Betrag")
		assert(rows[1].Produkt == "Apfel" and rows[1].Betrag == "10")
		assert(rows[2].Produkt == "Birne" and rows[2].Betrag == "25")
	end)

	-- 3. Reopen from memory bytes
	with(assert(xlsx.open_bytes(bytes)), function(wb)
		assert(assert(wb:get_cell("Umsatz", "A3")) == "Birne")
	end)

	-- 4. One-shot write_sheet & read_sheet
	local quick_path = path.join(tmp, "quick.xlsx")
	assert(xlsx.write_sheet(quick_path, {
		{ Name = "Alice", Score = 99 },
		{ Name = "Bob", Score = 87 },
	}, { sheet = "Scores" }))
	local qrows, qheaders = assert(xlsx.read_sheet(quick_path, "Scores", { headers = true }))
	assert(#qheaders == 2 and qrows[1].Name == "Alice" and qrows[2].Score == "87")
end)
