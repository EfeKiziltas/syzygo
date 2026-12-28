package instrument

import "fmt"

// Knob describes one released design parameter. Files, synthesis validation
// and the editor all use the same bounds. Shares are stored as 0–1.
type Knob struct {
	ID, Label, Help, Unit string
	Min, Max              float64
}

func pitch(low, high float64) Knob {
	return Knob{"pitch_hz", "Pitch", "Lowest tone of the instrument", "Hz", low, high}
}
func length(high float64) Knob {
	return Knob{"seconds", "Length", "Time the sound rings", "s", .05, high}
}
func share(id, label, help string) Knob { return Knob{id, label, help, "%", 0, 1} }

var (
	overtones  = share("overtones", "Overtones", "Bring out the tones above the fundamental")
	stick      = share("stick", "Stick", "Emphasise the stick landing")
	brightness = share("brightness", "Brightness", "Bring out higher frequencies")
	level      = share("level", "Level", "Set this sound's level relative to the kit")
	controls   = map[string][]Knob{
		"drum": {
			pitch(25, 600), length(3),
			share("drop", "Pitch drop", "How far the pitch falls after a hit"), overtones,
			share("click", "Click", "Emphasise the beater or stick landing"),
			share("wires", "Snare wires", "Add the rattle under a snare drum"), brightness,
			share("punch", "Punch", "Add weight to the attack"),
			share("body", "Body", "Bring out the drum shell and resonant head"), level,
		},
		"bell": {
			pitch(100, 3000), length(4), share("clank", "Clank", "Move from a clear ring towards a cowbell clank"),
			overtones, stick, brightness, share("body", "Body", "Bring out the surrounding metal"), level,
		},
		"cymbal": {
			length(6), brightness, stick, share("ping", "Ping", "High clear sound just after contact"),
			share("wash", "Wash", "Sustained hiss after the hit"), share("ring", "Ring", "Bring out the metallic ringing tones"),
			share("body", "Body", "Warm the wash and bring out the bow"), level,
		},
	}
)

// Controls returns the read-only list in panel order.
func (d Design) Controls() []Knob { return controls[d.Kind] }

func (d *Design) value(id string) *float64 {
	k := &d.Knobs
	switch id {
	case "pitch_hz":
		return &k.Pitch
	case "seconds":
		return &k.Seconds
	case "level":
		return &k.Level
	case "body":
		return &k.Body
	case "brightness":
		return &k.Brightness
	case "drop":
		return &k.Drop
	case "overtones":
		return &k.Overtones
	case "click":
		return &k.Click
	case "wires":
		return &k.Wires
	case "punch":
		return &k.Punch
	case "clank":
		return &k.Clank
	case "stick":
		return &k.Stick
	case "ping":
		return &k.Ping
	case "wash":
		return &k.Wash
	case "ring":
		return &k.Ring
	}
	panic("unregistered knob " + id)
}

func (k Knob) Value(d Design) float64 { return *d.value(k.ID) }

func (d *Design) Set(id string, value float64) error {
	for _, k := range d.Controls() {
		if k.ID == id {
			if !(value >= k.Min && value <= k.Max) {
				return fmt.Errorf("%s must be between %g and %g", k.Label, k.Min, k.Max)
			}
			*d.value(id) = value
			return nil
		}
	}
	return fmt.Errorf("unknown %s knob %q", d.Kind, id)
}

func NewDesign(kind string, values map[string]float64) (Design, error) {
	d := Design{Kind: kind}
	if len(d.Controls()) == 0 {
		return Design{}, fmt.Errorf("unknown sound design %q", kind)
	}
	for _, k := range d.Controls() {
		*d.value(k.ID) = k.Min
	}
	for id, value := range values {
		if err := d.Set(id, value); err != nil {
			return Design{}, err
		}
	}
	return d, nil
}

func (d Design) Values() map[string]float64 {
	v := make(map[string]float64, len(d.Controls()))
	for _, k := range d.Controls() {
		if k.ID != "body" || d.Knobs.Body != 0 {
			v[k.ID] = k.Value(d)
		}
	}
	return v
}
