package instrument

// LightRGB uses the kit's light inks on printed scores.
func (p *Preset) LightRGB() uint32 {
	switch p.Family {
	case Kick:
		return 0xe04a3c
	case Snare:
		return 0xe8930c
	case HiHat:
		return 0x12a890
	case Ride:
		return 0x1f86e0
	case Cowbell:
		return 0xe25aa8
	case Tom:
		return 0x64ab80
	}
	return 0x566078
}

type Tint string

var Tints = [...]Tint{"sand", "indigo", "forest", "crimson", "silver", "brown"}

func (t Tint) Colours() (dark, light uint32) {
	switch t {
	case "sand":
		return 0xfff0b0, 0xb09868
	case "indigo":
		return 0x6a74ff, 0x3038c0
	case "forest":
		return 0x3f9a5a, 0x106038
	case "crimson":
		return 0xd0305a, 0xa40844
	case "silver":
		return 0xc8cfe0, 0x566078
	case "brown":
		return 0xb07850, 0x7e3824
	}
	return 0xc8cfe0, 0x566078
}
