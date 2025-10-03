package transforms

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func TrimVideo(inputPath string, outputPath string, startTime float32, endTime float32) error {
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

func PingPong(inputPath string, outputPath string) error {
	// Creates a version of a video with ping-pong looping. On reaching the end, the video replays in reverse.
	// When played in sequence, the clip can "ping pong" seamlessly forever.
	reversedPath := strings.TrimSuffix(outputPath, filepath.Ext(outputPath)) + "_reversed.mp4"

	// Reverse video + audio
	cmd1 := exec.Command("ffmpeg",
		"-i", inputPath,
		"-vf", "reverse",
		"-af", "areverse",
		reversedPath,
	)
	if output, err := cmd1.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg reverse error: %v\nOutput: %s", err, string(output))
	}

	// Concatenate both clips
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

	_ = os.Remove(reversedPath)

	return nil
}

func ChangeVideoSpeed(inputPath string, outputPath string, speedFactor float32) error {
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
