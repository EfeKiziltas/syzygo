package export

import (
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/EfeKiziltas/syzygo/internal/analysis"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const (
	pageWidth = 1000
	rowHeight = 24
)

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// SVG writes a complete, self-contained sheet. Its title comes from the
// source pattern, independently of the destination chosen by the user.
func SVG(out io.Writer, p document.Pattern, title string) error {
	score := analysis.Build(p)
	if score.Hidden != "" {
		return errors.New(score.Hidden)
	}
	sheet := score.Layout(pageWidth, 0)
	if title == "" {
		title = "Untitled"
	}
	subtitle := fmt.Sprintf("%d bpm, realigns every %s", p.BPM, score.Cycle.Label("beat"))
	legend := ""
	if len(score.Conflicts) > 0 {
		legend += " · Diamonds mark limb conflicts"
	}
	if score.HasChokes {
		legend += " · A slash marks a hi-hat stroke that a tighter stroke can silence."
	}
	lineHeight := len(p.Tracks)*rowHeight + 45
	height := 80 + sheet.Lines*lineHeight
	w := bufio.NewWriter(out)
	fmt.Fprint(w, xml.Header)
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="%d" viewBox="0 0 1000 %d" role="img" aria-labelledby="title description" font-family="sans-serif" fill="#1a1d2e">
<title id="title">%s</title>
<desc id="description">%s</desc>
<rect width="100%%" height="100%%" fill="#fff"/>
`, height, height, escape(title), escape(subtitle+legend))
	// Keep the full accessible name even when a long file name needs elision.
	if runes := []rune(title); len(runes) > 55 {
		title = string(runes[:54]) + "…"
	}
	fmt.Fprintf(w, `<text x="16" y="33" font-size="18" font-weight="bold">%s</text>
<text x="16" y="55" font-size="12">%s</text>
`, escape(title), escape(subtitle+legend))
	for i := range sheet.Lines {
		line := sheet.Line(i)
		fmt.Fprintf(w, `<g class="line" transform="translate(0 %d)">`, 76+i*lineHeight)
		bottom := 24 + rowHeight*len(p.Tracks)
		for beat := line.First; beat < line.Last; beat++ {
			x := line.X(float64(beat))
			fmt.Fprintf(w, `<text x="%d" y="12" font-size="10">%d</text><path d="M%d 16V%d" stroke="#d7dbe0"/>`, x+2, beat+1, x, bottom)
		}
		for band := range line.Bands(score.Meetings) {
			fmt.Fprintf(w, `<rect class="band" x="%d" y="%d" width="%d" height="%d" rx="4" fill="#5a8c00" opacity=".23"/>`, band.X, 23+rowHeight*band.Top, band.Width, (band.Bottom-band.Top+1)*rowHeight)
		}
		for j, lane := range score.Lanes {
			opacity := "1"
			if !p.Audible(j) {
				opacity = ".5"
			}
			fmt.Fprintf(w, `<g class="track" transform="translate(0 %d)" opacity="%s"><text x="16" y="15" font-size="11">%s</text>`, 24+j*rowHeight, opacity, escape(score.Labels[j]))
			tint := p.Tracks[j].Sound.LightRGB()
			for piece := range line.Pieces(lane) {
				writePiece(w, piece, tint)
			}
			fmt.Fprintln(w, "</g>")
		}
		if i == sheet.Lines-1 {
			fmt.Fprintf(w, `<path class="cycle-end" d="M%d 12V%d" stroke="#1a1d2e" stroke-width="2"/>`, line.X(line.Stop), bottom)
		}
		if _, err := fmt.Fprintln(w, "</g>"); err != nil {
			return err
		}
	}
	fmt.Fprintln(w, "</svg>")
	return w.Flush()
}

func writePiece(w io.Writer, a analysis.Piece, tint uint32) {
	opacity := 1.0
	switch a.Step {
	case music.Rest:
		tint = 0xdee2e6
	case music.Ghost:
		opacity = .34
	case music.Stroke:
		opacity = .72
	}
	if a.Tail {
		fmt.Fprintf(w, `<rect class="continuation" x="%d" y="8" width="%d" height="6" fill="#%06x" opacity="%.2f"/>`, a.X, a.Width, tint, opacity*.6)
		return
	}
	fmt.Fprintf(w, `<rect class="step" x="%d" y="2" width="%d" height="18" rx="3" fill="#%06x" opacity="%.2f"/>`, a.X, a.Width, tint, opacity)
	if !a.Meeting {
		return
	}
	fmt.Fprintf(w, `<rect class="ring" x="%d" y="1" width="%d" height="20" rx="4" fill="none" stroke="#5a8c00" stroke-width="1.5"/>`, a.X-1, a.Width+2)
	if a.Choked {
		fmt.Fprintf(w, `<path class="choke" d="M%d 18L%d 4" stroke="#1a1d2e" stroke-width="2"/>`, a.X+1, a.X+a.Width-1)
	}
	if a.Conflict {
		fmt.Fprintf(w, `<path class="conflict" d="M%d -3l5 5-5 5-5-5z" fill="#a40844" stroke="#fff"/>`, a.X+a.Width/2)
	}
}
