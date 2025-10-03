package sequencing

import (
	"fmt"
	"os"
	"path/filepath"
	"pitch/pitch"
	"strings"
	"sync"
)

func CreateNotemap(inputPath string, inputTone string, lowOctave int, highOctave int) error {

	notemapDir := strings.SplitN(inputPath, ".", 2)[0]
	err := os.MkdirAll(notemapDir, os.ModePerm)
	if err != nil {
		return fmt.Errorf("Could not create notemap directory:%s", err)
	}

	var notemapWG sync.WaitGroup
	for i := lowOctave; i < highOctave+1; i++ {
		for j := range pitch.AllNotes {
			note := fmt.Sprintf("%s%d", pitch.AllNotes[j], i)
			notemapWG.Go(func() { pitch.VideoToPitch(inputPath, filepath.Join(notemapDir, note+".mp4"), inputTone, note) })
			// Parallelizing saves <2s because ffmpeg is so optimized
			// Fun to watch btop while this runs
		}
	}
	notemapWG.Wait()
	return nil
}
