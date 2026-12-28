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
