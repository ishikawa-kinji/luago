# LuaGo Async/Await & Event-Loop

LuaGo bietet über das eingebaute Modul `require("async")` kooperatives `async`/`await`, das blockierende Arbeit auf Go-Goroutinen auslagert und trotzdem vollständig race-free auf dem Single-Threaded `gopher-lua`-State arbeitet.

## Architektur

Ein `*lua.LState` in `gopher-lua` ist **nicht thread-safe**. Deshalb trennt LuaGo die Zuständigkeiten über das Leaf-Paket `internal/eventloop`:

- **Go-Goroutinen** führen ausschließlich reines Go-I/O aus (z. B. Timer, Datei-I/O, TCP/UDP). Sie greifen niemals direkt auf `*lua.LState` oder `lua.LValue` zu.
- **`Loop.Post(fn)`** reiht Abschluss-Callbacks thread-safe in eine `inbox`-Queue ein und weckt den Event-Loop über einen non-blocking Channel.
- **Event-Loop (`Step` / `Run`)** läuft ausschließlich auf dem Haupt-Lua-Thread, leert `inbox`, führt Microtasks aus und setzt pausierte Lua-Coroutinen (`LState.Resume`) fort.
- **`Loop.Step()`** ist nicht-blockierend, sodass sich der Event-Loop direkt pro Frame in die Win32-/Canvas-/UI-Loop einklinken lässt.

### Warum `async.pawait` neben `async.await`?
Wie Standard-Lua 5.1 kann `gopher-lua` nicht über eine `pcall`-Grenze hinweg yielden. Deshalb gibt es:
- `async.await(p)` — gibt die aufgelösten Werte zurück oder wirft bei Ablehnung einen Fehler.
- `async.pawait(p)` — gibt `true, v1, v2, ...` bzw. `false, err` zurück, ohne ein `pcall` zu benötigen.

## Lua-API (`require("async")`)

| Funktion | Beschreibung |
|---|---|
| `async.run(fn, ...)` | Startet `fn` als Task und pumpt den Event-Loop, bis alle offenen Tasks/Operationen beendet sind. Gibt alle Rückgabewerte von `fn` zurück (oder wirft bei Rejection/Deadlock). |
| `async.spawn(fn, ...)` | Startet `fn` als kooperativen Coroutine-Task und gibt sofort ein `Promise` zurück. |
| `async.await(val)` | Wartet auf ein `Promise` (oder gibt Nicht-Promise-Werte direkt zurück). Wirft bei Ablehnung den Fehler. |
| `async.pawait(val)` | Wie `await`, gibt jedoch `true, ...` oder `false, err` zurück (kein `pcall` nötig). |
| `async.sleep(ms)` | Gibt ein `Promise` zurück, das nach `ms` Millisekunden per Go-Timer erfüllt wird. |
| `async.yield()` | Gibt die Kontrolle kooperativ an andere bereite Tasks ab. |
| `async.all(list)` | Erfüllt sich mit einer Ergebnistabelle in ursprünglicher Reihenfolge, sobald alle Einträge erfüllt sind; lehnt sofort bei erster Rejection ab. |
| `async.race(list)` | Setzt sich mit dem Ergebnis/Fehler des ersten abgeschlossenen Eintrags (leere Liste wirft einen Fehler). |
| `async.resolve(...)` | Gibt ein bereits erfülltes `Promise` (inkl. Multi-Return) zurück. |
| `async.reject(err)` | Gibt ein bereits abgelehntes `Promise` zurück. |
| `async.defer()` | Erzeugt `promise, resolve, reject` für manuelle Steuerung. |

Ein `Promise`-Userdata unterstützt zudem `p:status()` (`"pending"`, `"fulfilled"`, `"rejected"`) und `tostring(p)`.

## Erweiterungsmuster für Go-Module

Jedes LuaGo-Modul erhält `*eventloop.Loop` und lagert blockierende Arbeit mit `loop.Go` aus:

```go
p := loop.Go(
	func(ctx context.Context) (any, error) {
		// Reines Go (kein Zugriff auf LState / LValue!)
		return doBlockingWork(ctx)
	},
	func(L *lua.LState, res any) ([]lua.LValue, error) {
		// Läuft wieder sicher auf dem Haupt-Lua-Thread
		return []lua.LValue{lua.LString(res.(string))}, nil
	},
)
L.Push(p.UserData(L))
return 1
```

Panics innerhalb der Worker-Goroutine werden automatisch abgefangen und in eine Promise-Rejection umgewandelt.
