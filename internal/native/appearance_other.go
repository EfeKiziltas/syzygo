//go:build (!linux && !darwin) || (darwin && !cgo) || ios || android

package native

func watchAppearance(func(appearance)) func() { return func() {} }
