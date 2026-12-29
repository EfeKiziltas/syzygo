package export_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Syzygy v2.1.0 loaded each pattern and wrote the WAV and MIDI through
// WavFile and MidiFile. Hash the complete files in that order. Keep the
// fixtures reproducible without checking recordings into the repository.
func TestListeningSet(t *testing.T) {
	if testing.Short() {
		t.Skip("full kit and grooves at 48 kHz")
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	var dir string
	if root := os.Getenv("SYZYGO_LISTEN_DIR"); root != "" {
		dir, err = os.MkdirTemp(root, "syzygo-listening-")
		if err != nil {
			t.Fatal(err)
		}
		t.Log("Listening files in", dir)
	}
	for _, tc := range []struct {
		family instrument.Family
		want   string
	}{
		{instrument.Kick, "3bd683ac518addcb095a5fe603f8d56c4ca00e99c65d4724f065863d0991a5f8"},
		{instrument.Snare, "0b8fef935299537d850ba5214ca259444b98a5c64af070caaea29511f8cc76e8"},
		{instrument.HiHat, "aedfa614433cfeeecd39b7029a3adee32f0f4994d543b8585717c4e085e2b69d"},
		{instrument.Ride, "767c46592f100c7d771289c92ff16cfdc2890a2d0b1d5ec79b42696c0d52974c"},
		{instrument.Cowbell, "ffa8895a13e5adef3948fbee1a1abfae01f0b5bb5ad77cfa305d94567ae721c4"},
		{instrument.Tom, "4d1e30445c2eeb480715742a2939a2af68c2885051d904ad426ede647a23731d"},
		{"grooves", "6470fdfdaa5784272008076b1323c5e1c92d019a0e50fcb05b485a694350a505"},
	} {
		t.Run(string(tc.family), func(t *testing.T) {
			lib := app.NewLibrary(audio.Rate)
			hash := sha256.New()
			var wav, mid bytes.Buffer
			for i, p := range listeningPatterns(kit, tc.family) {
				wav.Reset()
				mid.Reset()
				plan := lib.Prepare(p, app.DefaultPractice())
				if _, err := export.WAV(&wav, plan, p.ExportSpan()); err != nil {
					t.Fatal(err)
				}
				if err := export.MIDI(&mid, p); err != nil {
					t.Fatal(err)
				}
				hash.Write(wav.Bytes())
				hash.Write(mid.Bytes())
				if dir != "" {
					base := filepath.Join(dir, fmt.Sprintf("%s-%02d-%dbpm", tc.family, i+1, p.BPM))
					if _, err := app.WriteFile(base+".json", p, kit); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(base+".wav", wav.Bytes(), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(base+".mid", mid.Bytes(), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if got := fmt.Sprintf("%x", hash.Sum(nil)); got != tc.want {
				t.Errorf("kit or export differs from the reference, got %s", got)
			}
		})
	}
}

// TestLiveLoops crosses the first repeat without stopping, exporting or
// rounding the length of one cycle. The reference mixer rendered blocks
// of 256 frames in filename order, with a new transport for each pattern.
func TestLiveLoops(t *testing.T) {
	if testing.Short() {
		t.Skip("two cycles of the full listening set")
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	var patterns []document.Pattern
	for _, family := range []instrument.Family{
		instrument.Cowbell, "grooves", instrument.HiHat, instrument.Kick,
		instrument.Ride, instrument.Snare, instrument.Tom,
	} {
		patterns = append(patterns, listeningPatterns(kit, family)...)
	}
	for _, tc := range []struct {
		rate int
		want string
	}{
		{44100, "0b0fd49eb2cc88b2e8f28381e65455299486690c7ccd69b72cf1a7f685874e1c"},
		{48000, "0d0d09ef9540a479842f874985fa05b7d27caa1f586e22a9f5bd2f94a0ed082c"},
		{88200, "2720654b0be558944802d9613d219f85ec22d4a6b209779565535b92c9ac10d5"},
		{96000, "ab6a75029abad8436cd43da499f46e08298881652306cc397053e2155b527058"},
		{176400, "8667e58a4b18be5828ee165da361459ec3941d3557babe724aa03b77b93abb8b"},
		{192000, "c76bec61c0c3d51a7b0b293b91b8f0afe3ba43c6270f128e9e831ab2a56c2e2c"},
	} {
		if tc.rate > 48000 && os.Getenv("SYZYGO_ALL_RATES") != "1" {
			continue
		}
		t.Run(fmt.Sprint(tc.rate), func(t *testing.T) {
			lib := app.NewLibrary(tc.rate)
			hash := sha256.New()
			sizes := [...]int{1, 127, 256, 511, 997}
			var out [997]float32
			var buf [4 * len(out)]byte
			for i, pattern := range patterns {
				cycle, ok := pattern.Cycle()
				if !ok {
					t.Fatalf("pattern %d has no common cycle", i+1)
				}
				var p player.Player
				if err := p.Configure(tc.rate); err != nil {
					t.Fatal(err)
				}
				p.Play(lib.Prepare(pattern, app.DefaultPractice()))
				frames := music.Beats(2*cycle.Num, cycle.Den).Frames(pattern.BPM, tc.rate)
				for j, left := 0, int(frames); left > 0; j++ {
					n := min(left, sizes[j%len(sizes)])
					p.RenderChannels(out[:n], 1)
					for k, x := range out[:n] {
						binary.LittleEndian.PutUint32(buf[4*k:], math.Float32bits(x))
					}
					hash.Write(buf[:4*n])
					left -= n
				}
			}
			if got := fmt.Sprintf("%x", hash.Sum(nil)); got != tc.want {
				t.Errorf("live loops differ from Syzygy v2.1.0, got %s", got)
			}
		})
	}
}

func listeningPatterns(kit instrument.Kit, family instrument.Family) []document.Pattern {
	full := document.Strip{Volume: 100}
	pattern := func(bpm int, grid music.Grid, tracks ...document.Track) document.Pattern {
		for i := range tracks {
			tracks[i].ID = document.ID(i + 1)
			tracks[i].Grid = grid
		}
		return document.Pattern{Master: full, BPM: bpm, Tracks: tracks}
	}
	part := func(f instrument.Family, slot int, cell music.Cell, volume int) document.Track {
		return document.Track{Sound: kit[f][slot], Cell: cell, Strip: document.Strip{Volume: volume}}
	}
	var out []document.Pattern
	if family != "grooves" {
		for i := range kit[family] {
			roll := part(family, i, "ggggxxxxXXXX", 100)
			out = append(out, pattern(100, music.Sixteenth, part(family, i, "X", 100)),
				pattern(140, music.Sixteenth, roll), pattern(164, music.Eighth, roll))
		}
		return out
	}
	out = append(out, document.Starter(kit), pattern(100, music.Sixteenth, part(instrument.Kick, 0, "X...", 100),
		part(instrument.HiHat, 9, "X..", 100), part(instrument.Ride, 3, "X.xx.", 100)))
	for _, bpm := range []int{140, 164} {
		grid := music.Sixteenth
		if bpm == 164 {
			grid = music.Eighth
		}
		out = append(out,
			pattern(bpm, grid, part(instrument.HiHat, 2, "X...x...X...x...", 85),
				part(instrument.HiHat, 9, "..x...X..x.....X", 100),
				part(instrument.HiHat, 1, ".g...g.....x..g.", 80)),
			pattern(bpm, grid, part(instrument.Kick, 1, "X..g..x.X...x..g", 91),
				part(instrument.Snare, 0, "..g.X..g..gxX.g.", 90),
				part(instrument.HiHat, 2, "..x...X...x...X.", 83),
				part(instrument.HiHat, 9, "X..gX..xX..gX..x", 84),
				part(instrument.Ride, 3, "X.x.XgxxX.x.Xgxx", 72)))
	}
	return out
}
