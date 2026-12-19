# LuaGo Netzwerk- & Daten-Module (`net`, `buffer`, `json`, `base64`, `crypto`)

Alle Module sind in **Pure Go (Zero-CGO, ohne zusätzliche externe Abhängigkeiten)** umgesetzt und eigenständig über `require(...)` nutzbar — `buffer`, `json`, `base64` und `crypto` funktionieren auch komplett unabhängig von Netzwerkverbindungen.

Wo sinnvoll, akzeptieren `base64`, `crypto`, `json.decode` sowie `net` sowohl Lua-`string` als auch `Buffer`-Instanzen.

---

## `require("buffer")`
Wachsender Byte-Puffer mit Lese-Cursor für binäre Protokolle.
- **Erzeugen:** `buffer.new([string_or_cap_or_buf])`, `buffer.from_hex(hex)`, `buffer.from_bytes(tbl)`
- **Metamethoden:** `#buf`, `tostring(buf)`
- **Inspektion & Cursor:** `len()`, `remaining()`, `pos()`, `seek(off)`, `reset()`, `compact()`, `to_string([s [, e]])`, `to_hex()`, `to_bytes()`, `byte(idx)`, `set_byte(idx, v)`, `slice([s [, e]])`
- **Schreiben (chainable):** `write(data)`, `write_u8`, `write_u16_be/le`, `write_u32_be/le`, `write_i32_be/le`, `write_f32_be/le`, `write_f64_be/le`
- **Lesen:** `read(n)`, `read_all()`, `read_line()` (behält unvollständige Zeilen ohne `\n`), `read_u8`, `read_u16_be/le`, `read_u32_be/le`, `read_i32_be/le`, `read_f32_be/le`, `read_f64_be/le`

## `require("json")`
- `json.null` — Sentinel für JSON `null` (pro `LState` erzeugt)
- `json.array([tbl])` — markiert eine Tabelle explizit als JSON-Array (`[]` bei leerer Tabelle)
- `json.encode(val [, { pretty = bool, indent = "  " }])` → `string | nil, err` (erkennt Zyklen, lehnt `NaN`/`Inf` ab)
- `json.decode(str_or_buf)` → `value | nil, err`

## `require("base64")`
- `encode(data)` / `decode(str_or_buf)` (Standard mit Padding)
- `encode_raw(data)` / `decode_raw(str_or_buf)` (Standard ohne Padding)
- `encode_url(data)` / `decode_url(str_or_buf)` (URL-sicher mit Padding)
- `encode_raw_url(data)` / `decode_raw_url(str_or_buf)` (URL-sicher ohne Padding)

## `require("crypto")`
- **Hashes (Hex oder `raw = true`):** `md5(data [, raw])`, `sha1(data [, raw])`, `sha256(data [, raw])`, `sha512(data [, raw])`
- **Prüfsummen:** `crc32(data [, init])` (IEEE), `crc32c(data [, init])` (Castagnoli), `adler32(data)`
- **HMAC & Helfer:** `hmac(algo, key, data [, raw])`, `constant_time_eq(a, b)`, `random_bytes(n)`, `hex_encode(data)`, `hex_decode(hex)`
- **Streaming-Hasher:** `crypto.hasher(algo)` (`md5`, `sha1`, `sha256`, `sha512`, `crc32`, `crc32c`, `adler32`) mit `h:update(data)`, `h:digest([raw])`, `h:sum32()`, `h:reset()`

## `require("net")`
Vollständig über den Event-Loop (`internal/eventloop`) an `async`/`await` angebunden.
- **Funktionen:**
  - `tcp_connect(addr [, { timeout_ms }])` → `Promise<TcpConn>`
  - `tcp_listen(addr)` → `TcpListener | nil, err`
  - `udp_bind(addr)` → `UdpSocket | nil, err`
  - `udp_connect(addr)` → `UdpSocket | nil, err`
  - `split_host_port(addr)` → `host, port | nil, err`
  - `join_host_port(host, port)` → `addr`
  - `resolve_host(host)` → `Promise<string[]>`
- **`TcpListener`:** `addr()`, `accept([{ timeout_ms }])` → `Promise<TcpConn>`, `close()`
- **`TcpConn`:** `local_addr()`, `remote_addr()`, `read([max [, opts]])`, `read_exact(n [, opts])`, `read_line([opts])`, `write(data [, opts])`, `set_nodelay(bool)`, `close_write()`, `close()`
- **`UdpSocket`:** `local_addr()`, `remote_addr()`, `send_to(data, addr [, opts])`, `send(data [, opts])`, `recv_from([max [, opts]])` → `Promise<data, sender_addr>`, `recv([max [, opts]])`, `close()`
