package export_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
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
