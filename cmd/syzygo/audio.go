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
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Only --check-audio opens an audible output during a diagnostic.
// No saved pattern, recording, recovery copy or user setting is read.
func checkAudio(kit instrument.Kit) error {
	printBuild()
	p := player.NewMeasured()
	d, err := device.Open(p)
	if err != nil {
		return fmt.Errorf("open output: %w", err)
	}
	plan := app.NewLibrary(p.Rate()).Prepare(document.ThreeLimbs(kit), app.DefaultPractice())
	// Preparing the three sounds takes time. Check the original route
	// again before sending the first note.
	if err := d.Err(); err != nil {
		d.Close()
		return fmt.Errorf("check output before playback: %w", err)
	}
	var start time.Time
	return playCheck(os.Stdout, p, plan, d, func(dur time.Duration) (time.Duration, error) {
		if start.IsZero() {
			start = time.Now()
		}
		time.Sleep(dur)
		err := d.Err()
		return time.Since(start), err
	})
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

func hardwareFrames(info device.Info) int {
	if !info.HasHardwareTiming {
		return 0
	}
	return info.BufferFrames + info.LatencyFrames + info.SafetyFrames
}

type checkOutput interface {
	Info() device.Info
	Close()
}

type playbackReadings struct {
	longest     device.Info
	before      uint64
	firstSilent int
}

// Take ownership of the stream. Read the device while it is open, then
// wait for the last callback before counting underruns or checking the mix.
func playCheck(w io.Writer, p *player.Player, plan *audio.Plan,
	output checkOutput, wait func(time.Duration) (time.Duration, error),
) error {
	var readings playbackReadings
	err := readings.measure(w, p, plan, output.Info, wait)
	info := output.Info()
	output.Close()
	if err == nil {
		err = readings.report(w, p)
	}
	return errors.Join(err, callbackReport(w, info))
}

func (r *playbackReadings) measure(w io.Writer, p *player.Player, plan *audio.Plan,
	output func() device.Info, wait func(time.Duration) (time.Duration, error),
) error {
	if p.Requested() || p.State().Playing {
		return errors.New("expected a stopped output")
	}
	info := output()
	fmt.Fprintf(w, "%s · %s · channel count %d · %d Hz\n", info.Backend, info.Route, info.Channels, p.Rate())
	fmt.Fprintln(w, "Playing kick, pedal hi-hat and ride bell at 100 BPM for three seconds")
	if info.Route == "Virtual" || info.Route == "Aggregate" {
		fmt.Fprintln(w, "This route can hide the final device delay. Repeat the check on a built-in or wired output.")
	}
	// A second application can change the hardware period without
	// changing the output or its sample rate. Keep the largest complete
	// reading, with all three values from that same point in time.
	r.longest = info
	sample := func() error {
		now := output()
		if now.Route != info.Route || now.Wireless != info.Wireless || now.Channels != info.Channels {
			return errors.New("output route changed during playback")
		}
		if hardwareFrames(now) > hardwareFrames(r.longest) {
			r.longest = now
		}
		return nil
	}
	var beat float64
	r.before = p.Timing().Underruns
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
		} else if r.firstSilent == 0 {
			r.firstSilent = i + 1
		}
		fmt.Fprintf(w, "%.2f s · %.3f beats · %d frames · peak %s · output delay %s · underruns %d\n",
			elapsed.Seconds(), beat, s.Timing.Frames, level, delay, s.Timing.Underruns)
		if math.Abs(beat-elapsed.Seconds()*float64(plan.BPM)/60) > .5 {
			return errors.New("output clock differs from elapsed time by over half a beat")
		}
		if err := sample(); err != nil {
			return err
		}
	}
	// The last reading can fall part-way through a device period.
	// Allow one more buffer beyond the missing frames, once. A stalled
	// stream must still reach Stop and fail the comparison.
	if got, want := len(p.MeasuredMix()), player.MeasuredSeconds*p.Rate(); got > 0 && got < want {
		frames := want - got + p.Timing().Frames
		grace := time.Duration(frames) * time.Second / time.Duration(p.Rate())
		if _, err := wait(min(grace, 300*time.Millisecond)); err != nil {
			return err
		}
		if err := sample(); err != nil {
			return err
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
	return nil
}

// The device reports a delay to the end of the last submitted buffer.
// Separately show the buffer, device latency and safety offset used by
// the reference Mac backend. The two measurements can overlap.
func (r *playbackReadings) report(w io.Writer, p *player.Player) error {
	fmt.Fprintln(w, "Stopped")
	longest := r.longest
	var hardware time.Duration
	if longest.HasHardwareTiming {
		// Split off whole seconds before multiplying three driver
		// values by a billion nanoseconds.
		total, rate := hardwareFrames(longest), p.Rate()
		hardware = time.Duration(total/rate)*time.Second + time.Duration(total%rate)*time.Second/time.Duration(rate)
		fmt.Fprintf(w, "Device buffer %d + latency %d + safety %d frames = %s\n",
			longest.BufferFrames, longest.LatencyFrames, longest.SafetyFrames, hardware)
	}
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
	} else if r.firstSilent != 0 {
		problems = append(problems, fmt.Errorf("no signal at reading %d (silent throughout the interval)", r.firstSilent))
	} else if mix, err := app.CheckThreeLimbs(p); err != nil {
		problems = append(problems, err)
	} else {
		fmt.Fprintln(w, mix)
	}
	if n := p.Timing().Underruns; n != 0 {
		problems = append(problems, fmt.Errorf("output underrun count %d (%d before Play)", n, r.before))
	}
	if stats.Missing > 0 {
		problems = append(problems, fmt.Errorf("output delay unavailable for %d of %d playback buffers", stats.Missing, stats.Buffers))
	}
	if longest.Wireless {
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
