local audio = require("audio")
local buffer = require("buffer")
local fs = require("fs")
local path = require("path")

-- Basic metadata
assert(audio.sample_rate() == 44100)
local fmts = audio.supported_formats()
local fmt_map = {}
for _, f in ipairs(fmts) do
	fmt_map[f] = true
end
assert(fmt_map["wav"] and fmt_map["mp3"] and fmt_map["ogg"] and fmt_map["flac"])

-- Tone synthesis & Sound methods
for _, wave in ipairs({ "sine", "square", "triangle", "sawtooth" }) do
	local t = audio.tone(440, 100, { wave = wave, volume = 0.25 })
	assert(t:format() == "tone")
	assert(t:sample_rate() == 44100)
	assert(t:channels() == 2)
	assert(math.abs(t:duration() - 0.1) < 0.005)
	assert(t:samples() == 4410)
	assert(string.find(tostring(t), "audio.sound", 1, true))
end

-- from_pcm (string & buffer)
local pcm_buf = buffer.new()
for _ = 1, 100 do
	pcm_buf:write_u16_le(1000):write_u16_le(1000)
end
local spcm1 = assert(audio.from_pcm(pcm_buf, 44100, 2))
assert(spcm1:samples() == 100 and spcm1:format() == "pcm")
local raw_pcm = spcm1:to_pcm()
assert(#raw_pcm == 400)
local spcm2 = assert(audio.from_pcm(raw_pcm, 44100, 2))
assert(spcm2:samples() == 100)

-- Build a valid 16-bit stereo 44100 Hz WAV file
local function make_wav(frames)
	local pcm = buffer.new()
	for i = 1, frames do
		local v = (i % 100) * 100
		pcm:write_u16_le(v):write_u16_le(v)
	end
	local data_len = #pcm
	local wav = buffer.new()
	wav:write("RIFF")
		:write_u32_le(36 + data_len)
		:write("WAVE")
		:write("fmt ")
		:write_u32_le(16)
		:write_u16_le(1)       -- PCM
		:write_u16_le(2)       -- stereo
		:write_u32_le(44100)   -- sample rate
		:write_u32_le(44100 * 4)
		:write_u16_le(4)       -- block align
		:write_u16_le(16)      -- bits per sample
		:write("data")
		:write_u32_le(data_len)
		:write(pcm)
	return wav
end

local tmp = assert(fs.temp_dir("", "luago-audio-test-*"))
local stream_voice = nil
local ok, err = pcall(function()
	local wav_buf = make_wav(4410) -- 0.1s
	local wav_path = path.join(tmp, "test.wav")
	assert(fs.write_file(wav_path, wav_buf:to_string()))

	-- load & load_bytes
	local s_file = assert(audio.load(wav_path))
	assert(s_file:format() == "wav" and s_file:samples() == 4410)
	local s_mem = assert(audio.load_bytes(wav_buf))
	assert(s_mem:format() == "wav" and s_mem:samples() == 4410)

	-- stream handle controls (without requiring OS audio device)
	stream_voice = assert(audio.stream(wav_path, { volume = 0.5, pan = -0.5, loop = true }))
	assert(math.abs(stream_voice:volume() - 0.5) < 1e-6)
	assert(math.abs(stream_voice:pan() - (-0.5)) < 1e-6)
	assert(stream_voice:loop() == true)
	assert(stream_voice:is_playing() == false)
	assert(stream_voice:is_paused() == false)
	assert(string.find(tostring(stream_voice), "audio.voice", 1, true))
	stream_voice:set_volume(0.8)
	stream_voice:set_pan(0.25)
	stream_voice:set_loop(false)
	assert(math.abs(stream_voice:volume() - 0.8) < 1e-6)
	assert(math.abs(stream_voice:pan() - 0.25) < 1e-6)
	assert(stream_voice:loop() == false)
	assert(stream_voice:seek(0.05))
	assert(math.abs(stream_voice:position() - 0.05) < 0.005)
	stream_voice:stop()
	stream_voice:close()
	stream_voice = nil

	-- ffmpeg disable / auto config & helpful error message
	assert(audio.set_ffmpeg(false))
	assert(audio.has_ffmpeg() == false)
	assert(audio.ffmpeg_path() == nil)

	local fake_opus = path.join(tmp, "sample.opus")
	assert(fs.write_file(fake_opus, "not-opus"))
	local op_s, op_err = audio.load(fake_opus)
	assert(op_s == nil and type(op_err) == "string" and string.find(op_err, "ffmpeg", 1, true),
		"expected ffmpeg hint error, got: " .. tostring(op_err))

	assert(audio.set_ffmpeg(nil))
	assert(type(audio.has_ffmpeg()) == "boolean")

	-- Master volume & global controls
	audio.set_master_volume(0.75)
	assert(math.abs(audio.master_volume() - 0.75) < 1e-6)
	audio.pause_all()
	audio.resume_all()
	audio.stop_all()
	assert(audio.active_voices() == 0)

	-- Optional silent playback smoke check (tolerates headless CI without audio hardware)
	local quiet = audio.tone(440, 30, { volume = 0.0 })
	local v = quiet:play({ volume = 0.0 })
	if v ~= nil then
		v:pause()
		assert(v:is_paused() == true)
		v:resume()
		v:stop()
		v:close()
	end
end)

if stream_voice ~= nil then
	stream_voice:close()
end
fs.remove_all(tmp)
assert(ok, err)
