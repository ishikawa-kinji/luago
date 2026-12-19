# LuaGo Audio (`require("audio")`)

Das Audio-Modul ist in **Pure Go (Zero-CGO)** direkt auf `github.com/ebitengine/oto/v3` aufgebaut und nutzt einen eigenen Mixer im kanonischen Format **Stereo, 44100 Hz, 16-bit Signed Little-Endian (`s16le`)**.

Das Audiogerät wird **lazy** beim ersten `play()` geöffnet — Laden, Dekodieren, Synthese und Headless-Tests funktionieren auch ohne Soundkarte.

## Unterstützte Formate

### Eingebaut (immer verfügbar, Pure Go)
- **WAV** (PCM 8/16/24/32-bit & IEEE Float 32-bit, Mono/Stereo/Multi-Channel)
- **MP3** (`github.com/hajimehoshi/go-mp3`)
- **OGG/Vorbis** (`github.com/jfreymuth/oggvorbis`)
- **FLAC** (`github.com/mewkiz/flac`, inkl. 8/16/24-bit Skalierung)

### Optionales `ffmpeg`-Fallback für alle weiteren Formate
Für Formate wie `.opus`, `.m4a`, `.aac`, `.wma`, `.aiff` oder Tonspuren aus Videos kann der Nutzer `ffmpeg` selbst bereitstellen. LuaGo ruft `ffmpeg` direkt ohne Shell (`exec.Command`) auf und dekodiert nach `s16le` Stereo 44100 Hz.

Suchreihenfolge:
1. Explizit im Skript: `audio.set_ffmpeg("C:\\pfad\\ffmpeg.exe")` (`nil` = Auto-Erkennung, `false` = deaktivieren)
2. Umgebungsvariable `LUAGO_FFMPEG`
3. System-`PATH` (`ffmpeg`)

Prüfen in Lua: `audio.has_ffmpeg()`, `audio.ffmpeg_path()`.

## Lua-API

### Laden, Streamen & Synthese
- `audio.load(path [, { format, use_ffmpeg }])` → `Sound | nil, err` (RAM-Puffer, ideal für SFX)
- `audio.load_bytes(str_or_buf [, { format, use_ffmpeg }])` → `Sound | nil, err`
- `audio.stream(path [, { format, use_ffmpeg, autoplay, volume, pan, loop }])` → `Voice | nil, err` (Streaming mit geringem RAM-Verbrauch)
- `audio.from_pcm(str_or_buf, sample_rate [, channels])` → `Sound`
- `audio.tone(freq_hz, duration_ms [, { wave = "sine"|"square"|"triangle"|"sawtooth", volume = 0.5 }])` → `Sound`

### Globale Mixer-Steuerung
- `audio.play(sound_or_voice [, { volume, pan, loop }])` → `Voice | nil, err`
- `audio.master_volume()` / `audio.set_master_volume(v)`
- `audio.active_voices()`, `audio.stop_all()`, `audio.pause_all()`, `audio.resume_all()`
- `audio.sample_rate()` → `44100`, `audio.supported_formats()` → `{ "wav", "mp3", "ogg", "flac" }`
- `audio.set_ffmpeg(path | false | nil)`, `audio.has_ffmpeg()`, `audio.ffmpeg_path()`

### `Sound`-Methoden
- `s:play([opts])`, `s:duration()`, `s:sample_rate()`, `s:channels()`, `s:samples()`, `s:format()`, `s:to_pcm()`

### `Voice`-Methoden
- `v:play()`, `v:pause()`, `v:resume()`, `v:stop()`, `v:close()`
- `v:is_playing()`, `v:is_paused()`
- `v:volume()` / `v:set_volume(v)`, `v:pan()` / `v:set_pan(-1..1)`, `v:loop()` / `v:set_loop(bool)`
- `v:position()`, `v:duration()`, `v:seek(seconds)`
