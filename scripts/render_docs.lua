-- Offline Markdown-zu-HTML Generator für die LuaGo-Dokumentation
-- Nutzt ausschließlich eingebaute LuaGo-Module (0 externe Tools).
--
-- Nutzung:
--   luago.exe scripts\render_docs.lua --in . --out dist\docs\html --version 0.1.0

local cli = require("cli")
local fs = require("fs")
local path = require("path")
local lg = require("luago")
local proc = require("process")

local parsed, perr, usage = cli.parse(arg, {
	name = "render_docs.lua",
	description = "Konvertiert README.md und docs/*.md in eine eigenständige Offline-HTML-Dokumentation.",
	flags = {
		{ name = "in", type = "string", default = ".", description = "Repository-Wurzelverzeichnis" },
		{ name = "out", short = "o", type = "string", required = true, description = "Zielverzeichnis für HTML-Dateien" },
		{ name = "version", type = "string", default = lg.version, description = "Versionsnummer für Footer" },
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

local in_root = parsed.flags["in"]
local out_dir = parsed.flags.out
local version = parsed.flags.version

assert(fs.mkdir_all(out_dir))

local STYLE_CSS = [[
:root {
  --bg: #f8fafc;
  --surface: #ffffff;
  --sidebar: #0f172a;
  --sidebar-text: #cbd5e1;
  --sidebar-active: #38bdf8;
  --text: #0f172a;
  --muted: #475569;
  --border: #e2e8f0;
  --code-bg: #1e293b;
  --code-text: #e2e8f0;
  --inline-code-bg: #e2e8f0;
  --accent: #0284c7;
  --quote-bg: #f0f9ff;
}
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: var(--bg); color: var(--text); line-height: 1.6; }
.layout { display: flex; min-height: 100vh; }
.sidebar { width: 250px; flex-shrink: 0; background: var(--sidebar); color: var(--sidebar-text); padding: 1.25rem 1rem; position: sticky; top: 0; height: 100vh; overflow-y: auto; }
.brand { font-size: 1.2rem; font-weight: 700; color: #f8fafc; margin-bottom: 0.25rem; }
.brand-sub { font-size: 0.78rem; color: #94a3b8; margin-bottom: 1.25rem; }
.nav-section { font-size: 0.7rem; text-transform: uppercase; letter-spacing: 0.08em; color: #64748b; margin: 1rem 0 0.4rem; }
.nav-link { display: block; color: var(--sidebar-text); text-decoration: none; padding: 0.3rem 0.55rem; border-radius: 6px; font-size: 0.9rem; margin-bottom: 0.15rem; }
.nav-link:hover { background: rgba(255,255,255,0.08); color: #fff; }
.nav-link.active { background: rgba(56,189,248,0.16); color: var(--sidebar-active); font-weight: 600; }
.main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.topbar { background: var(--surface); border-bottom: 1px solid var(--border); padding: 0.65rem 2rem; display: flex; flex-wrap: wrap; gap: 1rem; font-size: 0.9rem; }
.topbar a { color: var(--muted); text-decoration: none; font-weight: 500; }
.topbar a:hover { color: var(--accent); }
.content { max-width: 920px; width: 100%; margin: 0 auto; padding: 2rem; background: var(--surface); flex: 1; border-left: 1px solid var(--border); border-right: 1px solid var(--border); }
h1, h2, h3, h4 { color: #0f172a; line-height: 1.3; margin-top: 1.6em; margin-bottom: 0.6em; }
h1 { font-size: 2rem; margin-top: 0; border-bottom: 2px solid var(--border); padding-bottom: 0.35rem; }
h2 { font-size: 1.45rem; border-bottom: 1px solid var(--border); padding-bottom: 0.25rem; }
h3 { font-size: 1.15rem; }
a { color: var(--accent); }
p { margin: 0.75em 0; }
ul, ol { margin: 0.6em 0 0.8em 1.5rem; padding: 0; }
li { margin: 0.25em 0; }
code { font-family: "Cascadia Code", Consolas, "Courier New", monospace; font-size: 0.88em; background: var(--inline-code-bg); padding: 0.12em 0.36em; border-radius: 4px; }
pre { background: var(--code-bg); color: var(--code-text); padding: 1rem; border-radius: 8px; overflow-x: auto; line-height: 1.45; }
pre code { background: transparent; color: inherit; padding: 0; font-size: 0.86rem; }
blockquote { margin: 1rem 0; padding: 0.75rem 1rem; border-left: 4px solid var(--accent); background: var(--quote-bg); color: #0c4a6e; border-radius: 0 6px 6px 0; }
blockquote p { margin: 0.25em 0; }
table { border-collapse: collapse; width: 100%; margin: 1rem 0; font-size: 0.92rem; display: block; overflow-x: auto; }
th, td { border: 1px solid var(--border); padding: 0.5rem 0.75rem; text-align: left; vertical-align: top; }
th { background: #f1f5f9; font-weight: 600; }
tr:nth-child(even) td { background: #f8fafc; }
hr { border: none; border-top: 1px solid var(--border); margin: 1.8rem 0; }
.footer { text-align: center; padding: 1rem; color: var(--muted); font-size: 0.82rem; border-top: 1px solid var(--border); background: var(--bg); }
@media (max-width: 820px) {
  .layout { flex-direction: column; }
  .sidebar { width: 100%; height: auto; position: static; }
  .content { padding: 1.25rem; border: none; }
}
]]

local function escape_html(s)
	s = string.gsub(s, "&", "&amp;")
	s = string.gsub(s, "<", "&lt;")
	s = string.gsub(s, ">", "&gt;")
	s = string.gsub(s, '"', "&quot;")
	return s
end

local function trim(s)
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function slugify(s)
	local clean = string.lower(s)
	clean = string.gsub(clean, "`", "")
	clean = string.gsub(clean, "<[^>]+>", "")
	clean = string.gsub(clean, "[^%w%-%s]", "")
	clean = string.gsub(clean, "%s+", "-")
	clean = string.gsub(clean, "%-+", "-")
	clean = string.gsub(clean, "^%-+", "")
	clean = string.gsub(clean, "%-+$", "")
	return clean ~= "" and clean or "section"
end

local function rewrite_link(href, is_readme)
	if string.match(href, "^https?://") or string.match(href, "^mailto:") or string.sub(href, 1, 1) == "#" then
		return href
	end
	local base, anchor = string.match(href, "^([^#]+)(#.*)$")
	if not base then
		base = href
		anchor = ""
	end
	if is_readme then
		if string.match(base, "^docs/([^/]+)%.md$") then
			local name = string.match(base, "^docs/([^/]+)%.md$")
			return name .. ".html" .. anchor
		elseif string.match(base, "^examples/") then
			return "../../" .. base .. anchor
		end
	else
		if base == "../README.md" then
			return "README.html" .. anchor
		elseif string.match(base, "^%.%./examples/") then
			return "../" .. base .. anchor
		elseif string.match(base, "^([^/]+)%.md$") then
			local name = string.match(base, "^([^/]+)%.md$")
			return name .. ".html" .. anchor
		end
	end
	return href
end

local function render_inline(text, is_readme)
	local code_tokens = {}
	local link_tokens = {}

	-- 1. Protect inline code spans before escaping/formatting.
	local s = string.gsub(text, "`([^`]+)`", function(code)
		local idx = #code_tokens + 1
		code_tokens[idx] = "<code>" .. escape_html(code) .. "</code>"
		return "\001CODE" .. tostring(idx) .. "\002"
	end)

	-- 2. Protect Markdown links [label](href).
	s = string.gsub(s, "%[([^%]]+)%]%(([^%)]+)%)", function(label, href)
		local idx = #link_tokens + 1
		local target = escape_html(rewrite_link(trim(href), is_readme))
		local lbl = escape_html(label)
		lbl = string.gsub(lbl, "%*%*(.-)%*%*", "<strong>%1</strong>")
		lbl = string.gsub(lbl, "%*(.-)%*", "<em>%1</em>")
		lbl = string.gsub(lbl, "\001CODE(%d+)\002", function(i)
			return code_tokens[tonumber(i)]
		end)
		link_tokens[idx] = '<a href="' .. target .. '">' .. lbl .. "</a>"
		return "\001LINK" .. tostring(idx) .. "\002"
	end)

	-- 3. Escape remaining raw HTML.
	s = escape_html(s)

	-- 4. Bold & italic.
	s = string.gsub(s, "%*%*(.-)%*%*", "<strong>%1</strong>")
	s = string.gsub(s, "%*([^%*]+)%*", "<em>%1</em>")

	-- 5. Restore protected tokens.
	s = string.gsub(s, "\001LINK(%d+)\002", function(i)
		return link_tokens[tonumber(i)]
	end)
	s = string.gsub(s, "\001CODE(%d+)\002", function(i)
		return code_tokens[tonumber(i)]
	end)
	return s
end

local function split_table_row(line)
	local s = trim(line)
	if string.sub(s, 1, 1) == "|" then
		s = string.sub(s, 2)
	end
	if string.sub(s, -1) == "|" then
		s = string.sub(s, 1, -2)
	end
	local cells = {}
	local start = 1
	while true do
		local pos = string.find(s, "|", start, true)
		if not pos then
			cells[#cells + 1] = trim(string.sub(s, start))
			break
		end
		cells[#cells + 1] = trim(string.sub(s, start, pos - 1))
		start = pos + 1
	end
	return cells
end

local function is_table_sep(line)
	local s = trim(line)
	if not string.find(s, "|", 1, true) then
		return false
	end
	local cells = split_table_row(s)
	if #cells == 0 then
		return false
	end
	for _, c in ipairs(cells) do
		if not string.match(c, "^:?%-+:?$") then
			return false
		end
	end
	return true
end

local function markdown_to_html(md, is_readme)
	md = string.gsub(md, "\r\n", "\n")
	md = string.gsub(md, "\r", "\n")
	local lines = {}
	local pos = 1
	while true do
		local nl = string.find(md, "\n", pos, true)
		if not nl then
			lines[#lines + 1] = string.sub(md, pos)
			break
		end
		lines[#lines + 1] = string.sub(md, pos, nl - 1)
		pos = nl + 1
	end

	local out = {}
	local title = nil
	local i = 1
	local n = #lines

	while i <= n do
		local line = lines[i]
		local trimmed = trim(line)

		-- Fenced code block
		local fence, lang = string.match(trimmed, "^(```+)%s*(.*)$")
		if fence then
			local code_lines = {}
			i = i + 1
			while i <= n do
				local cl = lines[i]
				if string.match(trim(cl), "^```+") then
					i = i + 1
					break
				end
				code_lines[#code_lines + 1] = escape_html(cl)
				i = i + 1
			end
			local cls = ""
			if lang ~= "" then
				cls = ' class="lang-' .. escape_html(lang) .. '"'
			end
			out[#out + 1] = "<pre><code" .. cls .. ">" .. table.concat(code_lines, "\n") .. "</code></pre>"

		-- Blank line
		elseif trimmed == "" then
			i = i + 1

		-- Heading
		elseif string.match(line, "^(#+)%s+(.+)$") then
			local hashes, htext = string.match(line, "^(#+)%s+(.+)$")
			local level = math.min(6, #hashes)
			if level == 1 and not title then
				title = trim(htext)
			end
			local id = slugify(htext)
			out[#out + 1] = string.format('<h%d id="%s">%s</h%d>', level, id, render_inline(trim(htext), is_readme), level)
			i = i + 1

		-- Horizontal rule
		elseif string.match(trimmed, "^%-%-%-+$") or string.match(trimmed, "^%*%*%*+$") then
			out[#out + 1] = "<hr>"
			i = i + 1

		-- GFM Table
		elseif i < n and string.find(line, "|", 1, true) and is_table_sep(lines[i + 1]) then
			local hdr_cells = split_table_row(line)
			local tbuf = { "<table><thead><tr>" }
			for _, cell in ipairs(hdr_cells) do
				tbuf[#tbuf + 1] = "<th>" .. render_inline(cell, is_readme) .. "</th>"
			end
			tbuf[#tbuf + 1] = "</tr></thead><tbody>"
			i = i + 2
			while i <= n and trim(lines[i]) ~= "" and string.find(lines[i], "|", 1, true) do
				local row_cells = split_table_row(lines[i])
				tbuf[#tbuf + 1] = "<tr>"
				for j = 1, #hdr_cells do
					tbuf[#tbuf + 1] = "<td>" .. render_inline(row_cells[j] or "", is_readme) .. "</td>"
				end
				tbuf[#tbuf + 1] = "</tr>"
				i = i + 1
			end
			tbuf[#tbuf + 1] = "</tbody></table>"
			out[#out + 1] = table.concat(tbuf, "\n")

		-- Blockquote
		elseif string.match(trimmed, "^>") then
			local q_lines = {}
			while i <= n and string.match(trim(lines[i]), "^>") do
				local qtext = string.gsub(trim(lines[i]), "^>%s?", "")
				q_lines[#q_lines + 1] = "<p>" .. render_inline(qtext, is_readme) .. "</p>"
				i = i + 1
			end
			out[#out + 1] = "<blockquote>" .. table.concat(q_lines, "\n") .. "</blockquote>"

		-- Unordered list
		elseif string.match(line, "^%s*[%-%*]%s+") then
			local lbuf = { "<ul>" }
			while i <= n and string.match(lines[i], "^%s*[%-%*]%s+") do
				local item = string.gsub(lines[i], "^%s*[%-%*]%s+", "")
				lbuf[#lbuf + 1] = "<li>" .. render_inline(item, is_readme) .. "</li>"
				i = i + 1
			end
			lbuf[#lbuf + 1] = "</ul>"
			out[#out + 1] = table.concat(lbuf, "\n")

		-- Ordered list
		elseif string.match(line, "^%s*%d+%.%s+") then
			local lbuf = { "<ol>" }
			while i <= n and string.match(lines[i], "^%s*%d+%.%s+") do
				local item = string.gsub(lines[i], "^%s*%d+%.%s+", "")
				lbuf[#lbuf + 1] = "<li>" .. render_inline(item, is_readme) .. "</li>"
				i = i + 1
			end
			lbuf[#lbuf + 1] = "</ol>"
			out[#out + 1] = table.concat(lbuf, "\n")

		-- Paragraph
		else
			local p_lines = {}
			while i <= n do
				local pl = lines[i]
				local pt = trim(pl)
				if pt == ""
					or string.match(pt, "^```+")
					or string.match(pl, "^#+%s+")
					or string.match(pt, "^%-%-%-+$")
					or string.match(pt, "^>")
					or string.match(pl, "^%s*[%-%*]%s+")
					or string.match(pl, "^%s*%d+%.%s+")
					or (i < n and string.find(pl, "|", 1, true) and is_table_sep(lines[i + 1]))
				then
					break
				end
				p_lines[#p_lines + 1] = render_inline(pt, is_readme)
				i = i + 1
			end
			out[#out + 1] = "<p>" .. table.concat(p_lines, " ") .. "</p>"
		end
	end

	return table.concat(out, "\n"), title
end

local PRIORITY_ORDER = {
	"README",
	"GUIDE",
	"INDEX",
	"AI_ASSISTANT_GUIDE",
	"ROADMAP",
}

local function label_for(stem)
	local labels = {
		README = "README",
		GUIDE = "Anwender-Handbuch",
		INDEX = "Modul-Index",
		AI_ASSISTANT_GUIDE = "KI-Leitfaden",
		ROADMAP = "Roadmap",
		STDLIB = "Stdlib (Lua 5.1)",
		SCOPE = "with & defer",
		ASYNC = "Async / Event-Loop",
		SYSTEM = "System & Prozesse",
		NET_AND_DATA = "Net, Buffer & Crypto",
		FORMATS_AND_ARCHIVES = "Formate & Archive",
		WEB_AND_TOOLING = "HTTP, Regex & CLI",
		DATA_AND_DESKTOP = "SQLite, Excel & Clipboard",
		AUDIO = "Audio & FFmpeg",
		TIME_AND_GRAPHICS = "Zeit, Canvas & Fenster",
		UI = "Natives UI",
	}
	return labels[stem] or stem
end

local pages = {}
local readme_path = path.join(in_root, "README.md")
if fs.is_file(readme_path) then
	pages[#pages + 1] = { stem = "README", src = readme_path, is_readme = true }
end

local docs_dir = path.join(in_root, "docs")
local doc_entries = assert(fs.list_dir(docs_dir))
local doc_stems = {}
for _, e in ipairs(doc_entries) do
	if e.is_file and string.lower(path.ext(e.name)) == ".md" then
		local stem = string.sub(e.name, 1, #e.name - 3)
		doc_stems[#doc_stems + 1] = stem
	end
end
table.sort(doc_stems)

local prio_rank = {}
for idx, s in ipairs(PRIORITY_ORDER) do
	prio_rank[s] = idx
end
table.sort(doc_stems, function(a, b)
	local ra = prio_rank[a] or 100
	local rb = prio_rank[b] or 100
	if ra ~= rb then
		return ra < rb
	end
	return a < b
end)

for _, stem in ipairs(doc_stems) do
	pages[#pages + 1] = { stem = stem, src = path.join(docs_dir, stem .. ".md"), is_readme = false }
end

-- Write stylesheet
assert(fs.write_file(path.join(out_dir, "style.css"), STYLE_CSS))

-- Render every page
for _, page in ipairs(pages) do
	local md = assert(fs.read_file(page.src))
	local body_html, page_title = markdown_to_html(md, page.is_readme)
	local full_title = (page_title or label_for(page.stem)) .. " — LuaGo " .. version

	local nav_items = {}
	for _, item in ipairs(pages) do
		local active = (item.stem == page.stem) and " active" or ""
		nav_items[#nav_items + 1] = string.format('<a class="nav-link%s" href="%s.html">%s</a>',
			active, item.stem, escape_html(label_for(item.stem)))
	end

	local html = table.concat({
		"<!DOCTYPE html>",
		'<html lang="de">',
		"<head>",
		'<meta charset="utf-8">',
		'<meta name="viewport" content="width=device-width, initial-scale=1">',
		"<title>" .. escape_html(full_title) .. "</title>",
		'<link rel="stylesheet" href="style.css">',
		"</head>",
		"<body>",
		'<div class="layout">',
		'  <aside class="sidebar">',
		'    <div class="brand">LuaGo</div>',
		'    <div class="brand-sub">Version ' .. escape_html(version) .. " (Pure Go / Zero-CGO)</div>",
		'    <div class="nav-section">Dokumentation</div>',
		"    " .. table.concat(nav_items, "\n    "),
		"  </aside>",
		'  <div class="main">',
		'    <nav class="topbar">',
		'      <a href="GUIDE.html">Anwender-Handbuch</a>',
		'      <a href="INDEX.html">Modul-Index</a>',
		'      <a href="AI_ASSISTANT_GUIDE.html">KI-Leitfaden</a>',
		'      <a href="README.html">README</a>',
		'      <a href="ROADMAP.html">Roadmap</a>',
		"    </nav>",
		'    <main class="content">',
		body_html,
		"    </main>",
		'    <footer class="footer">LuaGo ' .. escape_html(version) .. " — Offline-Dokumentation (auch als Markdown unter <code>docs/</code> verfügbar)</footer>",
		"  </div>",
		"</div>",
		"</body>",
		"</html>",
		"",
	}, "\n")

	assert(fs.write_file(path.join(out_dir, page.stem .. ".html"), html))
end

print(string.format("HTML-Dokumentation erzeugt: %d Seiten in %s", #pages, out_dir))
