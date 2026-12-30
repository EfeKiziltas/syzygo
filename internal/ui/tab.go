package ui

import (
	"cmp"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

type tabMove struct {
	row, remaining int
	reverse        bool
}

// Gio can visit list rows out of order. Inside each row keep the
// reading order used by the screen reader. Pads can wrap over several
// lines and the note chooser runs down each column.
func (n *navigation) readingOrder() {
	slices.SortStableFunc(n.sites, func(a, b focusSite) int {
		return cmp.Compare(a.row, b.row)
	})
}

// Row zero holds the fixed controls. Gio lays out only the visible list
// and its neighbours. When Tab crosses that boundary, the first or last
// row can be missing. At 16 tracks the disabled Add row has no stops,
// so the overview and the last track can miss each other too.
func missingTabRow(from, to, last int, reverse bool) int {
	if from == to {
		return 0
	}
	if from == 0 {
		want := 1
		if reverse {
			want = last
		}
		if to != want {
			return want
		}
	} else if to == 0 {
		if reverse {
			return from - 1
		}
		if from < last {
			return from + 1
		}
	}
	return 0
}

// Resume a Tab after scrolling to the missing row. Skip any row
// without an enabled control in the direction of travel.
func (n *navigation) resumeTab() int {
	row := n.tab.row
	n.tab.row = 0
	n.readingOrder()
	target := -1
	for i, site := range n.sites {
		if n.tab.reverse {
			if site.row > 0 && site.row <= row {
				target = i
			}
		} else if site.row >= row {
			return i
		}
	}
	return target
}

func tabStep(k key.Event) int {
	if k.State != key.Press || k.Modifiers&^key.ModShift != 0 {
		return 0
	}
	if k.Modifiers.Contain(key.ModShift) {
		return -1
	}
	return 1
}

func (v *View) tabTarget(gtx layout.Context, target int, heights []int) int {
	n := &v.nav
	if a := v.access; a != nil {
		n.tab.remaining += a.tabs
	}
	// Several Tab presses can arrive together. Keep the remaining
	// distance if a row needs to be laid out before we can continue.
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameTab, Optional: key.ModShift})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok {
			n.tab.remaining += tabStep(k)
		}
	}
	if n.tab.remaining != 0 {
		var old focusSite
		if target >= 0 {
			old = n.sites[target]
		}
		n.readingOrder()
		target = n.find(old)
	}
	for n.tab.remaining != 0 {
		from := 0
		if target >= 0 {
			from = n.sites[target].row
		}
		reverse := n.tab.remaining < 0
		if reverse {
			n.tab.remaining++
			if target < 0 {
				target = 0
			}
			target = (target + len(n.sites) - 1) % len(n.sites)
		} else {
			n.tab.remaining--
			target = (target + 1) % len(n.sites)
		}
		if v.scroll != nil && !n.modal {
			row := missingTabRow(from, n.sites[target].row, len(heights)-1, reverse)
			if row != 0 {
				n.tab.row, n.tab.reverse = row, reverse
				v.scroll.seek(rowTop(layout.Position{}, heights, row))
				gtx.Execute(op.InvalidateCmd{})
				return -1
			}
		}
	}
	return target
}
