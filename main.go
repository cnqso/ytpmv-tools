package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	smf "gitlab.com/gomidi/midi/v2/smf"
)

func trimVideo(inputPath string, outputPath string, startTime float32, endTime float32) error {
	if endTime-startTime <= 0 {
		return fmt.Errorf("Invalid duration")
	}

	cmd := exec.Command("ffmpeg",
		"-ss", fmt.Sprintf("%.2f", startTime),
		"-to", fmt.Sprintf("%.2f", endTime),
		"-i", inputPath,
		"-c", "copy",
		outputPath,
	)

	log.Println(cmd)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg error: %v\nOutput: %s", err, string(output))
	}

	return nil
}

func pingPong(inputPath string, outputPath string) error {
	// Temp reversed file
	reversedPath := strings.TrimSuffix(outputPath, filepath.Ext(outputPath)) + "_reversed.mp4"

	// Step 1: Reverse video + audio
	cmd1 := exec.Command("ffmpeg",
		"-i", inputPath,
		"-vf", "reverse",
		"-af", "areverse",
		reversedPath,
	)
	if output, err := cmd1.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg reverse error: %v\nOutput: %s", err, string(output))
	}

	// Step 2: Concatenate forward + reverse
	cmd2 := exec.Command("ffmpeg",
		"-i", inputPath,
		"-i", reversedPath,
		"-filter_complex", "[0:v][0:a][1:v][1:a]concat=n=2:v=1:a=1[outv][outa]",
		"-map", "[outv]",
		"-map", "[outa]",
		outputPath,
	)
	if output, err := cmd2.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg concat error: %v\nOutput: %s", err, string(output))
	}

	// Optionally clean up temp file
	_ = os.Remove(reversedPath)

	return nil
}

var noteToSemitone = map[string]int{
	"C": 0, "C#": 1, "Db": 1, "D": 2,
	"D#": 3, "Eb": 3, "E": 4, "F": 5,
	"F#": 6, "Gb": 6, "G": 7, "G#": 8,
	"Ab": 8, "A": 9, "A#": 10, "Bb": 10,
	"B": 11,
}

var allNotes = []string{"Ab", "A", "A#", "Bb", "B", "C", "C#", "Db", "D", "D#", "Eb", "E", "F", "F#", "Gb", "G", "G#"}

func parseNote(note string) (int, int, error) {

	i := len(note) - 1
	for i >= 0 && note[i] >= '0' && note[i] <= '9' {
		i--
	}
	letter := note[:i+1]
	octave := note[i+1:]

	val, ok := noteToSemitone[letter]
	if !ok {
		return 0, 0, fmt.Errorf("invalid note: %s", note)
	}

	var oct int
	_, err := fmt.Sscanf(octave, "%d", &oct)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid octave: %s", note)
	}
	return val, oct, nil
}

func noteToMultiplier(inputTone string, outputTone string, base string) (float64, error) {
	baseSemi, baseOct, err := parseNote(base)
	if err != nil {
		return 0, err
	}
	inSemi, inOct, err := parseNote(inputTone)
	if err != nil {
		return 0, err
	}
	outSemi, outOct, err := parseNote(outputTone)
	if err != nil {
		return 0, err
	}

	baseVal := baseOct*12 + baseSemi
	inVal := inOct*12 + inSemi
	outVal := outOct*12 + outSemi

	// difference in semitones between output and input
	diff := (outVal - baseVal) - (inVal - baseVal)
	return math.Pow(2.0, float64(diff)/12.0), nil
}

func videoToPitch(inputPath string, outputPath string, inputTone string, outputTone string) error {
	speedFactor, err := noteToMultiplier(inputTone, outputTone, "C4")
	if err != nil {
		return err
	}
	log.Printf("Applying speed factor: %.4f\n", speedFactor)
	return changeVideoSpeed(inputPath, outputPath, float32(speedFactor))
}

func changeVideoSpeed(inputPath string, outputPath string, speedFactor float32) error {
	if speedFactor <= 0 {
		return fmt.Errorf("invalid speedFactor: %.2f", speedFactor)
	}

	videoFilter := fmt.Sprintf("setpts=%f*PTS", 1.0/speedFactor)

	audioFilter := fmt.Sprintf("asetrate=44100*%f,aresample=44100", speedFactor)

	complexFilter := fmt.Sprintf("[0:v]%s[v];[0:a]%s[a]", videoFilter, audioFilter)

	cmd := exec.Command("ffmpeg",
		"-i", inputPath,
		"-filter_complex", complexFilter,
		"-map", "[v]",
		"-map", "[a]",
		"-preset", "veryfast",
		"-threads", "1", // otherwise ffmpeg will assign too many resources to the first few goroutines
		outputPath,
	)

	log.Println(cmd)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg error: %v\nOutput: %s", err, string(output))
	}
	return nil
}

func createNotemap(inputPath string, inputTone string, lowOctave int, highOctave int) error {

	notemapDir := strings.SplitN(inputPath, ".", 2)[0]
	err := os.MkdirAll(notemapDir, os.ModePerm)
	if err != nil {
		return fmt.Errorf("Could not create notemap directory:%s", err)
	}

	var notemapWG sync.WaitGroup
	for i := lowOctave; i < highOctave+1; i++ {
		for j := range allNotes {
			note := fmt.Sprintf("%s%d", allNotes[j], i)
			notemapWG.Go(func() { videoToPitch(inputPath, filepath.Join(notemapDir, note+".mp4"), inputTone, note) })
			// Parallelizing saves <2s because ffmpeg is so optimized
			// Fun to watch btop while this runs
		}
	}
	notemapWG.Wait()
	return nil
}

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

func main() {
	fj, err := ReadMIDIToJSON("midi/desafinado.mid")
	if err != nil {
		log.Fatal(err)
	}

	// create file
	outFile, err := os.Create("desafinado.json")
	if err != nil {
		log.Fatal(err)
	}
	defer outFile.Close()

	// pretty-print JSON
	enc := json.NewEncoder(outFile)
	enc.SetIndent("", "  ")
	if err := enc.Encode(fj); err != nil {
		log.Fatal(err)
	}

	fmt.Println("Wrote desafinado.json")

	// err := trimVideo("inputs/input.mp4", "temp/trimmed.mp4", 3, 4)
	// if err != nil {
	// 	log.Fatalf("Failed to trim video:%s", err)
	// }
	// err = pingPong("temp/trimmed.mp4", "temp/pingpong.mp4")
	// if err != nil {
	// 	log.Fatalf("Failed to pingpong video:%s", err)
	// }
	// err = createNotemap("temp/pingpong.mp4", "C4", 0, 7)
	// if err != nil {
	// 	log.Fatalf("Failed to make notemap:%s", err)
	// }
}
