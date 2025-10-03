package midi

import (
	"fmt"
	"path/filepath"

	smf "gitlab.com/gomidi/midi/v2/smf"
)

// ---------- JSON shapes you control (clean summary) ----------

type NoteJSON struct {
	Channel       uint8  `json:"channel"`
	Key           uint8  `json:"key"`
	Name          string `json:"name"`
	Velocity      uint8  `json:"velocity"`
	StartTick     uint64 `json:"start_tick"`
	EndTick       uint64 `json:"end_tick"`
	DurationTicks uint64 `json:"duration_ticks"`
}

type TrackJSON struct {
	Index       int        `json:"index"`
	Name        string     `json:"name,omitempty"`
	ChannelProg *uint8     `json:"program,omitempty"`
	ProgramName string     `json:"program_name,omitempty"`
	Notes       []NoteJSON `json:"notes"`
}

type FileJSON struct {
	Path   string      `json:"path"`
	Format int         `json:"format"`
	PPQ    int         `json:"ppq"`
	Tracks []TrackJSON `json:"tracks"`
}

// ---------- Helpers ----------

var pitchClass = [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// MIDI note number → name (C4 = 60 using MIDI standard; octave = (n/12)-1)
func midiKeyName(k uint8) string {
	pc := pitchClass[int(k)%12]
	oct := int(k)/12 - 1
	return fmt.Sprintf("%s%d", pc, oct)
}

// ---------- Core: read & summarize ----------

func ReadMIDIToJSON(path string) (FileJSON, error) {
	m, err := smf.ReadFile(path)
	if err != nil {
		return FileJSON{}, fmt.Errorf("read midi: %w", err)
	}

	// PPQ (ticks per quarter) – only when MetricTicks is used (most SMFs)
	ppq := 0
	if mt, ok := m.TimeFormat.(smf.MetricTicks); ok {
		ppq = int(mt.Resolution())
	}

	out := FileJSON{
		Path:   filepath.Base(path),
		Format: int(m.Format()),
		PPQ:    ppq,
	}

	for ti, track := range m.Tracks {
		var (
			absTicks     uint64
			trackName    string
			ch, program  uint8
			progSet      bool
			notes        []NoteJSON
			activeStarts = make(map[[2]uint8]struct { // (channel,key) → start info
				start uint64
				vel   uint8
			})
		)

		for _, ev := range track {
			absTicks += uint64(ev.Delta)
			msg := ev.Message

			// Capture human-friendly metadata where available
			switch {
			case msg.GetMetaTrackName(&trackName):
				continue
			case msg.GetMetaInstrument(&trackName):
				continue
			case msg.GetProgramChange(&ch, &program):
				progSet = true
				continue
			}

			// Notes: handle NoteOn/NoteOff (and NoteOn with velocity 0 as NoteOff)
			var key, vel uint8
			switch {
			case msg.GetNoteOn(&ch, &key, &vel):
				if vel == 0 {
					// Treat as NoteOff
					k := [2]uint8{ch, key}
					if st, ok := activeStarts[k]; ok {
						notes = append(notes, NoteJSON{
							Channel:       ch,
							Key:           key,
							Name:          midiKeyName(key),
							Velocity:      st.vel,
							StartTick:     st.start,
							EndTick:       absTicks,
							DurationTicks: absTicks - st.start,
						})
						delete(activeStarts, k)
					}
				} else {
					// Start a note
					activeStarts[[2]uint8{ch, key}] = struct {
						start uint64
						vel   uint8
					}{start: absTicks, vel: vel}
				}

			case msg.GetNoteOff(&ch, &key, &vel):
				k := [2]uint8{ch, key}
				if st, ok := activeStarts[k]; ok {
					notes = append(notes, NoteJSON{
						Channel:       ch,
						Key:           key,
						Name:          midiKeyName(key),
						Velocity:      st.vel,
						StartTick:     st.start,
						EndTick:       absTicks,
						DurationTicks: absTicks - st.start,
					})
					delete(activeStarts, k)
				}
			}
		}

		// (Optional) if any notes are still "open", you could close them at last tick, but
		// in well-formed files the NoteOff/NoteOn(vel=0) should arrive.

		var progPtr *uint8
		var progName string
		if progSet {
			progPtr = &program
			// If you want GM names, you can define your own small map here,
			// or rely on your synth. Leaving as empty string by default.
			progName = ""
		}

		out.Tracks = append(out.Tracks, TrackJSON{
			Index:       ti,
			Name:        trackName,
			ChannelProg: progPtr,
			ProgramName: progName,
			Notes:       notes,
		})
	}

	return out, nil
}
