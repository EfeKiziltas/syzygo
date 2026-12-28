package instrument

type Limb uint8

const (
	EitherHand Limb = iota
	RightHand
	LeftHand
	RightFoot
	LeftFoot
)

func (l Limb) Hand() bool { return l == EitherHand || l == RightHand || l == LeftHand }

// Code is shared by file formats and score labels. Flexible hands have no pin.
func (l Limb) Code() string {
	return [...]string{"", "RH", "LH", "RF", "LF"}[l]
}

func (l Limb) String() string {
	return [...]string{"Either hand", "Right hand", "Left hand", "Right foot", "Left foot"}[l]
}

// Hat order is the order of precedence when attacks coincide.
type Hat uint8

const (
	NoHat Hat = iota
	Closed
	Splash
	HalfOpen
	Open
)

func (h Hat) Ringing() Hat {
	if h == Splash {
		return Open
	}
	return h
}

type Technique struct {
	Area string
	Note uint8
	Limb Limb
	Hat  Hat
}

var techniques = map[string]Technique{
	"kick":               {"", 36, RightFoot, NoHat},
	"snare_centre":       {"Centre", 38, EitherHand, NoHat},
	"snare_rim":          {"Rim", 38, EitherHand, NoHat},
	"snare_rimshot":      {"Rimshot", 38, EitherHand, NoHat},
	"snare_edge":         {"Edge", 38, EitherHand, NoHat},
	"snare_cross_stick":  {"Cross-stick", 37, EitherHand, NoHat},
	"hat_bow_closed":     {"Bow · Closed", 42, EitherHand, Closed},
	"hat_bow_half_open":  {"Bow · Half-open", 46, EitherHand, HalfOpen},
	"hat_bow_open":       {"Bow · Open", 46, EitherHand, Open},
	"hat_edge_closed":    {"Edge · Closed", 42, EitherHand, Closed},
	"hat_edge_half_open": {"Edge · Half-open", 46, EitherHand, HalfOpen},
	"hat_edge_open":      {"Edge · Open", 46, EitherHand, Open},
	"hat_bell_closed":    {"Bell · Closed", 42, EitherHand, Closed},
	"hat_bell_half_open": {"Bell · Half-open", 46, EitherHand, HalfOpen},
	"hat_bell_open":      {"Bell · Open", 46, EitherHand, Open},
	"hat_pedal":          {"Pedal", 44, LeftFoot, Closed},
	"hat_splash":         {"Foot splash", 46, LeftFoot, Splash},
	"ride_bow":           {"Bow", 51, EitherHand, NoHat},
	"ride_bell":          {"Bell", 53, EitherHand, NoHat},
	"ride_edge":          {"Edge", 51, EitherHand, NoHat},
	"cowbell":            {"", 56, EitherHand, NoHat},
	"tom_low_centre":     {"Low · Centre", 45, EitherHand, NoHat},
	"tom_mid_centre":     {"Mid · Centre", 47, EitherHand, NoHat},
	"tom_high_centre":    {"High · Centre", 50, EitherHand, NoHat},
	"tom_low_edge":       {"Low · Edge", 45, EitherHand, NoHat},
	"tom_mid_edge":       {"Mid · Edge", 47, EitherHand, NoHat},
	"tom_high_edge":      {"High · Edge", 50, EitherHand, NoHat},
}
