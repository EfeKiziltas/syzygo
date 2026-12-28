package lab

import (
	"errors"
	"go/ast"
	"go/parser"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newSession(t *testing.T) *Session {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile("../instrument/kit.json")
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "kit.json"), data, 0600))
	must(t, os.WriteFile(filepath.Join(dir, "instruments.json"), []byte(`{"version":1,"instruments":[]}`), 0600))
	return reopen(t, dir)
}

func reopen(t *testing.T, dir string) *Session {
	t.Helper()
	s, err := Open(dir)
	must(t, err)
	s.checks.verify = func(instrument.Design) error { return nil }
	return s
}

func edit(t *testing.T, s *Session, change func(*instrument.Preset)) {
	t.Helper()
	d := s.Current
	must(t, d.Editor.EditInstrument(d.Editor.Target(d.Row()), func(_ *instrument.Made, p *instrument.Preset) error { change(p); return nil }))
	s.Observe()
}

func duplicate(t *testing.T, s *Session, level float64) {
	t.Helper()
	d := s.Current
	must(t, d.Editor.AddSound(d.Editor.Target(d.Row()), nil))
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = level })
}

func TestDrafts(t *testing.T) {
	s := newSession(t)
	if s.Unsaved() != 0 || s.Current.Row().Sound.Family != instrument.Ride {
		t.Fatal("starting instrument")
	}
	a := s.Current
	duplicate(t, s, .71)
	stale := s.Target()
	a.Editor.Begin()
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .72 })
	if stale != s.Target() {
		t.Fatal("last drag escaped its intended sound")
	}
	must(t, s.OpenKit(instrument.Kick))
	b := s.Current
	if b.Protected() != len(s.Kit[instrument.Kick]) {
		t.Fatal("unlocked existing slot")
	}
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .73 })
	must(t, s.New(s.Kit[instrument.Tom][1]))
	if len(s.Parked) != 2 || s.Unsaved() != 2 {
		t.Fatal(s.Parked)
	}
	must(t, s.Resume(a))
	if a.Row().Sound.Slot != 1 || a.Row().Sound.Knobs.Level != .72 || s.Current != a || !slices.Equal(s.Parked, []*Draft{b}) {
		t.Fatal("wrong draft or selection")
	}
	if err := s.Begin(stale, Supply, nil); !errors.Is(err, ErrChanged) {
		t.Fatal("stale save after switching back", err)
	}
	if !a.Editor.Undo() || a.Row().Sound.Knobs.Level != .71 {
		t.Fatal("drag history lost")
	}
	must(t, s.Resume(b))
	if s.Current.Row().Sound.Knobs.Level != .73 {
		t.Fatal("other draft lost")
	}
	if s.Resume(b) == nil || s.OpenKit("missing") == nil || s.New(nil) == nil || s.OpenSupplied(nil) == nil {
		t.Fatal("stale choice accepted")
	}
}

func TestComparison(t *testing.T) {
	s := newSession(t)
	p, at := s.Pattern()
	if at != 0 || len(p.Tracks) != 1 || p.Tracks[at].Cell != "X.x.x.g.X.xgx.g." || p.BPM != 100 {
		t.Fatal(p)
	}
	own := s.Current.Row().Sound.Design
	before := s.Target()
	other := Comparison{Family: instrument.HiHat, Kit: true, Slot: 9}
	if !s.Compare(other) || s.Compare(other) || s.Compare(Comparison{Family: instrument.Kick, Kit: true, Slot: -1}) {
		t.Fatal(s.Side)
	}
	if err := s.Begin(before, Supply, nil); !errors.Is(err, ErrChanged) {
		t.Fatal("save changed sides", err)
	}
	held := s.Target()
	edit(t, s, func(p *instrument.Preset) { p.Note = 36 })
	if held != s.Target() || s.Side != other || s.Heard() != s.Kit[instrument.HiHat][9] {
		t.Fatal("MIDI changed comparison")
	}
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .71 })
	if s.Side.Kit || s.Heard().Design == own || s.Side.Family != instrument.HiHat {
		t.Fatal("did not return to own sound")
	}
}

func TestBothSidesOfEveryPart(t *testing.T) {
	s := newSession(t)
	s.Groove = true
	for _, family := range instrument.Families {
		for _, source := range s.Kit[family] {
			must(t, s.New(source))
			for _, rival := range instrument.Families {
				s.Compare(Comparison{Family: rival})
				own, place := s.Pattern()
				if own.Tracks[place].Sound != s.Current.Row().Sound {
					t.Fatal("own selection", family, rival)
				}
				for _, other := range s.Kit[rival] {
					s.Compare(Comparison{Family: rival, Kit: true, Slot: other.Slot})
					p, i := s.Pattern()
					if place != i || len(p.Tracks) != len(own.Tracks) || p.Tracks[i].Sound != other || p.Tracks[i].Made != nil {
						t.Fatal("wrong part, note, technique or hat", source, other)
					}
					for j, row := range p.Tracks {
						if j != i && (row != own.Tracks[j] || row.Sound.Family == family || row.Sound.Family == rival) {
							t.Fatal("changed or doubled backing", family, rival, row)
						}
					}
					verifyHands(t, p)
				}
				verifyHands(t, own)
			}
		}
	}
}

func verifyHands(t *testing.T, p document.Pattern) {
	t.Helper()
	for step := range 16 {
		hands := 0
		for _, r := range p.Tracks {
			if r.Limb().Hand() && r.Cell[step%len(r.Cell)] != '.' {
				hands++
			}
		}
		if hands > 2 {
			t.Fatalf("step %d needs %d hands in %+v", step+1, hands, p.Tracks)
		}
	}
}

func TestCode(t *testing.T) {
	s := newSession(t)
	for _, list := range s.Kit {
		for _, p := range list {
			d := p.Design
			d.Knobs.Body = 0
			code := Code(d)
			expr, err := parser.ParseExpr(code)
			must(t, err)
			call := expr.(*ast.CallExpr)
			if call.Fun.(*ast.SelectorExpr).Sel.Name != "NewDesign" || call.Args[0].(*ast.BasicLit).Value != strconv.Quote(d.Kind) {
				t.Fatal(code)
			}
			values := map[string]float64{}
			for _, el := range call.Args[1].(*ast.CompositeLit).Elts {
				pair := el.(*ast.KeyValueExpr)
				name, err := strconv.Unquote(pair.Key.(*ast.BasicLit).Value)
				must(t, err)
				v, err := strconv.ParseFloat(pair.Value.(*ast.BasicLit).Value, 64)
				must(t, err)
				values[name] = v
			}
			round, err := instrument.NewDesign(d.Kind, values)
			must(t, err)
			if len(values) != len(d.Controls()) || round != d {
				t.Fatal(code)
			}
		}
	}
}
