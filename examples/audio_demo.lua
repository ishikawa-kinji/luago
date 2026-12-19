local audio = require("audio")
local async = require("async")

print("=== LuaGo Audio Demo ===")
print("Sample-Rate:", audio.sample_rate(), "Hz")
print("Eingebaute Formate:", table.concat(audio.supported_formats(), ", "))
print("FFmpeg verfuegbar:", audio.has_ffmpeg(), tostring(audio.ffmpeg_path() or ""))

-- Kurzer C-Dur-Akkord per Synthese (laeuft ohne externe Audio-Dateien)
local c4 = audio.tone(261.63, 450, { wave = "sine", volume = 0.2 })
local e4 = audio.tone(329.63, 450, { wave = "sine", volume = 0.2 })
local g4 = audio.tone(392.00, 450, { wave = "sine", volume = 0.2 })

async.run(function()
	local v1, err1 = audio.play(c4, { pan = -0.6 })
	if not v1 then
		print("Kein Audio-Ausgabegeraet verfuegbar:", err1)
		return
	end
	async.await(async.sleep(100))
	audio.play(e4, { pan = 0.0 })
	async.await(async.sleep(100))
	audio.play(g4, { pan = 0.6 })
	async.await(async.sleep(500))
	audio.stop_all()
end)

print("Fertig.")
