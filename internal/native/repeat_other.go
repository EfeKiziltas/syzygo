//go:build !linux || android || !cgo || nox11

package native

import "gioui.org/app"

func detectRepeat(app.ViewEvent) {}
