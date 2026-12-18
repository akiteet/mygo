package ui

import (
	"slices"
	"time"
)

// wheelAnimation is how the notches of a mouse wheel scroll: along a
// critically-damped spring that preserves velocity across rapid notches,
// rather than jumping a whole notch at once.
var wheelAnimation = Animation{Spring: SpringOptions{Duration: 150 * time.Millisecond, Bounce: 0, Precision: 0.1}}

// wheelGlide is the notches of a wheel on their way through a scroll
// container: x and y go from 0 to as far as all of them scroll, and done
// is how far the content has scrolled with them so far. It moves the
// content by what it went since the last frame, so that what moves the
// content meanwhile, as a List measuring its rows, does not throw it off.
type wheelGlide struct {
	x, y         channel
	doneX, doneY float64
}

// ahead returns how far the notches of the glide have yet to scroll s,
// as scrollBy takes them.
func (g *wheelGlide) ahead() (dx, dy float64) {
	if g == nil {
		return 0, 0
	}
	return g.x.target - g.doneX, g.y.target - g.doneY
}

// wheelMoves reports whether a notch scrolling dx, dy moves container s
// further than the notches on their way there already do.
func wheelMoves(s *state, dx, dy float32) bool {
	ax, ay := s.wheel.ahead()
	if s.rtl {
		dx, ax = -dx, -ax
	}
	mx, my := max(0, s.contentW-float64(s.w)), max(0, s.contentH-float64(s.h))
	if dy != 0 && s.flags&flagScrollY != 0 {
		at := max(0, min(s.scrollY+ay, my))
		if max(0, min(at+float64(dy), my)) != at {
			return true
		}
	}
	if dx != 0 && s.flags&flagScrollX != 0 {
		at := max(0, min(s.scrollX+ax, mx))
		if max(0, min(at+float64(dx), mx)) != at {
			return true
		}
	}
	return false
}

// wheelScroll scrolls container s by a notch of dx, dy smoothly, on top
// of the notches on their way there.
func (rt *engine) wheelScroll(s *state, dx, dy float32) {
	now := rt.now()
	g := s.wheel
	if g == nil {
		g = &wheelGlide{x: channel{at: now}, y: channel{at: now}}
		s.wheel = g
		if !slices.Contains(rt.wheeling, s.id) {
			rt.wheeling = append(rt.wheeling, s.id)
		}
	}
	if s.track != nil {
		s.track.glide = nil // the user takes over from ScrollTo
	}
	if l := s.list; l != nil {
		l.scrolled = false // and from the list's
	}
	g.x.advance(now)
	g.y.advance(now)
	if dx != 0 {
		g.x.retarget(g.x.target+float64(dx), wheelAnimation)
	}
	if dy != 0 {
		g.y.retarget(g.y.target+float64(dy), wheelAnimation)
	}
	rt.requestFrame()
}

// glideWheels moves the containers that notches of a wheel scroll to the
// frame's time.
func (rt *engine) glideWheels(now time.Time) {
	kept := rt.wheeling[:0]
	for _, id := range rt.wheeling {
		s := rt.states[id]
		if s == nil || s.wheel == nil {
			continue
		}
		if t := s.track; t != nil && (t.X != float32(s.scrollX) || t.Y != float32(s.scrollY) || t.glide != nil) ||
			s.list != nil && s.list.scrolled {
			// The app set the offset, or a ScrollTo, of its ScrollState
			// or its ListState: it takes over.
			s.wheel = nil
			continue
		}
		g := s.wheel
		g.x.advance(now)
		g.y.advance(now)
		dx, dy := g.x.value-g.doneX, g.y.value-g.doneY
		g.doneX, g.doneY = g.x.value, g.y.value
		moved := scrollBy64(s, dx, dy)
		if !moved && (dx != 0 || dy != 0) || !g.x.moving && !g.y.moving {
			// At the end of the content, or there.
			s.wheel = nil
			continue
		}
		kept = append(kept, id)
	}
	rt.wheeling = kept
}

// scheduleWheels asks for the next frame while wheel glides are moving:
// a lightweight repaintFrame when every wheeling container can safely
// shift in place, else a full runFrame.
func (rt *engine) scheduleWheels() {
	if len(rt.wheeling) == 0 {
		return
	}
	if rt.canRepaintWheels() {
		rt.repainting, rt.repaintFull, rt.untracked = true, true, true
		return
	}
	rt.animating = true
}

// canRepaintWheels reports whether the currently wheeling containers can
// advance on repaintFrame without rebuilding the view or layout tree.
func (rt *engine) canRepaintWheels() bool {
	if rt.insp.open || rt.drag != nil || rt.incoming != nil || rt.selection.dragging ||
		len(rt.webPlaces) > 0 || (rt.c.overlay != nil && rt.c.overlay.first != nil) {
		return false
	}
	for _, id := range rt.wheeling {
		e := rt.scrollers[id]
		if e == nil || e.hidden || e.st == nil || e.st.wheel == nil {
			return false
		}
		g := e.st.wheel
		if g.x.moving && rt.followers[id] {
			return false
		}
		if e.list != nil {
			ls := e.list.s
			if ls.Header != nil || ls.read || ls.builtFrame != rt.frame ||
				(ls.FollowAnimation != nil && ls.followLag.moving) {
				return false
			}
		}
	}
	return true
}

// glideWheelsRepaint advances wheel glides in place during repaintFrame.
// It returns false before mutating anything if any container needs a full
// runFrame (external scroll takeover, virtualized List crossing its
// laid-out overscan bounds, or settling a tracked/List container).
func (rt *engine) glideWheelsRepaint(now time.Time) bool {
	if len(rt.wheeling) == 0 {
		return true
	}
	if !rt.canRepaintWheels() {
		return false
	}
	// Phase 1: validate every wheeling container without mutating state.
	for _, id := range rt.wheeling {
		s := rt.states[id]
		e := rt.scrollers[id]
		if s == nil || s.wheel == nil || e == nil {
			return false
		}
		if t := s.track; t != nil && (t.X != float32(s.scrollX) || t.Y != float32(s.scrollY) || t.glide != nil) ||
			s.list != nil && s.list.scrolled {
			return false
		}
		gx, gy := s.wheel.x, s.wheel.y
		gx.advance(now)
		gy.advance(now)
		dx, dy := gx.value-s.wheel.doneX, gy.value-s.wheel.doneY
		adx := dx
		if s.rtl {
			adx = -adx
		}
		newX, newY := s.scrollX, s.scrollY
		if dy != 0 && s.flags&flagScrollY != 0 {
			newY = max(0, min(newY+dy, s.contentH-float64(s.h)))
		}
		if adx != 0 && s.flags&flagScrollX != 0 {
			newX = max(0, min(newX+adx, s.contentW-float64(s.w)))
		}
		moved := newX != s.scrollX || newY != s.scrollY
		done := !moved && (dx != 0 || dy != 0) || !gx.moving && !gy.moving
		if done && (s.track != nil || s.list != nil) {
			return false
		}
		if e.list != nil {
			ls := e.list.s
			if newY < ls.builtMinY || newY > ls.builtMaxY {
				return false
			}
		}
	}
	// Phase 2: commit offsets and shift flow children, transforms, and hits.
	kept := rt.wheeling[:0]
	anyShifted := false
	for _, id := range rt.wheeling {
		s := rt.states[id]
		e := rt.scrollers[id]
		g := s.wheel
		g.x.advance(now)
		g.y.advance(now)
		dx, dy := g.x.value-g.doneX, g.y.value-g.doneY
		g.doneX, g.doneY = g.x.value, g.y.value
		moved := scrollBy64(s, dx, dy)
		if moved {
			newLeft := e.scrollLeft()
			newY := s.scrollY
			sx := float32(s.placedLeft - newLeft)
			sy := float32(s.placedY - newY)
			if sx != 0 || sy != 0 {
				s.placedLeft -= float64(sx)
				s.placedY -= float64(sy)
				rt.shiftScrolledChildren(e, sx, sy)
				anyShifted = true
			}
		}
		if !moved && (dx != 0 || dy != 0) || !g.x.moving && !g.y.moving {
			s.wheel = nil
			continue
		}
		kept = append(kept, id)
	}
	rt.wheeling = kept
	if anyShifted {
		rt.inkStale = true
		rt.wheelRepainted = true
		rt.wheelRehover = true
	}
	return true
}

// shiftScrolledChildren shifts the flow children of scroll container e by
// (dx, dy) and updates their committed boxes, clips, world transforms, and
// hit rectangles in place.
func (rt *engine) shiftScrolledChildren(e *node, dx, dy float32) {
	rt.shiftSeq++
	seq := rt.shiftSeq
	var walk func(n *node)
	walk = func(n *node) {
		n.x += dx
		n.y += dy
		for i := range n.frags {
			n.frags[i].X += dx
			n.frags[i].Y += dy
		}
		if s := n.st; s != nil {
			s.x += dx
			s.y += dy
			s.cx += dx
			s.cy += dy
			if s.clips {
				s.clipRect.X += dx
				s.clipRect.Y += dy
			}
			s.shiftSeq = seq
		}
		for ch := n.first; ch != nil; ch = ch.next {
			walk(ch)
		}
	}
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&flagAbsolute != 0 && ch.leaving != 1 {
			continue
		}
		walk(ch)
		ch.updateWorld()
	}
	for i := range rt.hits {
		if rt.hits[i].st.shiftSeq == seq {
			rt.hits[i].r.X += dx
			rt.hits[i].r.Y += dy
		}
	}
}

// rehoverRepaint refreshes hover and cursor after a repaintFrame scroll
// shifted elements under a stationary pointer, scheduling a full frame only
// when an element observing Hovered entered or left under the pointer.
func (rt *engine) rehoverRepaint() {
	if rt.pressed != nil || rt.scrollDrag.st != nil {
		return
	}
	chain := rt.chain[:0]
	if rt.pointerIn {
		chain = rt.appendHitChain(chain, rt.pointerX, rt.pointerY)
	}
	changed := len(chain) != len(rt.hover)
	if !changed {
		for i := range chain {
			if chain[i] != rt.hover[i] {
				changed = true
				break
			}
		}
	}
	if !changed {
		rt.chain = chain[:0]
		return
	}
	old := rt.hover
	need := rt.watchHover(chain) || rt.watchHover(old)
	rt.hover = chain
	rt.chain = old[:0]
	rt.updateCursor()
	if need {
		rt.animating = true
	}
}
