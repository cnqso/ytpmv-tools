package main

import (
	"fmt"
	"log"
	"os/exec"
	"pitch/midi"
	"sort"
	"strings"
)

// We need to handle audio and video seperately!
// Video should be dead simple concatenation
// Audio we can get fancy
//
// ffmpeg -i ../temp/pingpong/A1.mp4 -frames:v 1 firstframe.png

//	ffmpeg \
//	  -i ../temp/pingpong/A3.mp4 \
//	  -i ../temp/pingpong/C3.mp4 \
//	  -loop 1 -t 3 -i firstframe.png \
//	  -filter_complex "
//	    [0:v]setpts=PTS-STARTPTS[v0];
//	    [1:v]trim=0:4,setpts=PTS-STARTPTS[v1];
//	    [2:v]fps=30,setpts=PTS-STARTPTS[v2];
//	    [v0][v1][v2]concat=n=3:v=1:a=0[v]
//	  " \
//	  -map "[v]" -an \
//	  -c:v libx264 -pix_fmt yuv420p -r 30 output.mp4
//
//	type NoteJSON struct {
//		Channel       uint8  `json:"channel"`
//		Key           uint8  `json:"key"`
//		Name          string `json:"name"`
//		Velocity      uint8  `json:"velocity"`
//		StartTick     uint64 `json:"start_tick"`
//		EndTick       uint64 `json:"end_tick"`
//		DurationTicks uint64 `json:"duration_ticks"`
//	}
func BuildAudioTrackFromMIDI(notes []midi.NoteJSON, bpm float64, limit int) (string, error) {
	var args []string
	var filters []string
	var amixInputs []string
	outputDir := "outputAudio.mp4"

	// Determine total duration to build our base
	var totalSeconds float64
	if limit < 1 {
		limit = len(notes)
	}
	for i, n := range notes {
		if i >= limit {
			break
		}
		endSec := ticksToSeconds(n.EndTick, bpm)
		if endSec > totalSeconds {
			totalSeconds = endSec
		}
	}
	// Silent audio track to overlay on top of
	args = append(args, "-f", "lavfi", "-t", fmt.Sprintf("%.3f", totalSeconds), "-i", "anullsrc=r=44100:cl=stereo")
	amixInputs = append(amixInputs, "[0:a]")

	for i, n := range notes {
		if i >= limit {
			break
		}
		inputIndex := i + 1
		args = append(args, "-stream_loop", "-1", "-i", fmt.Sprintf("temp/pingpong/%s.mp4", n.Name))

		startSec := ticksToSeconds(n.StartTick, bpm)
		durationSec := ticksToSeconds(n.DurationTicks, bpm)

		filter := fmt.Sprintf(
			"[%d:a]atrim=0:%.3f,asetpts=PTS-STARTPTS,adelay=%.0f|%.0f[a%d]",
			inputIndex,
			durationSec,
			startSec*1000,
			startSec*1000,
			inputIndex,
		)
		filters = append(filters, filter)
		amixInputs = append(amixInputs, fmt.Sprintf("[a%d]", inputIndex))
	}

	filterComplex := fmt.Sprintf("%s; %s amix=inputs=%d:normalize=0[outa]",
		strings.Join(filters, "; "),
		strings.Join(amixInputs, ""),
		len(amixInputs),
	)

	args = append(args,
		"-filter_complex", filterComplex,
		"-map", "[outa]",
		"-c:a", "aac",
		outputDir,
	)

	cmd := exec.Command("ffmpeg", args...)

	log.Println(cmd)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("Failed to build audio command: %v", err)
	}

	fmt.Println(string(output))
	return outputDir, nil
}

func SequenceMIDITrack(inputMidiPath string, trackIndex int) {

	BPM := 90.0
	fj, err := midi.ReadMIDIToJSON(inputMidiPath)
	if err != nil {
		log.Fatal(err)
	}

	notes := fj.Tracks[trackIndex].Notes

	sort.Slice(notes, func(i int, j int) bool {
		return notes[i].StartTick < notes[j].StartTick
	}) //They're probably already sorted but whatever

	outputDir, err := BuildAudioTrackFromMIDI(notes, BPM, 150)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Audio track built at", outputDir)

	return

	type VideoClip struct {
		StartTick     uint64 `json:"start_tick"`
		EndTick       uint64 `json:"end_tick"`
		Source        string `json:"source"`
		DurationTicks uint64 `json:"duration_ticks"`
	}
	// TODO: check if we need a +1 padding around all tick differentials
	// WELCOME TO THE SWAMP OF OFF-BY-ONE ERRORS
	// Ultimately, since ticks are shorter than frames, this is providing a great deal of uneccesary overhead.
	sequence := []VideoClip{}
	if notes[0].StartTick > 0 {
		sequence = append(sequence, VideoClip{StartTick: 0, EndTick: notes[0].StartTick - 1, Source: "firstframe.png", DurationTicks: notes[0].StartTick - 1})
	}

	// Jesus
	for i, _ := range notes {
		// fmt.Printf("%s starts at %d\n", notes[i].Name, notes[i].StartTick)
		if i > len(notes)-2 {
			sequence = append(sequence, VideoClip{StartTick: notes[i].StartTick, EndTick: notes[i].EndTick, Source: notes[i].Name + ".mp4", DurationTicks: notes[i].EndTick - notes[i].StartTick})
			break
		}
		if int(notes[i+1].StartTick)-int(notes[i].EndTick) > 1 { // If the next note's start tick is more than 1 away
			sequence = append(sequence, VideoClip{StartTick: notes[i].StartTick, EndTick: notes[i].EndTick, Source: notes[i].Name + ".mp4", DurationTicks: notes[i].EndTick - notes[i].StartTick})
			sequence = append(sequence, VideoClip{StartTick: notes[i].EndTick + 1, EndTick: notes[i+1].StartTick - 1, Source: "firstframe.png", DurationTicks: notes[i+1].StartTick - notes[i].EndTick - 2})
		} else if int(notes[i+1].StartTick)-int(notes[i].EndTick) < 0 { // If the next note overlaps with this one, cut our note short
			sequence = append(sequence, VideoClip{StartTick: notes[i].StartTick, EndTick: notes[i+1].StartTick - 1, Source: notes[i].Name + ".mp4", DurationTicks: notes[i+1].StartTick - notes[i].StartTick - 1})
		} else {
			sequence = append(sequence, VideoClip{StartTick: notes[i].StartTick, EndTick: notes[i].EndTick, Source: notes[i].Name + ".mp4", DurationTicks: notes[i].EndTick - notes[i].StartTick})
		}
	}

	command := "ffmpeg"
	filter_complex := "-filter_complex \""
	filter_complex_ext := ""
	for i, _ := range sequence {
		if i > 100 {
			break
		}
		fmt.Println(sequence[i])
		if sequence[i].Source == "firstframe.png" {
			command = fmt.Sprintf("%s -loop 1 -t %.2f -i temp/pingpong/firstframe.png", command, ticksToSeconds(sequence[i].DurationTicks, BPM))
			filter_complex = fmt.Sprintf("%s [%d:v]fps=30,setpts=PTS-STARTPTS[v%d];", filter_complex, i, i)
		} else {
			command = fmt.Sprintf("%s -i %s", command, "temp/pingpong/"+sequence[i].Source)
			filter_complex = fmt.Sprintf("%s [%d:v]trim=0:%.2f,setpts=PTS-STARTPTS[v%d];", filter_complex, i, ticksToSeconds(sequence[i].DurationTicks, BPM), i)
		}
		filter_complex_ext = fmt.Sprintf("%s[v%d]", filter_complex_ext, i)
	}
	command = fmt.Sprintf("%s %s %sconcat=n=%d:v=1:a=0[v] \" -map \"[v]\" -an -c:v libx264 -pix_fmt yuv420p -r 30 testink.mp4", command, filter_complex, filter_complex_ext, 101)

	fmt.Println(command)
}

func ticksToSeconds(ticks uint64, bpm float64) float64 {
	// Convert ticks to seconds based on BPM
	// Assuming 960 ticks per quarter note (common MIDI resolution)
	ticksPerQuarterNote := 960.0
	secondsPerQuarterNote := 60.0 / bpm
	return float64(ticks) * secondsPerQuarterNote / ticksPerQuarterNote
}

func getVideoDuration(filepath string) (float64, error) {
	cmd := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		filepath)

	output, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	var duration float64
	fmt.Sscanf(strings.TrimSpace(string(output)), "%f", &duration)
	return duration, nil
}

func main() {

	SequenceMIDITrack("inputs/desafinado.mid", 1)
	//ffmpeg -i input.mp4 -vf "scale=1920:1080,fps=60" -vframes 1 firstframe.png
	//ffmpeg -loop 1 -i firstframe.png -f lavfi -t 180 \
	// -i anullsrc=channel_layout=stereo:sample_rate=44100 \
	// -shortest -r 60 -s 1920x1080 \
	// -c:v libx264 -preset ultrafast -crf 18 -pix_fmt yuv420p \
	// -c:a aac -b:a 192k \
	// output.mp4
	// create file
	// outFile, err := os.Create("bach-liszt-prelud.json")
	// if err != nil {
	// 	log.Fatal(err)
	// }
	// defer outFile.Close()

	// // pretty-print JSON
	// enc := json.NewEncoder(outFile)
	// enc.SetIndent("", "  ")
	// if err := enc.Encode(fj); err != nil {
	// 	log.Fatal(err)
	// }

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
