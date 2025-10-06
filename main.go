package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"pitch/midi"
	"pitch/types"
	"sort"
	"strconv"
	"strings"
)

func BuildAudioTrackFromMIDI(notes []types.NoteJSON, bpm float64, limit int, outputDir string) (string, error) {
	var args []string
	var filters []string
	var amixInputs []string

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
		return "", fmt.Errorf("failed to build audio command: %v", err)
	}

	fmt.Println(string(output))
	return outputDir, nil
}

func BuildVideoTrackFromMIDI(notes []types.NoteJSON, bpm float64, limit int, outputDir string) (string, error) {
	// Apply limit
	if limit < 1 || limit > len(notes) {
		limit = len(notes)
	}

	fps := 30.0
	frameDuration := 1.0 / fps

	// Build timeline clips with frame-accurate timing
	var clips []types.TimelineClip
	hasInitialRest := notes[0].StartTick > 0

	// If there's an initial rest, add a freeze frame clip
	if hasInitialRest {
		restDuration := ticksToSeconds(notes[0].StartTick, bpm)
		clips = append(clips, types.TimelineClip{
			StartSec: 0,
			EndSec:   restDuration,
			Source:   "temp/pingpong/" + notes[0].Name + ".mp4", // Will use first frame
		})
		fmt.Printf("Initial rest: freeze frame for %.6fs\n", restDuration)
	}

	for i := 0; i < limit; i++ {
		startSec := ticksToSeconds(notes[i].StartTick, bpm)

		// Extend clip to the start of the next note (or use actual end for last note)
		var endSec float64
		if i < limit-1 {
			// Hold this clip until the next note starts
			endSec = ticksToSeconds(notes[i+1].StartTick, bpm)
		} else {
			// Last note: use its actual end time
			endSec = ticksToSeconds(notes[i].EndTick, bpm)
		}

		clips = append(clips, types.TimelineClip{
			StartSec: startSec,
			EndSec:   endSec,
			Source:   "temp/pingpong/" + notes[i].Name + ".mp4",
		})
	}

	// Build ffmpeg command with frame-accurate timing
	var args []string
	var filterParts []string
	var concatInputs []string
	offBy := 0.0
	for i, clip := range clips {
		// Use stream_loop to allow extending clips beyond their natural length
		args = append(args, "-stream_loop", "-1", "-i", clip.Source)

		// Calculate frame-accurate timing
		startFrame := clip.StartSec / frameDuration
		endFrame := clip.EndSec / frameDuration
		frameCount := endFrame - startFrame

		actualFrameCount := math.Round(frameCount)

		// Keep track of the error and add periodic corrections to stay synced
		offBy += (actualFrameCount - frameCount)
		if offBy > frameDuration {
			actualFrameCount -= 1
			offBy -= 1
		}
		if offBy < -frameDuration {
			actualFrameCount += 1
			offBy += 1
		}
		actualDuration := (actualFrameCount * frameDuration)

		// For the initial rest freeze frame
		var filter string
		if i == 0 && hasInitialRest {
			filter = fmt.Sprintf("[%d:v]trim=0:0.001,setpts=PTS-STARTPTS,loop=loop=-1:size=1,trim=0:%.6f,setpts=PTS-STARTPTS[v%d]",
				i, actualDuration, i)
			fmt.Printf("Clip %d: FREEZE FRAME from %.6fs to %.6fs (actual: %.6fs)\n",
				i, clip.StartSec, clip.EndSec, actualDuration)
		} else {
			// Regular clip: trim to frame-accurate duration
			filter = fmt.Sprintf("[%d:v]trim=0:%.6f,setpts=PTS-STARTPTS[v%d]", i, actualDuration, i)
			noteIdx := i
			if hasInitialRest {
				noteIdx = i - 1
			}
			fmt.Printf("Clip %d: %s from %.6fs to %.6fs (actual: %.6fs)\n",
				i, notes[noteIdx].Name, clip.StartSec, clip.EndSec, actualDuration)
		}

		filterParts = append(filterParts, filter)
		concatInputs = append(concatInputs, fmt.Sprintf("[v%d]", i))
	}
	fmt.Printf("Total off by: %.6fs\n", offBy)

	// Build complete filter_complex with frame-accurate concat
	filterComplex := strings.Join(filterParts, "; ")
	filterComplex += "; " + strings.Join(concatInputs, "") + fmt.Sprintf("concat=n=%d:v=1:a=0,settb=1/%d[v]", len(clips), int(fps))

	args = append(args,
		"-filter_complex", filterComplex,
		"-map", "[v]",
		"-an",
		"-c:v", "libx264",
		"-pix_fmt", "yuv420p",
		"-r", fmt.Sprintf("%.0f", fps),
		"-threads", "1",
		outputDir,
	)

	cmd := exec.Command("ffmpeg", args...)

	log.Println(cmd)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to build video command: %v\n%s", err, string(output))
	}

	fmt.Println(string(output))
	fmt.Printf("Total off by: %.6fs\n", offBy)
	fmt.Printf("Total off by: %.6fs\n", offBy)
	fmt.Printf("Total off by: %.6fs\n", offBy)
	return outputDir, nil
}

func BuildTrackFromMIDI(notes []types.NoteJSON, bpm float64, limit int, outputPath string) (string, error) {
	// Create temporary directory for intermediate files
	tempDir := "temp/build"
	os.MkdirAll(tempDir, 0755)

	audioTempPath := tempDir + "/audio_temp.mp4"
	videoTempPath := tempDir + "/video_temp.mp4"

	fmt.Println("Building audio track...")
	_, err := BuildAudioTrackFromMIDI(notes, bpm, limit, audioTempPath)
	if err != nil {
		return "", fmt.Errorf("failed to build audio track: %v", err)
	}

	fmt.Println("Building video track...")
	_, err = BuildVideoTrackFromMIDI(notes, bpm, limit, videoTempPath)
	if err != nil {
		return "", fmt.Errorf("failed to build video track: %v", err)
	}

	fmt.Println("Combining audio and video...")
	// Combine audio and video into final output
	cmd := exec.Command("ffmpeg",
		"-i", videoTempPath,
		"-i", audioTempPath,
		"-c:v", "copy",
		"-c:a", "copy",
		"-map", "0:v:0",
		"-map", "1:a:0",
		outputPath,
	)

	// log.Println(cmd)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to combine audio and video: %v\n%s", err, string(output))
	}

	// fmt.Println(string(output))

	// Clean up temporary files
	os.Remove(audioTempPath)
	os.Remove(videoTempPath)

	fmt.Println("Track built successfully at", outputPath)
	return outputPath, nil
}

func SequenceMIDITrack(inputMidiPath string, trackIndex int) {
	strippedPath := strings.Split(inputMidiPath, ".")[0]
	strippedPath = strings.Split(strippedPath, "/")[1]

	BPM := 50.0
	fj, err := midi.ReadMIDIToJSON(inputMidiPath)
	if err != nil {
		log.Fatal(err)
	}

	notes := fj.Tracks[trackIndex].Notes

	sort.Slice(notes, func(i int, j int) bool {
		return notes[i].StartTick < notes[j].StartTick
	}) //They're probably already sorted but whatever

	os.MkdirAll("output/"+strippedPath, 0755)

	outputPath := "output/" + strippedPath + "/track" + strconv.Itoa(trackIndex) + ".mp4"

	_, err = BuildTrackFromMIDI(notes, BPM, 0, outputPath)
	if err != nil {
		log.Fatal(err)
	}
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

	SequenceMIDITrack("inputs/bach-liszt-prelud.mid", 1)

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
