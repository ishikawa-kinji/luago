# LuaGo Ressourcen-Management (`scope`, globales `with` & `scoped`)

Das Modul `scope` bringt zwei bewährte Ressourcen-Muster in LuaGo — ohne Syntax-Fork von Lua 5.1:

- **Python-artiges `with(res1 [, res2, ...], fn)`** (global und als `scope.with`)
- **Go-artiges `scoped(fn)` mit `defer`** (global und als `scope.scoped`)
- **`scope.using(enter_fn, exit_fn)`** zum schnellen Erstellen eigener Context-Manager

## `with` (Python-Stil)

Schließt oder verlässt eine oder mehrere Ressourcen beim Verlassen von `fn` garantiert in umgekehrter (**LIFO-**)Reihenfolge — auch bei Fehlern. Alle Rückgabewerte von `fn` (inkl. eingebetteter `nil`s) werden durchgereicht.

Unterstützte Ressourcen-Formen (in dieser Prüfreihenfolge):
1. **Context-Manager** mit `__enter`/`__exit` (oder `enter`/`exit`). Gibt `__exit(self, err)` den Wert `true` zurück, gilt ein aufgetretener Fehler als behandelt und `with` liefert `nil`.
2. **Handles mit `:close()`** — alle Lua-`io`-Dateien, `net`-Sockets/Listener, `registry`-Handles, `window`, sowie künftige `archive`-/`sqlite`-Handles.
3. **Explizites Paar `{ value, cleanup_fn }`** — `cleanup_fn(value, err)` wird am Ende ausgeführt.

```lua
-- Einzelne Datei
local content = with(assert(io.open("config.json", "r")), function(f)
	return f:read("*a")
end)

-- Mehrere Handles (Cleanup-Reihenfolge: dst -> src)
with(assert(io.open("in.bin", "rb")), assert(io.open("out.bin", "wb")), function(src, dst)
	dst:write(src:read("*a"))
end)

-- Eigener Context-Manager
local temp_dir = scope.using(
	function() return assert(fs.temp_dir("", "work-*")) end,
	function(dir) fs.remove_all(dir) end
)
with(temp_dir, function(dir)
	-- Temp-Ordner wird am Ende automatisch entfernt
end)
```

> **Hinweis:** Ist eine übergebene Ressource `nil` (z. B. wenn `assert()` vergessen wurde), schließt `with` alle bereits geöffneten Ressourcen sauber und wirft einen klaren Fehler (`did you forget assert()?`).

## `scoped` & `defer` (Go-Stil)

`scoped(fn, ...)` übergibt ein `defer`-Objekt an `fn`. Alle registrierten Cleanups laufen beim Verlassen des Scopes in **LIFO-Reihenfolge** — egal ob über `return` oder `error()`.

- **`defer(cleanup_fn, ...)`**: Registriert einen Aufruf inkl. Argumenten (auch mit `nil`) und gibt ein Token mit `token:cancel()` zurück.
- **`defer.close(handle)`**: Registriert `:close()` (bzw. `__exit`/`exit`) und **gibt `handle` direkt zurück** (ideal für `local f = defer.close(assert(io.open(...)))`).
- **`defer.count()`**: Liefert die Anzahl aktiver (nicht gecancelter) Cleanups.

```lua
local result = scoped(function(defer)
	local tmp = assert(fs.temp_dir("", "work-*"))
	defer(fs.remove_all, tmp)

	local f = defer.close(assert(io.open(path.join(tmp, "out.txt"), "w")))
	f:write("Hallo Welt\n")
	return "fertig"
end)
```

### Fehlerregeln
- Alle aktiven Cleanups laufen selbst dann, wenn ein vorheriges Cleanup einen Fehler wirft.
- Scheitert der Body, hat der Originalfehler Vorrang vor eventuellen Cleanup-Fehlern.
- War der Body erfolgreich, wird der erste Cleanup-Fehler weitergereicht.

## Volle `async`/`await`-Kompatibilität

In Standard-Lua 5.1 darf `coroutine.yield()` (`async.await`) nicht über eine `pcall`/`xpcall`-C-Grenze hinweg aufgerufen werden. `scope` ist deshalb in reinem Lua umgesetzt und erkennt über `eventloop.Loop.IsTaskThread`, ob es in einer Event-Loop-Coroutine läuft. In diesem Fall nutzt es automatisch `async.pawait(async.spawn(...))`:

```lua
async.run(function()
	with(assert(net.tcp_listen("127.0.0.1:0")), function(ln)
		with(async.await(net.tcp_connect(ln:addr())), function(cli)
			async.await(cli:write("PING\n"))
			return async.await(cli:read_line())
		end)
	end)
end)
```

Sowohl der Body als auch `defer`- und `__exit`-Callbacks dürfen `async.await(...)` direkt verwenden. Ein lauffähiges Beispiel findest du in `examples/scope_demo.lua`.
