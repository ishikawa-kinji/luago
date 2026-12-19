package audio

import (
	"fmt"

	lua "github.com/yuin/gopher-lua"

	"luago/internal/modules/buffer"
)

const (
	soundTypeName = "luago.audio.sound"
	voiceTypeName = "luago.audio.voice"
)

// Loader returns the Lua module loader for `require("audio")`.
func Loader(eng *Engine) lua.LGFunction {
	return func(L *lua.LState) int {
		registerSoundMT(L, eng)
		registerVoiceMT(L)

		mod := L.NewTable()
		L.SetField(mod, "load", L.NewFunction(makeLoad(eng)))
		L.SetField(mod, "load_bytes", L.NewFunction(makeLoadBytes(eng)))
		L.SetField(mod, "stream", L.NewFunction(makeStream(eng)))
		L.SetField(mod, "from_pcm", L.NewFunction(audioFromPCM))
		L.SetField(mod, "tone", L.NewFunction(audioTone))
		L.SetField(mod, "play", L.NewFunction(makePlay(eng)))

		L.SetField(mod, "master_volume", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(eng.MasterVolume()))
			return 1
		}))
		L.SetField(mod, "set_master_volume", L.NewFunction(func(L *lua.LState) int {
			eng.SetMasterVolume(float64(L.CheckNumber(1)))
			return 0
		}))
		L.SetField(mod, "active_voices", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(eng.ActiveVoices()))
			return 1
		}))
		L.SetField(mod, "stop_all", L.NewFunction(func(L *lua.LState) int {
			eng.StopAll()
			return 0
		}))
		L.SetField(mod, "pause_all", L.NewFunction(func(L *lua.LState) int {
			eng.PauseAll()
			return 0
		}))
		L.SetField(mod, "resume_all", L.NewFunction(func(L *lua.LState) int {
			eng.ResumeAll()
			return 0
		}))
		L.SetField(mod, "sample_rate", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LNumber(SampleRate))
			return 1
		}))
		L.SetField(mod, "supported_formats", L.NewFunction(func(L *lua.LState) int {
			tbl := L.CreateTable(4, 0)
			tbl.RawSetInt(1, lua.LString("wav"))
			tbl.RawSetInt(2, lua.LString("mp3"))
			tbl.RawSetInt(3, lua.LString("ogg"))
			tbl.RawSetInt(4, lua.LString("flac"))
			L.Push(tbl)
			return 1
		}))
		L.SetField(mod, "set_ffmpeg", L.NewFunction(func(L *lua.LState) int {
			if L.GetTop() == 0 || L.Get(1) == lua.LNil {
				eng.SetFFmpegAuto()
				L.Push(lua.LTrue)
				return 1
			}
			switch v := L.Get(1).(type) {
			case lua.LBool:
				if !bool(v) {
					eng.SetFFmpegDisabled()
				} else {
					eng.SetFFmpegAuto()
				}
			case lua.LString:
				eng.SetFFmpegPath(string(v))
			default:
				L.ArgError(1, "string, false, or nil expected")
			}
			L.Push(lua.LTrue)
			return 1
		}))
		L.SetField(mod, "has_ffmpeg", L.NewFunction(func(L *lua.LState) int {
			L.Push(lua.LBool(eng.ResolveFFmpeg() != ""))
			return 1
		}))
		L.SetField(mod, "ffmpeg_path", L.NewFunction(func(L *lua.LState) int {
			p := eng.ResolveFFmpeg()
			if p == "" {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LString(p))
			return 1
		}))

		L.Push(mod)
		return 1
	}
}

func pushErr(L *lua.LState, err error) int {
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func wrapSound(L *lua.LState, s *Sound) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = s
	L.SetMetatable(ud, L.GetTypeMetatable(soundTypeName))
	return ud
}

func wrapVoice(L *lua.LState, v *Voice) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = v
	L.SetMetatable(ud, L.GetTypeMetatable(voiceTypeName))
	return ud
}

func checkSound(L *lua.LState, idx int) *Sound {
	ud := L.CheckUserData(idx)
	if s, ok := ud.Value.(*Sound); ok {
		return s
	}
	L.ArgError(idx, "audio sound expected")
	return nil
}

func checkVoice(L *lua.LState, idx int) *Voice {
	ud := L.CheckUserData(idx)
	if v, ok := ud.Value.(*Voice); ok {
		return v
	}
	L.ArgError(idx, "audio voice expected")
	return nil
}

func parseLoadOpts(L *lua.LState, idx int) (format string, forceFFmpeg bool) {
	if L.GetTop() < idx || L.Get(idx) == lua.LNil {
		return "", false
	}
	opts := L.CheckTable(idx)
	if v := opts.RawGetString("format"); v != lua.LNil {
		format = v.String()
	}
	forceFFmpeg = lua.LVAsBool(opts.RawGetString("use_ffmpeg"))
	return format, forceFFmpeg
}

func applyVoiceOpts(v *Voice, opts *lua.LTable) {
	if opts == nil {
		return
	}
	if val := opts.RawGetString("volume"); val != lua.LNil {
		if num, ok := val.(lua.LNumber); ok {
			v.SetVolume(float64(num))
		}
	}
	if val := opts.RawGetString("pan"); val != lua.LNil {
		if num, ok := val.(lua.LNumber); ok {
			v.SetPan(float64(num))
		}
	}
	if val := opts.RawGetString("loop"); val != lua.LNil {
		v.SetLoop(lua.LVAsBool(val))
	}
}

func makeLoad(eng *Engine) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		format, forceFFmpeg := parseLoadOpts(L, 2)
		s, err := eng.LoadFile(path, format, forceFFmpeg)
		if err != nil {
			return pushErr(L, err)
		}
		L.Push(wrapSound(L, s))
		return 1
	}
}

func makeLoadBytes(eng *Engine) lua.LGFunction {
	return func(L *lua.LState) int {
		data, ok := buffer.AsBytes(L.CheckAny(1))
		if !ok {
			L.ArgError(1, "string or buffer expected")
		}
		format, forceFFmpeg := parseLoadOpts(L, 2)
		s, err := eng.LoadBytes(data, format, forceFFmpeg)
		if err != nil {
			return pushErr(L, err)
		}
		L.Push(wrapSound(L, s))
		return 1
	}
}

func makeStream(eng *Engine) lua.LGFunction {
	return func(L *lua.LState) int {
		path := L.CheckString(1)
		format, forceFFmpeg := parseLoadOpts(L, 2)
		var opts *lua.LTable
		if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
			opts = L.CheckTable(2)
		}
		v, err := eng.OpenStream(path, format, forceFFmpeg)
		if err != nil {
			return pushErr(L, err)
		}
		applyVoiceOpts(v, opts)
		if opts != nil && lua.LVAsBool(opts.RawGetString("autoplay")) {
			if err := v.Play(); err != nil {
				v.Close()
				return pushErr(L, err)
			}
		}
		L.Push(wrapVoice(L, v))
		return 1
	}
}

func audioFromPCM(L *lua.LState) int {
	raw, ok := buffer.AsBytes(L.CheckAny(1))
	if !ok {
		L.ArgError(1, "string or buffer expected")
	}
	sampleRate := L.CheckInt(2)
	channels := L.OptInt(3, Channels)
	if sampleRate <= 0 {
		L.ArgError(2, "sample_rate must be positive")
	}
	if channels <= 0 {
		L.ArgError(3, "channels must be positive")
	}
	frameBytes := channels * 2
	aligned := (len(raw) / frameBytes) * frameBytes
	srcSamples := pcmBytesToInt16(raw[:aligned])
	norm := resampleInterleavedToStereo44100(srcSamples, sampleRate, channels)
	L.Push(wrapSound(L, &Sound{samples: norm, format: "pcm"}))
	return 1
}

func audioTone(L *lua.LState) int {
	freq := float64(L.CheckNumber(1))
	durationMs := float64(L.CheckNumber(2))
	wave := "sine"
	volume := 0.5
	if L.GetTop() >= 3 && L.Get(3) != lua.LNil {
		opts := L.CheckTable(3)
		if w := opts.RawGetString("wave"); w != lua.LNil {
			wave = w.String()
		}
		if v := opts.RawGetString("volume"); v != lua.LNil {
			if num, ok := v.(lua.LNumber); ok {
				volume = float64(num)
			}
		}
	}
	samples := generateTone(freq, durationMs, wave, volume)
	L.Push(wrapSound(L, &Sound{samples: samples, format: "tone"}))
	return 1
}

func makePlay(eng *Engine) lua.LGFunction {
	return func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		var opts *lua.LTable
		if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
			opts = L.CheckTable(2)
		}

		switch obj := ud.Value.(type) {
		case *Sound:
			v := eng.NewSoundVoice(obj)
			applyVoiceOpts(v, opts)
			if err := v.Play(); err != nil {
				return pushErr(L, err)
			}
			L.Push(wrapVoice(L, v))
			return 1
		case *Voice:
			applyVoiceOpts(obj, opts)
			if err := obj.Play(); err != nil {
				return pushErr(L, err)
			}
			L.Push(ud)
			return 1
		default:
			L.ArgError(1, "audio sound or voice expected")
			return 0
		}
	}
}

func registerSoundMT(L *lua.LState, eng *Engine) {
	mt := L.NewTypeMetatable(soundTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		s := checkSound(L, 1)
		L.Push(lua.LString(fmt.Sprintf("audio.sound (%s, %.3fs)", s.format, s.Duration())))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"play": func(L *lua.LState) int {
			s := checkSound(L, 1)
			v := eng.NewSoundVoice(s)
			if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
				applyVoiceOpts(v, L.CheckTable(2))
			}
			if err := v.Play(); err != nil {
				return pushErr(L, err)
			}
			L.Push(wrapVoice(L, v))
			return 1
		},
		"duration": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkSound(L, 1).Duration()))
			return 1
		},
		"sample_rate": func(L *lua.LState) int {
			L.Push(lua.LNumber(SampleRate))
			return 1
		},
		"channels": func(L *lua.LState) int {
			L.Push(lua.LNumber(Channels))
			return 1
		},
		"samples": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkSound(L, 1).FrameCount()))
			return 1
		},
		"format": func(L *lua.LState) int {
			L.Push(lua.LString(checkSound(L, 1).Format()))
			return 1
		},
		"to_pcm": func(L *lua.LState) int {
			L.Push(lua.LString(string(checkSound(L, 1).PCMBytes())))
			return 1
		},
	})
	mt.RawSetString("__index", index)
}

func registerVoiceMT(L *lua.LState) {
	mt := L.NewTypeMetatable(voiceTypeName)
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		v := checkVoice(L, 1)
		L.Push(lua.LString(fmt.Sprintf("audio.voice (%s, %s)", v.format, v.Status())))
		return 1
	}))

	index := L.NewTable()
	L.SetFuncs(index, map[string]lua.LGFunction{
		"play": func(L *lua.LState) int {
			if err := checkVoice(L, 1).Play(); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
		"pause": func(L *lua.LState) int {
			checkVoice(L, 1).Pause()
			return 0
		},
		"resume": func(L *lua.LState) int {
			if err := checkVoice(L, 1).Resume(); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
		"stop": func(L *lua.LState) int {
			checkVoice(L, 1).Stop()
			return 0
		},
		"close": func(L *lua.LState) int {
			checkVoice(L, 1).Close()
			return 0
		},
		"is_playing": func(L *lua.LState) int {
			L.Push(lua.LBool(checkVoice(L, 1).IsPlaying()))
			return 1
		},
		"is_paused": func(L *lua.LState) int {
			L.Push(lua.LBool(checkVoice(L, 1).IsPaused()))
			return 1
		},
		"volume": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkVoice(L, 1).Volume()))
			return 1
		},
		"set_volume": func(L *lua.LState) int {
			checkVoice(L, 1).SetVolume(float64(L.CheckNumber(2)))
			return 0
		},
		"pan": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkVoice(L, 1).Pan()))
			return 1
		},
		"set_pan": func(L *lua.LState) int {
			checkVoice(L, 1).SetPan(float64(L.CheckNumber(2)))
			return 0
		},
		"loop": func(L *lua.LState) int {
			L.Push(lua.LBool(checkVoice(L, 1).Loop()))
			return 1
		},
		"set_loop": func(L *lua.LState) int {
			checkVoice(L, 1).SetLoop(L.CheckBool(2))
			return 0
		},
		"position": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkVoice(L, 1).Position()))
			return 1
		},
		"duration": func(L *lua.LState) int {
			d, ok := checkVoice(L, 1).Duration()
			if !ok {
				L.Push(lua.LNil)
				return 1
			}
			L.Push(lua.LNumber(d))
			return 1
		},
		"seek": func(L *lua.LState) int {
			if err := checkVoice(L, 1).Seek(float64(L.CheckNumber(2))); err != nil {
				return pushErr(L, err)
			}
			L.Push(lua.LTrue)
			return 1
		},
	})
	mt.RawSetString("__index", index)
}
