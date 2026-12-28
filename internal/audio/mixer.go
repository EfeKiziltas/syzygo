package audio

import (
	"math/bits"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Mixer belongs to one renderer. Its zero value is stopped.
type Mixer struct {
	plan                   *Plan
	lanes                  [music.MaxTracks]lane
	master                 channel
	voices                 voices
	click                  voice
	ticks, nextBeat, count uint64
}

func (m *Mixer) Start(p *Plan) {
	*m = Mixer{plan: p}
	if p.Click.On {
		m.count = uint64(p.Click.CountBars * p.Click.BeatsPerBar)
	}
	for i, part := range p.Parts {
		m.lanes[i].align(part, p.BPM, 0, false)
		m.lanes[i].strip.snap(part.Strip)
	}
	m.master.snap(p.Master)
}

func (m *Mixer) Stop() { *m = Mixer{} }

// Update adopts a complete edit at the start of a buffer. Reordered tracks
// keep clocks, filter memories and attack rotation by identity.
func (m *Mixer) Update(p *Plan) {
	if m.plan == nil || p == m.plan {
		return
	}
	old := m.plan
	m.plan = p
	if m.count > 0 && !p.Click.On {
		m.ticks, m.nextBeat, m.count = 0, 0, 0
		m.click = voice{}
	}
	m.master.set(p.Master)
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
		if m.count > 0 {
			start = 0
		}
		if prev < 0 {
			*l = lane{}
			l.align(part, p.BPM, start, false)
			l.strip.snap(part.Strip)
			continue
		}
		*l = oldLanes[prev]
		l.strip.set(part.Strip)
		previous := old.Parts[prev]
		if part.OwnBPM != 0 && previous.OwnBPM != 0 {
			start = l.ticks
		}
		if part.Grid != previous.Grid || part.OwnBPM != previous.OwnBPM || part.bpm(p.BPM) != l.tempo {
			l.align(part, p.BPM, start, start == l.ticks)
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
		if !retain(&v.active[i], fadeFrames) {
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
		for k := range fadeFrames {
			pos := (t.pos + k) % fadeFrames
			sample := before[i][pos]
			if !direct {
				sample = float32(strip.tick(sample) * (float32(fadeFrames-k) / fadeFrames))
			}
			t.samples[music.MaxTracks][pos] += sample
		}
		t.left = fadeFrames
	}
}

// Position is measured in beats. During the count, the tracks stay at zero.
type Position struct {
	Beat      float64
	CountLeft int
	Lanes     [music.MaxTracks]float64
}

func (m *Mixer) Position() Position {
	out := Position{Beat: float64(m.ticks) / ticksPerBeat}
	if m.count > 0 {
		out.CountLeft = max(1, int(m.count)-int(m.ticks/ticksPerBeat))
		return out
	}
	if m.plan != nil {
		for i := range m.plan.Parts {
			out.Lanes[i] = float64(m.lanes[i].ticks) / ticksPerBeat
		}
	}
	return out
}

func (m *Mixer) Render(out []float32) {
	if m.plan == nil {
		clear(out)
		return
	}
	for i := range out {
		out[i] = limit(m.master.tick(m.nextSample()))
	}
}

// nextSample returns the sum before master processing. Keep headroom here,
// including attacks shared by many tracks, until after the master EQ.
func (m *Mixer) nextSample() float32 {
	if 2*m.ticks+uint64(m.plan.BPM) > 2*m.nextBeat*ticksPerBeat {
		m.beat()
	}
	if m.count == 0 {
		m.schedule()
	}
	x := m.mix()
	if m.click.pos < len(m.click.samples) {
		x += m.click.sample()
	}
	m.ticks += uint64(m.plan.BPM)
	return x
}

func (m *Mixer) beat() {
	if m.count > 0 && m.nextBeat == m.count {
		m.ticks, m.count, m.nextBeat = 0, 0, 0
	}
	c := m.plan.Click
	if c.On && (m.count > 0 || c.CountBars == 0 || c.WhilePlaying) {
		pick, gain := 0, c.Gain
		if m.nextBeat%uint64(c.BeatsPerBar) != 0 {
			pick = 1
			gain *= music.Stroke.Gain()
		}
		m.click = hitVoice(&c.Sounds[pick], 0, gain, instrument.NoHat, 0)
	}
	m.nextBeat++
}

// The shortest supported step at 400 BPM lasts 225 frames, so there is
// at most one attack per lane per frame. Resolve all hats before starting
// any of them to avoid making the result depend on track order.
func (m *Mixer) schedule() {
	var due [music.MaxTracks]music.Step
	var tight instrument.Hat
	anyHit := false
	for i := range m.plan.Parts {
		l := &m.lanes[i]
		if l.due() {
			p := &m.plan.Parts[i]
			step := p.Cell.At(int(l.next))
			if step != music.Rest && p.Audible && p.Strip.gain > 0 && (p.StepLimit == 0 || l.next < p.StepLimit) {
				due[i] = step
				anyHit = true
				if p.Hat != instrument.NoHat && (tight == instrument.NoHat || p.Hat < tight) {
					tight = p.Hat
				}
			}
			l.next++
		}
		l.ticks += l.tempo
	}
	if !anyHit {
		return
	}
	m.voices.closeHats(tight)
	for i := range m.plan.Parts {
		p := &m.plan.Parts[i]
		step := due[i]
		if step == 0 || p.Hat > tight {
			continue
		}
		contact := m.lanes[i].contact(step)
		m.voices.start(hitVoice(p.Sound.Hit(step), contact, step.Gain(), p.Hat, i))
	}
}

func (m *Mixer) mix() float32 {
	// Bypassed strips feed one common bus. Process other strips after all
	// their voices have been summed, so the EQ advances once per frame.
	const direct = music.MaxTracks
	var buses [music.MaxTracks + 1]float32
	var route [music.MaxTracks]int
	for i := range m.plan.Parts {
		route[i] = i
		if m.lanes[i].strip.bypass() {
			route[i] = direct
		}
	}
	v := &m.voices
	for live := v.live; live != 0; live &= live - 1 {
		i := bits.TrailingZeros64(live)
		x := &v.active[i]
		buses[route[x.lane]] += x.sample()
		if x.pos == len(x.samples) {
			v.remove(i)
		}
	}
	for i := range v.fading {
		f := &v.fading[i]
		if f.left == 0 {
			continue
		}
		buses[route[f.lane]] += float32(f.sample() * (float32(f.left) / fadeFrames))
		f.left--
		if f.left == 0 || f.pos == len(f.samples) {
			*f = fade{}
		}
	}
	var loose float32
	if v.tails.left > 0 {
		for i := range m.plan.Parts {
			buses[route[i]] += v.tails.take(i)
		}
		loose = v.tails.take(direct)
		v.tails.left--
		v.tails.pos = (v.tails.pos + 1) % fadeFrames
	}
	sum := buses[direct]
	for i := range m.plan.Parts {
		if route[i] != direct {
			sum += m.lanes[i].strip.tick(buses[i])
		}
	}
	return sum + loose
}
