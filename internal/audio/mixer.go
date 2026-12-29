package audio

import (
	"math/bits"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Mixer belongs to one renderer. Its zero value is stopped.
type Mixer struct {
	buses                       [music.MaxTracks][blockFrames]float32
	plan                        *Plan
	lanes                       [music.MaxTracks]lane
	master                      channel
	voices                      voices
	click                       clickVoice
	preview                     uint16
	ring                        int
	ticks, nextBeat, countTicks uint64
	counting, stopped           bool
}

// Start rewinds the clocks and the choice of attack on each drum. A hit
// already on its way to the speakers can ring into the next count or bar.
func (m *Mixer) Start(p *Plan) {
	m.Update(p)
	m.cancelPreviews()
	m.stopped = false
	m.ticks, m.nextBeat, m.countTicks = 0, 0, 0
	if p.Click.On {
		m.countTicks = uint64(p.Click.CountBars*p.Click.BeatsPerBar) * p.ticksPerBeat()
	}
	m.counting = m.countTicks != 0
	for i, part := range p.Parts {
		l := &m.lanes[i]
		l.contacts = [3]uint8{}
		l.align(part, p, 0, false)
	}
}

// Stop cancels future attacks. The stopped mixer follows the same path
// as an audition, through the last ringing sample and the filter tails.
func (m *Mixer) Stop() {
	if m.plan == nil || m.stopped {
		return
	}
	m.cancelPreviews()
	m.stopped = true
	m.counting = false
	n := max(m.click.remaining(), m.voices.tails.left)
	for live := m.voices.live; live != 0; live &= live - 1 {
		v := &m.voices.active[bits.TrailingZeros64(live)]
		n = max(n, len(v.samples)-v.pos)
	}
	for i := range m.voices.fading {
		n = max(n, m.voices.fading[i].left)
	}
	m.ring = n + m.plan.Rate/4
}

func (m *Mixer) cancelPreviews() {
	m.preview = 0
	if m.click.active.pos == 0 {
		m.click.active = voice{}
	}
}

// Update adopts a complete edit at the start of a buffer. Reordered tracks
// keep clocks, filter memories and attack rotation by identity.
func (m *Mixer) Update(p *Plan) {
	if p == m.plan {
		return
	}
	if m.plan == nil || m.plan.Rate != p.Rate {
		// Set up the idle mix before Play. A fader or EQ change can
		// already be partway through its ramp when the first hit lands.
		*m = Mixer{plan: p, stopped: true}
		// Use whole milliseconds, as in the released fade at 44.1 kHz.
		length := p.Rate / 1000 * 3
		m.voices.tails.length, m.click.length = length, length
		for i := range p.Parts {
			m.lanes[i].strip.snap(p.Strips[i])
		}
		m.master.snap(p.Master)
		return
	}
	old := m.plan
	m.plan = p
	// A fader or EQ edit can arrive long after an audition has finished.
	// Run through up to two 5 ms blends (one in flight and one pending)
	// in silence so the next Listen starts at the selected level.
	m.ring = max(m.ring, p.Rate/100)
	if !p.Click.On || old.Click.Sounds != p.Click.Sounds {
		m.click.finish()
	}
	if m.counting && !p.Click.On {
		m.ticks, m.nextBeat, m.countTicks = 0, 0, 0
		m.counting = false
	}
	m.master.set(p.Master)
	if old.BPM == p.BPM && old.SameParts(p) {
		for i := range p.Parts {
			if old.Strips[i] != p.Strips[i] {
				m.lanes[i].strip.set(p.Strips[i])
			}
		}
		return
	}
	oldLanes := m.lanes
	var dest [music.MaxTracks]int
	for i := range dest {
		dest[i] = -1
	}
	for i, part := range p.Parts {
		prev := -1
		for j, prior := range old.Parts {
			if prior.ID == part.ID {
				prev = j
				dest[j] = i
				break
			}
		}
		l := &m.lanes[i]
		start := m.ticks
		if m.counting {
			start = 0
		}
		if prev < 0 {
			*l = lane{}
			l.align(part, p, start, false)
			l.strip.snap(p.Strips[i])
			continue
		}
		*l = oldLanes[prev]
		l.strip.set(p.Strips[i])
		previous := old.Parts[prev]
		if part.OwnBPM != 0 && previous.OwnBPM != 0 {
			start = l.ticks
		}
		if part.Grid != previous.Grid || part.OwnBPM != previous.OwnBPM || part.bpm(p.BPM) != l.tempo {
			// A rejoining track takes only strokes at or after the
			// master position, even when both clocks showed the same BPM.
			rejoining := previous.OwnBPM != 0 && part.OwnBPM == 0
			l.align(part, p, start, !rejoining)
		}
	}
	m.remap(old, dest, &oldLanes)
}

func (m *Mixer) remap(old *Plan, dest [music.MaxTracks]int, previous *[music.MaxTracks]lane) {
	v := &m.voices
	retain := func(x *voice, left int) bool {
		j := dest[x.lane]
		if j >= 0 && old.Parts[x.lane].Sound == m.plan.Parts[j].Sound {
			x.lane = j
			return true
		}
		v.tails.add(*x, left)
		return false
	}
	for live := v.live; live != 0; live &= live - 1 {
		i := bits.TrailingZeros64(live)
		if !retain(&v.active[i], v.tails.length) {
			v.remove(i)
		}
	}
	for i := range v.fading {
		f := &v.fading[i]
		if f.left > 0 && !retain(&f.voice, f.left) {
			*f = fade{}
		}
	}
	v.tails.move(dest, previous, len(old.Parts))
}

// A removed track takes its filter memory with it. Finish its last 3 ms
// through the old strip, including any previous fade still in progress.
func (t *tails) move(dest [music.MaxTracks]int, previous *[music.MaxTracks]lane, n int) {
	if t.left == 0 {
		removed := false
		for i := range n {
			if dest[i] < 0 {
				removed = true
				break
			}
		}
		if !removed {
			return
		}
	}
	before := t.samples
	clear(t.samples[:music.MaxTracks])
	for i := range n {
		if j := dest[i]; j >= 0 {
			t.samples[j] = before[i]
			continue
		}
		strip := &previous[i].strip
		direct := strip.bypass()
		for k := range t.length {
			pos := (t.pos + k) % t.length
			sample := before[i][pos]
			if !direct {
				sample = float32(strip.tick(sample) * (float32(t.length-k) / float32(t.length)))
			}
			t.samples[music.MaxTracks][pos] += sample
		}
		t.left = t.length
	}
}

const blockFrames = 128

func (m *Mixer) Render(out []float32) {
	if m.plan == nil {
		clear(out)
		return
	}
	if m.stopped {
		// Once the last tail settles this only clears the output.
		// Keep the current strips for the next edit in silence.
		m.RenderPreviews(out)
		return
	}
	m.renderDry(out)
	for i, x := range out {
		out[i] = limit(m.master.tick(x))
	}
}

// renderDry leaves headroom for the master. Work up to the next attack or
// beat, never across it. Each event still occurs at its own rounded frame.
func (m *Mixer) renderDry(out []float32) {
	clear(out)
	tempo := uint64(m.plan.BPM)
	ticksPerBeat := m.plan.ticksPerBeat()
	for len(out) > 0 {
		if 2*m.ticks+tempo > 2*m.nextBeat*ticksPerBeat {
			m.beat()
		}
		running := !m.counting
		if running || m.preview != 0 {
			m.schedule(running)
		}
		n := min(len(out), until(m.nextBeat*ticksPerBeat-m.ticks, tempo))
		n = m.blockSize(n, running)
		if running {
			for i := range m.plan.Parts {
				l := &m.lanes[i]
				l.ticks += uint64(n) * l.tempo
			}
		}
		m.mix(out[:n])
		m.ticks += uint64(n) * tempo
		out = out[n:]
	}
}

// A strip returning to neutral changes summation order. Switch buses on
// that exact frame even when previews ring with the track clocks stopped.
func (m *Mixer) blockSize(left int, running bool) int {
	n := min(left, blockFrames)
	for i := range m.plan.Parts {
		l := &m.lanes[i]
		if running {
			n = min(n, until(l.next*l.spacing-l.ticks*l.divisions, l.tempo*l.divisions))
		}
		s := &l.strip
		switch {
		case s.blend > 0:
			n = min(n, s.blend)
		case s.pending:
			n = min(n, s.target.smooth)
		case s.flat && s.target.gain == 1 && s.gain != 1:
			n = min(n, max(1, int((1-s.gain)*float32(s.target.smooth))))
		}
	}
	return n
}

// The current frame's events have already been handled. Round the distance
// to the next boundary from the exact position, with ties going forward.
func until(distance, perFrame uint64) int {
	return max(1, int((distance+perFrame/2)/perFrame))
}

func (m *Mixer) beat() {
	beat := m.nextBeat
	if m.counting {
		// Count back from the first hit so a change of bar length
		// moves the accents without moving the start of the groove.
		beat = m.countTicks/m.plan.ticksPerBeat() - m.nextBeat
		if beat == 0 {
			// This boundary can fall between frames. Keep the actual
			// duration for the playhead whilst the last click is queued.
			m.countTicks = m.ticks
			m.ticks, m.nextBeat, m.counting = 0, 0, false
		}
	}
	c := m.plan.Click
	if c.On && (m.counting || c.CountBars == 0 || c.WhilePlaying) {
		pick, gain := 0, c.Gain
		if beat%uint64(c.BeatsPerBar) != 0 {
			pick = 1
			gain *= music.Stroke.Gain()
		}
		m.click.start(&c.Sounds[pick], gain)
	}
	m.nextBeat++
}

// Each lane can have one written stroke and one Listen accent on a frame.
// Resolve hats across both sets before starting any voices.
func (m *Mixer) schedule(running bool) {
	var due [music.MaxTracks]music.Step
	var tight instrument.Hat
	var written, previews uint16
	for i := range m.plan.Parts {
		l := &m.lanes[i]
		p := &m.plan.Parts[i]
		due[i] = music.Rest
		if running && l.due() {
			if p.StepLimit == 0 || l.next < p.StepLimit {
				due[i] = p.Cell.At(int(l.next))
			}
			l.next++
		}
		if !m.plan.CanStrike(i) {
			continue
		}
		preview := m.preview & (1 << i)
		if due[i] != music.Rest {
			written |= 1 << i
		} else if preview == 0 {
			continue
		}
		previews |= preview
		if p.Hat != instrument.NoHat && (tight == instrument.NoHat || p.Hat < tight) {
			tight = p.Hat
		}
	}
	m.preview = 0
	m.voices.closeHats(tight)
	for ; previews != 0; previews &= previews - 1 {
		i := bits.TrailingZeros16(previews)
		p := &m.plan.Parts[i]
		if p.Hat > tight {
			continue
		}
		v := hitVoice(&p.Sound.Accent, 0, music.Accent.Gain(), p.Hat, i)
		v.preview = true
		m.voices.start(v)
	}
	for ; written != 0; written &= written - 1 {
		i := bits.TrailingZeros16(written)
		p := &m.plan.Parts[i]
		if p.Hat > tight {
			continue
		}
		step := due[i]
		contact := m.lanes[i].contact(step)
		m.voices.start(hitVoice(p.Sound.Hit(step), contact, step.Gain(), p.Hat, i))
	}
}

// mix sums voices into a cleared block. A neutral strip sends its voices
// straight to the output, preserving the reference summation order. Other
// strips filter one bus per track, irrespective of how many voices ring.
func (m *Mixer) mix(out []float32) {
	var inputs [music.MaxTracks][]float32
	var through, sounding uint16
	for i := range m.plan.Parts {
		if m.lanes[i].strip.bypass() {
			inputs[i] = out
		} else {
			through |= 1 << i
			inputs[i] = m.buses[i][:len(out)]
			clear(inputs[i])
		}
	}

	v := &m.voices
	for live := v.live; live != 0; live &= live - 1 {
		i := bits.TrailingZeros64(live)
		x := &v.active[i]
		sounding |= 1 << x.lane
		x.addTo(inputs[x.lane])
		if x.pos == len(x.samples) {
			v.remove(i)
		}
	}
	for i := range v.fading {
		f := &v.fading[i]
		if f.left == 0 {
			continue
		}
		sounding |= 1 << f.lane
		dest := inputs[f.lane]
		n := min(len(out), f.left, len(f.samples)-f.pos)
		for j := range n {
			dest[j] += float32(f.sample() * (float32(f.left) / float32(v.tails.length)))
			f.left--
		}
		if f.left == 0 || f.pos == len(f.samples) {
			*f = fade{}
		}
	}
	tailFrames := min(v.tails.left, len(out))
	if tailFrames > 0 {
		for i := range m.plan.Parts {
			v.tails.addTo(inputs[i][:tailFrames], i)
		}
	}
	for through != 0 {
		i := bits.TrailingZeros16(through)
		through &= through - 1
		strip := &m.lanes[i].strip
		if tailFrames == 0 && sounding&(1<<i) == 0 && strip.skipSilence(len(out)) {
			continue
		}
		for j, sample := range inputs[i] {
			out[j] += strip.tick(sample)
		}
	}
	m.click.addTo(out)
	if tailFrames > 0 {
		v.tails.addTo(out[:tailFrames], music.MaxTracks)
		v.tails.left -= tailFrames
		v.tails.pos = (v.tails.pos + tailFrames) % v.tails.length
	}
}
