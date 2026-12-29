package player

import "github.com/EfeKiziltas/syzygo/internal/audio"

// withPlan carries any unheard accents to their new lane numbers. A new
// sound, removal, mute or zero level cancels only the corresponding request.
func (old *request) withPlan(plan *audio.Plan) *request {
	next := &request{generation: old.generation, plan: plan, playing: old.playing}
	if old.plan.Click.Sounds == plan.Click.Sounds && plan.Click.On {
		next.click = old.click
	}
	same := old.plan.SameParts(plan)
	for i, part := range plan.Parts {
		if !plan.CanStrike(i) {
			continue
		}
		if same {
			next.hits[i] = old.hits[i]
			continue
		}
		for j, prev := range old.plan.Parts {
			if prev.ID == part.ID && prev.Sound == part.Sound && prev.Hat == part.Hat {
				next.hits[i] = old.hits[j]
				break
			}
		}
	}
	return next
}

// Preview publishes all outstanding hits with one immutable plan. No
// separate queue can fill up between a sound change and its first accent.
func (p *Player) Preview(plan *audio.Plan, lanes uint16, click bool) {
	old := p.desired.Load()
	var next *request
	if old == nil {
		p.generation++
		p.resting.Store(nil)
		next = &request{generation: p.generation, plan: plan}
	} else {
		next = old.withPlan(plan)
	}
	p.issued++
	for i := range plan.Parts {
		if lanes&(1<<i) != 0 && plan.CanStrike(i) {
			next.hits[i] = p.issued
		}
	}
	if click && !next.playing {
		next.click = p.issued
	}
	p.desired.Store(next)
}

// CancelPreviews retires obsolete requests while the replacement plan
// is still being prepared. Lane numbers refer to the current plan.
func (p *Player) CancelPreviews(lanes uint16, click bool) {
	old := p.desired.Load()
	if old == nil {
		return
	}
	updated := *old
	if click {
		updated.click = 0
	}
	for i := range updated.hits {
		if lanes&(1<<i) != 0 {
			updated.hits[i] = 0
		}
	}
	if updated != *old {
		next := updated
		p.desired.Store(&next)
	}
}

func (p *Player) applyPreviews(req *request) {
	newest := max(p.heard, req.click)
	var mask uint16
	for i := range req.plan.Parts {
		if n := req.hits[i]; n > p.heard {
			mask |= 1 << i
			newest = max(newest, n)
		}
	}
	if newest > p.heard {
		p.mixer.Preview(mask, req.click > p.heard)
		p.heard = newest
	}
}
