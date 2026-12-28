package music

// Practice is a personal metronome choice, separate from a written pattern.
type Practice struct {
	Enabled, WhilePlaying                 bool
	Sound, Volume, BeatsPerBar, CountBars int
}

func DefaultPractice() Practice {
	return Practice{WhilePlaying: true, Volume: 80, BeatsPerBar: 4, CountBars: 1}
}
