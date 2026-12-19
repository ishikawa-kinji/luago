# LuaGo Web-, Text- & CLI-Module (`http`, `regex`, `template`, `cli`, `log`, `uuid`)

Alle 6 Module von Phase 10 basieren zu **100 % auf der Go-Standardbibliothek (0 externe Dependencies, Zero-CGO)**.

---

## `require("http")` — Async HTTP/HTTPS Client, URL-Helper & Server

- **Async Client (`Promise<Response>`):**
  - `http.request(opts)`, `http.stream(url_or_opts [, opts])`, `http.get(url [, opts])`, `http.head(url [, opts])`, `http.delete(url [, opts])`, `http.post(url [, body [, opts]])`, `http.put(url [, body [, opts]])`, `http.patch(url [, body [, opts]])`.
  - **Optionen:** `headers`, `query`, `body` (`string`/`buffer`), `json`, `form`, `multipart` (`field -> string | { filename, content, content_type } | { file }`), `basic_auth = { user, pass }`, `bearer`, `timeout_ms` (Default `30000`), `follow_redirects` (Default `true`), `insecure_skip_verify`, `save_to` (streamt Download direkt in Datei), `stream = true` (Streaming-Modus).
  - **Response:** `{ status, status_text, ok, url, headers (lowercase), body, bytes_written, :json() }`.
- **Client-Streaming (`stream = true` oder `http.stream(...)`, `with`-kompatibel):**
  - Liefert das Response-Objekt sofort nach dem Empfang der Header (`timeout_ms` gilt nur für Connect + Header, sodass langlaufende LLM-/SSE-Streams nicht abgebrochen werden).
  - Methoden (alle `[async]` außer `:close()`):
    - `resp:read([max_bytes [, { timeout_ms }]])` → `Promise<string | nil>` (`nil` bei EOF)
    - `resp:read_line([{ timeout_ms }])` → `Promise<string | nil>` (ideal für **Ollama NDJSON**)
    - `resp:read_sse([{ timeout_ms }])` → `Promise<{ event, data, id, retry } | nil>` (Server-Sent Events)
    - `resp:read_all([{ timeout_ms }])` → `Promise<string>`
    - `resp:close()` → schließt Body & Transport (idempotent)
  ```lua
  with(async.await(http.post("http://127.0.0.1:11434/api/generate", nil, {
      json = { model = "llama3", prompt = "Hallo!", stream = true },
      stream = true,
  })), function(resp)
      while true do
          local line = async.await(resp:read_line())
          if not line then break end
          local chunk = assert(json.decode(line))
          io.write(chunk.response or "")
          if chunk.done then break end
      end
  end)
  ```
- **URL-Helper (synchron):** `http.parse_url(raw)`, `http.encode_query(tbl)`, `http.decode_query(q)`.
- **Async Server (`with`/`defer.close`-kompatibel, Handler darf `async.await` nutzen!):**
  - `local srv = assert(http.listen(addr, function(req, res) ... end [, { max_body_bytes }]))`
  - `http.serve(addr, handler [, opts])` → `Promise`.
  - `srv:addr()`, `srv:url()`, `srv:wait()`, `srv:close()`.
  - `req`: `{ method, path, raw_query, query, headers, body, remote_addr, :json() }`.
  - `res`: `:status(code)`, `:header(k, v)`, `:text(s [, code])`, `:html(s [, code])`, `:json(val [, code])`, `:bytes(data [, ct [, code]])`, `:redirect(url [, code])`, `:file(path)`, `:write_chunk(data)` (streamt & flusht sofort), `:send_sse(ev_or_str)` (setzt `text/event-stream`-Header & flusht Event-Block).

## `require("regex")` — RE2 Reguläre Ausdrücke

- `regex.compile(pattern)` → `Pattern | nil, err` (Methoden: `:pattern()`, `:match(s)`, `:find(s)`, `:find_all(s [, n])`, `:captures(s)`, `:captures_all(s [, n])`, `:replace(s, repl_or_fn)`, `:replace_literal(s, repl)`, `:split(s [, n])`).
- Alle Methoden auch direkt als `regex.match(pat, s)`, usw. plus `regex.quote_meta(s)`.
- `:captures` liefert 1-basierte Gruppen (`[1]` = Vollmatch) **und** benannte Gruppen (`(?P<name>...)` als `cap.name`).
- `:replace` akzeptiert sowohl `$1`/`${name}` als auch eine Lua-Callback-Funktion `function(full, g1, ...) return ... end`.

## `require("template")` — Go `text/template` & `html/template`

- `template.compile(src [, opts])` → `Template | nil, err` (`:render(data)`)
- `template.render(src, data [, opts])` → `string | nil, err`
- `template.render_file(path, data [, opts])` → `string | nil, err`
- **Optionen:** `html = true` (XSS-sicheres Escaping), `missing_key = "default"|"zero"|"error"`, `delims = { "{{", "}}" }`.
- **Eingebaute Funktionen:** `upper`, `lower`, `trim`, `join`, `replace`, `contains`, `has_prefix`, `has_suffix`, `default`, `json`.

## `require("cli")` — Flag-Parser & Terminal-Helfer

- `cli.parse(argv, spec)` → `{ flags, args, help, usage } | nil, err, usage` (unterstützt `int`/`number`/`string`/`bool`, Short-Flags, `--no-flag`, `required`, `--`, `-h`/`--help`).
- `cli.usage(spec)` → formatierter Hilfetext.
- `cli.color(text, style)` (respektiert `NO_COLOR`), `cli.strip_ansi(s)`.
- `cli.table(headers, rows [, { padding, border = "simple"|"ascii"|"none" }])` (UTF-8- und ANSI-breitenkorrekt).
- `cli.progress_bar(current, total [, width])`, `cli.prompt(question [, default])`, `cli.confirm(question [, default])`.

## `require("log")` — Strukturiertes Logging (Text & JSON)

- Pro `LState` isolierter Standard-Logger: `log.debug/info/warn/error(msg [, fields])`, `log.set_level("debug"|"info"|"warn"|"error"|"off")`, `log.get_level()`, `log.set_format("text"|"json")`, `log.set_output("stderr"|"stdout"|path)`, `log.close()`.
- Eigene Instanzen (`with`-fähig): `log.new({ level, format, output, fields })` mit `:with(extra_fields)` für Child-Logger.

## `require("uuid")`

- `uuid.v4()` — zufällige RFC-4122-UUID.
- `uuid.v7()` — zeitlich sortierbare RFC-9562-UUID.
- `uuid.is_valid(str)` → `bool`, `uuid.version(str)` → `int | nil`.

---

Integrierte Praxisbeispiele: `examples/http_api_demo.lua` (`--self-test` oder `--port 8080`) und `examples/report_template_demo.lua`.
