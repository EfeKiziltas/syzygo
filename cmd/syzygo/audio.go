package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Match the three limbs, first kit preset per stroke and unity strips
// from Syzygy v2.1.0, crates/app/examples/smoke.rs.
func audioPattern(kit instrument.Kit) document.Pattern {
	unity := document.Strip{Volume: 100}
	return document.Pattern{BPM: 100, Master: unity, Tracks: []document.Track{
		{ID: 1, Sound: kit[instrument.Kick][0], Cell: "X...", Grid: music.Sixteenth, Strip: unity},
		{ID: 2, Sound: kit[instrument.HiHat][9], Cell: "X..", Grid: music.Sixteenth, Strip: unity},
		{ID: 3, Sound: kit[instrument.Ride][3], Cell: "X.xx.", Grid: music.Sixteenth, Strip: unity},
	}}
}

// Only --check-audio opens an audible output during a diagnostic.
// No saved pattern, recording, recovery copy or user setting is read.
func checkAudio(kit instrument.Kit) error {
	printBuild()
	p := player.NewMeasured()
	d, err := device.Open(p)
	if err != nil {
		return fmt.Errorf("open output: %w", err)
	}
	defer d.Close()
	plan := app.NewLibrary(p.Rate()).Prepare(audioPattern(kit), app.DefaultPractice())
	info := d.Info()
	fmt.Printf("%s · %s · channel count %d · %d Hz\n", info.Backend, info.Route, info.Channels, p.Rate())
	fmt.Println("Playing kick, pedal hi-hat and ride bell at 100 BPM for three seconds")
	start := time.Now()
	err = playCheck(os.Stdout, p, plan, info, func(dur time.Duration) (time.Duration, error) {
		time.Sleep(dur)
		return time.Since(start), d.Err()
	})
	return errors.Join(err, callbackReport(os.Stdout, d.Info()))
}

func callbackReport(w io.Writer, info device.Info) error {
	c := info.Callbacks
	if c.FirstSilent > 0 {
		fmt.Fprintf(w, "First silent render %s · including %s before mixing (%s before calling Go)\n",
			c.FirstSilent, c.FirstEntry, c.FirstNative)
	}
	if c.Buffers > 0 {
		fmt.Fprintf(w, "Timed %d playing callbacks · longest render %s · over one buffer period %d\n",
			c.Buffers, c.Longest, c.OverPeriod)
		fmt.Fprintf(w, "Longest wait before mixing %s · longest mix and report %s\n", c.LongestEntry, c.LongestMix)
		fmt.Fprintf(w, "First sample late at entry %d · late during render %d (%d before mixing)\n",
			c.LateAtEntry, c.LateDuringRender, c.LateBeforeMix)
	}
	for _, jump := range info.ClockJumps {
		fmt.Fprintf(w, "Sample clock moved by %+d frames after %d output frames, Play requested %t\n",
			jump.Delta, jump.AfterFrames, jump.Requested)
	}
	if c.LateDuringRender != 0 {
		return fmt.Errorf("output missed the presentation time during %d renders", c.LateDuringRender)
	}
	// Late arrivals already count as unavailable delay in playCheck.
	return nil
}

const outputLimit = 20 * time.Millisecond

// The device reports a delay to the end of the last submitted buffer.
// Separately show the buffer, device latency and safety offset used by
// the reference Mac backend. The two measurements can overlap.
func playCheck(w io.Writer, p *player.Player, plan *audio.Plan, info device.Info, wait func(time.Duration) (time.Duration, error)) error {
	if p.Requested() || p.State().Playing {
		return errors.New("expected a stopped output")
	}
	if info.Route == "Virtual" || info.Route == "Aggregate" {
		fmt.Fprintln(w, "This route can hide the final device delay. Repeat the check on a built-in or wired output.")
	}
	var hardware time.Duration
	if info.HasHardwareTiming {
		total := info.BufferFrames + info.LatencyFrames + info.SafetyFrames
		hardware = time.Duration(total) * time.Second / time.Duration(p.Rate())
		fmt.Fprintf(w, "Device buffer %d + latency %d + safety %d frames = %s\n", info.BufferFrames, info.LatencyFrames, info.SafetyFrames, hardware)
	}
	var beat float64
	var firstSilent int
	before := p.Timing().Underruns
	p.Play(plan)
	defer p.Stop()
	for i := range 6 {
		elapsed, err := wait(500 * time.Millisecond)
		if err != nil {
			return err
		}
		s := p.State()
		if !s.Playing || s.Plan != plan || s.Position.Beat <= beat {
			return fmt.Errorf("output stopped advancing at reading %d", i+1)
		}
		beat = s.Position.Beat
		delay := "unavailable"
		if s.Timing.Measured {
			delay = s.Timing.Latency().String()
		}
		// In this pattern the pedal alone sounds every 450 ms. A peak
		// from the first hit cannot account for a later half-second.
		level := "silent"
		if peak := p.TakePeak(); peak > 0 {
			level = fmt.Sprintf("%.1f dBFS", 20*math.Log10(float64(peak)))
		} else if firstSilent == 0 {
			firstSilent = i + 1
		}
		fmt.Fprintf(w, "%.2f s · %.3f beats · %d frames · peak %s · output delay %s · underruns %d\n",
			elapsed.Seconds(), beat, s.Timing.Frames, level, delay, s.Timing.Underruns)
		if math.Abs(beat-elapsed.Seconds()*float64(plan.BPM)/60) > .5 {
			return errors.New("output clock differs from elapsed time by over half a beat")
		}
	}
	p.Stop()
	if _, err := wait(300 * time.Millisecond); err != nil {
		return err
	}
	end := p.State()
	if end.Playing || end.Requested {
		return errors.New("output still playing 300 ms after Stop")
	}
	fmt.Fprintln(w, "Stopped")
	stats := p.Measurements()
	if stats.Buffers == 0 {
		return errors.New("no output buffers reported during playback")
	}
	if stats.Buffers == stats.Missing {
		fmt.Fprintf(w, "%d playback buffers · no measured output delay\n", stats.Buffers)
	} else {
		fmt.Fprintf(w, "%d playback buffers · longest reported output delay %s (limit %s)\n", stats.Buffers, stats.Longest, outputLimit)
	}
	var problems []error
	if !stats.Signal {
		problems = append(problems, errors.New("no signal seen at the output"))
	} else if firstSilent != 0 {
		problems = append(problems, fmt.Errorf("no signal at reading %d (silent throughout the interval)", firstSilent))
	}
	if end.Timing.Underruns != 0 {
		problems = append(problems, fmt.Errorf("output underrun count %d (%d before Play)", end.Timing.Underruns, before))
	}
	if stats.Missing > 0 {
		problems = append(problems, fmt.Errorf("output delay unavailable for %d of %d playback buffers", stats.Missing, stats.Buffers))
	}
	if info.Wireless {
		problems = append(problems, errors.New("use built-in speakers or a wired output for the 20 ms check"))
	} else if max(stats.Longest, hardware) > outputLimit {
		problems = append(problems, fmt.Errorf("reported delay exceeds the %s limit", outputLimit))
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	fmt.Fprintln(w, "Clock advanced and Stop worked.")
	return nil
}
