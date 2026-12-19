-- Kleines Hilfsmodul für die Bundled-App-Vorlage
local M = {}

function M.bytes(n)
	if n < 1024 then
		return string.format("%d B", n)
	elseif n < 1024 * 1024 then
		return string.format("%.1f KB", n / 1024)
	end
	return string.format("%.2f MB", n / (1024 * 1024))
end

local function disp_len(s)
	return utf8.len(s) or #s
end

function M.box(title, lines)
	local width = disp_len(title) + 2
	for _, line in ipairs(lines) do
		local len = disp_len(line)
		if len > width then
			width = len
		end
	end
	width = width + 2

	local out = {
		"+" .. string.rep("-", width) .. "+",
		"| " .. title .. string.rep(" ", width - disp_len(title) - 1) .. "|",
		"+" .. string.rep("-", width) .. "+",
	}
	for _, line in ipairs(lines) do
		out[#out + 1] = "| " .. line .. string.rep(" ", width - disp_len(line) - 1) .. "|"
	end
	out[#out + 1] = "+" .. string.rep("-", width) .. "+"
	return table.concat(out, "\n")
end

return M
