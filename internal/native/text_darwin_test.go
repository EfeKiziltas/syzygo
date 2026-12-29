//go:build darwin && cgo && !ios

package native

import (
	"image"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/ui"
)

func TestCharacterBoxesInUTF16(t *testing.T) {
	positions := []ui.TextPosition{
		{Character: image.Rect(4, 6, 18, 19), Caret: image.Rect(4, 6, 5, 19)},
		{Character: image.Rect(18, 6, 24, 19), Caret: image.Rect(18, 6, 19, 19)},
		{Caret: image.Rect(24, 6, 25, 19)},
	}
	out := appendPositions(nil, "🥁x", positions)
	if len(out) != 4 || out[0] != out[1] || out[0].character.width != 14 ||
		out[2].character.x != 18 || out[3].character.width != 0 || out[3].caret.x != 24 {
		t.Fatalf("moved the x or lost the final insertion point: %+v", out)
	}
	out = appendPositions(out, "", positions[2:])
	if len(out) != 5 || out[4] != out[3] {
		t.Fatalf("missing empty field after another field: %+v", out)
	}
}
