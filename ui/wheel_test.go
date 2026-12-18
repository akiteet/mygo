package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

func TestWheelGlides(t *testing.T) {
	var s ScrollState
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().TrackScroll(&s).Children(func() {
			coreBox(c).Height(1000).Shrink(0)
		})
	}, 200, 200)
	tt.Move(100, 100)
	// A notch of a wheel glides there, as browsers scroll it.
	tt.Wheel(100, 100, 0, 100)
	tt.Frame()
	if s.Y != 0 {
		t.Errorf("a notch scrolled at once, to %v", s.Y)
	}
	tt.Advance(50 * time.Millisecond)
	if s.Y <= 0 || s.Y >= 100 {
		t.Errorf("a notch on its way: at %v", s.Y)
	}
	// Notches on the way add up.
	tt.Wheel(100, 100, 0, 100)
	tt.Advance(time.Second)
	if s.Y != 200 || tt.FramePending() {
		t.Errorf("after two notches: at %v, frames pending %v", s.Y, tt.FramePending())
	}
	// Past the end, they stop there.
	for range 10 {
		tt.Wheel(100, 100, 0, 100)
	}
	tt.Advance(time.Second)
	if s.Y != 800 {
		t.Errorf("past the end: at %v", s.Y)
	}
	// The app setting the offset takes over.
	tt.Wheel(100, 100, 0, -100)
	tt.Advance(50 * time.Millisecond)
	s.Y = 10
	tt.Advance(time.Second)
	if s.Y != 10 {
		t.Errorf("set to 10 on the way: at %v", s.Y)
	}
	// A touchpad scrolls at once.
	tt.Scroll(100, 100, 0, 30)
	if s.Y != 40 {
		t.Errorf("a touchpad scrolled to %v", s.Y)
	}
}

func TestWheelMomentumReachesInput(t *testing.T) {
	var got InputEvent
	tt := coreNewTester(func(c *context) {
		coreBox(c).Fill().HandleInput(func(ev InputEvent) bool {
			got = ev
			return true
		})
	}, 200, 200)
	tt.Move(100, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: -40, Precise: true, Momentum: true})
	if got.Kind != InputScroll || !got.Precise || !got.Momentum {
		t.Errorf("input got kind %v, precise %v, momentum %v; want InputScroll, true, true", got.Kind, got.Precise, got.Momentum)
	}
}

func TestWheelReducedMotion(t *testing.T) {
	var s ScrollState
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().TrackScroll(&s).Children(func() {
			coreBox(c).Height(1000).Shrink(0)
		})
	}, 200, 200)
	tt.SetPreferences(Preferences{ReduceMotion: true, TextScale: 1})
	tt.Move(100, 100)
	tt.Wheel(100, 100, 0, 100)
	if s.Y != 100 {
		t.Errorf("with less motion, a notch scrolled to %v", s.Y)
	}
}

func TestWheelInnerAtEnd(t *testing.T) {
	var outer, inner ScrollState
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().TrackScroll(&outer).Children(func() {
			coreScroll(c).Height(100).Shrink(0).TrackScroll(&inner).Children(func() {
				coreBox(c).Height(150).Shrink(0)
			})
			coreBox(c).Height(1000).Shrink(0)
		})
	}, 200, 200)
	tt.Move(100, 50)
	// The inner container takes the notches it has room for, the outer
	// the next.
	tt.Wheel(100, 50, 0, 40)
	tt.Wheel(100, 50, 0, 40)
	tt.Advance(time.Second)
	if inner.Y != 50 || outer.Y != 0 {
		t.Errorf("two notches: inner at %v, outer at %v", inner.Y, outer.Y)
	}
	tt.Wheel(100, 50, 0, 40)
	tt.Advance(time.Second)
	if inner.Y != 50 || outer.Y != 40 {
		t.Errorf("three notches: inner at %v, outer at %v", inner.Y, outer.Y)
	}
}

// The app scrolling a List, or an element coming into view, takes over
// from the notches of a wheel on their way, as setting a ScrollState does.
func TestWheelListScrollTakesOver(t *testing.T) {
	var s ListState
	tt := coreNewTester(func(c *context) {
		coreList(c, &s, 200, func(i int) { coreBox(c).Height(20) }).Fill()
	}, 200, 200)
	offset := func() float64 { return tt.rt.states[tt.rt.c.root.first.id].scrollY }
	tt.Move(100, 100)
	tt.Wheel(100, 100, 0, 300)
	tt.Advance(30 * time.Millisecond)
	if offset() <= 0 {
		t.Fatalf("a notch on its way: at %v", offset())
	}
	s.ScrollTo(0, Start)
	tt.Advance(time.Second)
	if offset() != 0 {
		t.Errorf("ScrollTo(0) on the way: at %v", offset())
	}
	// A notch after the app's ScrollTo glides as usual.
	tt.Wheel(100, 100, 0, 100)
	tt.Advance(time.Second)
	if math.Abs(offset()-100) > 0.01 {
		t.Errorf("a notch after ScrollTo: at %v", offset())
	}
	tt.Wheel(100, 100, 0, -100)
	tt.Advance(30 * time.Millisecond)
	s.ScrollToEnd()
	tt.Advance(time.Second)
	if end := float64(200*20 - 200); math.Abs(offset()-end) > 0.01 {
		t.Errorf("ScrollToEnd on the way up: at %v, want %v", offset(), end)
	}
}

func TestWheelRevealTakesOver(t *testing.T) {
	reveal := false
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().Children(func() {
			for i := range 50 {
				e := coreBox(c).Height(40).Shrink(0)
				if i == 0 && reveal {
					e.ScrollIntoView()
				}
			}
		})
	}, 200, 200)
	offset := func() float64 { return tt.rt.states[tt.rt.c.root.first.id].scrollY }
	tt.Move(100, 100)
	tt.Wheel(100, 100, 0, 400)
	tt.Advance(30 * time.Millisecond)
	if offset() <= 0 {
		t.Fatalf("a notch on its way: at %v", offset())
	}
	reveal = true
	tt.Frame()
	reveal = false
	tt.Advance(time.Second)
	if offset() != 0 {
		t.Errorf("the first box brought into view on the way: at %v", offset())
	}
}

func TestWheelSpringPreservesVelocityOnRetarget(t *testing.T) {
	var s ScrollState
	tt := newRepaintTester(func(c *context) {
		coreScroll(c).Fill().TrackScroll(&s).Children(func() {
			coreBox(c).Height(2000).Shrink(0)
		})
	})
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 50, DY: 100})
	tt.frame(0)
	tt.frame(30 * time.Millisecond)
	st := tt.rt.states[tt.rt.c.root.first.id]
	if st.wheel == nil || st.wheel.y.velocity <= 0 {
		t.Fatalf("expected positive velocity mid-glide, got %+v", st.wheel)
	}
	vBefore := st.wheel.y.velocity
	// Second notch mid-glide preserves existing spring velocity rather than resetting to 0.
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 50, DY: 100})
	vAfter := st.wheel.y.velocity
	if vAfter < vBefore*0.9 {
		t.Errorf("velocity dropped on retarget: before %v, after %v", vBefore, vAfter)
	}
	// Settle completely at 200 without overshoot (critically damped).
	for range 40 {
		tt.frame(16 * time.Millisecond)
		if s.Y > 200.01 {
			t.Fatalf("critically-damped spring overshot target 200: %v", s.Y)
		}
		if st.wheel == nil {
			break
		}
	}
	if s.Y != 200 {
		t.Errorf("settled at %v, want 200", s.Y)
	}
}

func TestWheelGlidesUseRepaintFrameAndPreserveHover(t *testing.T) {
	hoveredBtn := false
	tt := newRepaintTester(func(c *context) {
		coreScroll(c).Fill().Children(func() {
			coreBox(c).Height(120).Shrink(0)
			b := coreButton(c, "Target").Height(40).Shrink(0)
			hoveredBtn = b.Hovered()
			coreBox(c).Height(800).Shrink(0)
		})
	})
	// Pointer at (50, 50) is over the top spacer, above the button (at y=120..160).
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 50, Y: 50})
	tt.frame(0)
	if hoveredBtn {
		t.Fatal("button hovered before scrolling")
	}
	// Wheel down by 40 DIPs (button moves to y=80..120, still below pointer):
	// glide ticks must run on repaintFrame without rebuilding the view.
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DY: 40})
	tt.frame(0)
	builds := tt.builds
	repaints := 0
	for range 20 {
		built, more := tt.frame(16 * time.Millisecond)
		if !built {
			repaints++
		}
		if !more {
			break
		}
	}
	if repaints == 0 || tt.builds != builds {
		t.Errorf("expected repaintFrame-only wheel glide: repaints=%d, extra builds=%d", repaints, tt.builds-builds)
	}
	// Wheel down by another 50 DIPs (total 90 -> button moves to y=30..70 under pointer at y=50):
	// hit-testing updates during repaintFrame and triggers hover on the button.
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DY: 50})
	tt.frame(0)
	for range 30 {
		_, more := tt.frame(16 * time.Millisecond)
		if !more {
			break
		}
	}
	if !hoveredBtn {
		t.Error("button scrolled under stationary pointer was not hovered")
	}
}

func TestWheelListRepaintWithinOverscanAndRebuildsBeyond(t *testing.T) {
	var ls ListState
	tt := newRepaintTester(func(c *context) {
		coreList(c, &ls, 200, func(i int) {
			coreBox(c).Height(40).Children(func() {
				coreTextf(c, "row-%d", i)
			})
		}).Fill()
	})
	// Viewport is 100px high, rows are 40px high, overscan is 2 rows (80px).
	// A 60px wheel glide stays inside overscan and uses repaintFrame during motion.
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 50, DY: 60})
	tt.frame(0)
	builds := tt.builds
	repaints := 0
	for range 20 {
		built, more := tt.frame(16 * time.Millisecond)
		if !built {
			repaints++
		}
		if !more {
			break
		}
	}
	if repaints == 0 {
		t.Errorf("expected at least one repaintFrame within List overscan, got 0 (builds=%d)", tt.builds-builds)
	}
	// A large 400px scroll crosses overscan and builds new rows cleanly.
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 50, DY: 400})
	tt.frame(0)
	for range 30 {
		_, more := tt.frame(16 * time.Millisecond)
		if !more {
			break
		}
	}
	if !tt.HasText("row-12") {
		t.Errorf("virtualized List did not build newly scrolled-in row-12; texts=%v", tt.Texts())
	}
}

func TestColorOnlyTransitionUsesRepaintFrame(t *testing.T) {
	bg := RGB(0, 0, 255)
	tt := newRepaintTester(func(c *context) {
		coreBox(c).Size(60, 60).Background(bg).Transition(ElementTransition{
			Colors:   true,
			Duration: 100 * time.Millisecond,
			Ease:     Linear,
		})
	})
	bg = RGB(255, 0, 0)
	tt.rt.changed()
	if built, more := tt.frame(0); !built || !more {
		t.Fatalf("initial change: built=%v more=%v", built, more)
	}
	builds := tt.builds
	built, more := tt.frame(50 * time.Millisecond)
	if built || !more || tt.builds != builds {
		t.Fatalf("mid-fade should use repaintFrame: built=%v more=%v extraBuilds=%d", built, more, tt.builds-builds)
	}
	p := tt.Image().RGBAAt(30, 30)
	if p.R < 110 || p.R > 145 || p.B < 110 || p.B > 145 {
		t.Errorf("mid-fade color %v, want purple (~128,0,128)", p)
	}
	built, more = tt.frame(60 * time.Millisecond)
	if built || more || tt.builds != builds {
		t.Fatalf("settle frame should finish in repaintFrame: built=%v more=%v extraBuilds=%d", built, more, tt.builds-builds)
	}
	p = tt.Image().RGBAAt(30, 30)
	if p.R != 255 || p.B != 0 {
		t.Errorf("settled color %v, want pure red", p)
	}
}
