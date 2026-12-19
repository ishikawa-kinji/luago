local clipboard = require("clipboard")

assert(type(clipboard.available()) == "boolean")
assert(type(clipboard.has_text()) == "boolean")

if not clipboard.available() then
	local v, err = clipboard.get_text()
	assert(v == nil and type(err) == "string")
	return
end

-- In headless/restricted sandboxes OpenClipboard may be denied; do not fail the suite in that case.
local prev, prev_err = clipboard.get_text()
if prev == nil and prev_err ~= nil then
	return
end

scoped(function(defer)
	defer(function()
		if prev == "" then
			clipboard.clear()
		else
			clipboard.set_text(prev)
		end
	end)

	local sample = "LuaGo Clipboard Test ÄÖÜß"
	local ok, serr = clipboard.set_text(sample)
	if not ok then
		-- Restricted desktop session; skip mutating test gracefully.
		return
	end
	assert(clipboard.has_text() == true)
	assert(assert(clipboard.get_text()) == sample)
	assert(clipboard.clear())
	assert(clipboard.get_text() == "")
end)
