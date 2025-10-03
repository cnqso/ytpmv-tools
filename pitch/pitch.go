package pitch

import (
	"fmt"
	"log"
	"math"
	"pitch/transforms"
)

var NoteToSemitone = map[string]int{
	"C": 0, "C#": 1, "Db": 1, "D": 2,
	"D#": 3, "Eb": 3, "E": 4, "F": 5,
	"F#": 6, "Gb": 6, "G": 7, "G#": 8,
	"Ab": 8, "A": 9, "A#": 10, "Bb": 10,
	"B": 11,
}

var AllNotes = []string{"Ab", "A", "A#", "Bb", "B", "C", "C#", "Db", "D", "D#", "Eb", "E", "F", "F#", "Gb", "G", "G#"}

func parseNote(note string) (int, int, error) {

	i := len(note) - 1
	for i >= 0 && note[i] >= '0' && note[i] <= '9' {
		i--
	}
	letter := note[:i+1]
	octave := note[i+1:]

	val, ok := NoteToSemitone[letter]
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

func VideoToPitch(inputPath string, outputPath string, inputTone string, outputTone string) error {
	speedFactor, err := noteToMultiplier(inputTone, outputTone, "C4")
	if err != nil {
		return err
	}
	log.Printf("Applying speed factor: %.4f\n", speedFactor)
	return transforms.ChangeVideoSpeed(inputPath, outputPath, float32(speedFactor))
}
