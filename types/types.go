package types

type TimelineClip struct {
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
	Source   string  `json:"source"`
}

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
