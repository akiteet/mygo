package editor

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// DiffBars draws clean, solid 3px bars for both additions and deletions (no
// alternating zebra teeth), and diffColors are cached per theme palette.
func TestDiffBarsSolidAndCachedColors(t *testing.T) {
	d := &DiffState{
		Old:             NewBuffer("a\nb\nc\n"),
		New:             NewBuffer("a\nX\nc\n"),
		Layout:          DiffSplit,
		ExpandUnchanged: true,
		Indicators:      DiffBars,
	}
	tt := ui.NewTester(func(c *ui.Context) { DiffView(c, d).Fill() }, 600, 300)
	tt.Frame()
	ed0 := &d.eds[0]
	lh := ed0.view.lineHeight
	// Sample every pixel vertically down the 3px deletion bar on line 1 (deleted "b").
	img := tt.Image()
	dc := ed0.diffColors()
	y0 := int(ed0.r.Y+lh) + 1
	y1 := int(ed0.r.Y+2*lh) - 1
	for y := y0; y < y1; y++ {
		c := img.RGBAAt(int(ed0.r.X)+1, y)
		if c.R != dc.deleted.R || c.G != dc.deleted.G || c.B != dc.deleted.B {
			t.Fatalf("deletion bar at y=%d is %v, want solid %v", y, c, dc.deleted)
		}
	}
	// Verify diffColors cache hit and invalidation on theme change.
	if !ed0.diffKey.valid {
		t.Fatal("diffColors cache not populated")
	}
	orig := ed0.diffCache
	if got := ed0.diffColors(); got != orig {
		t.Fatalf("cached diffColors mismatch: %+v vs %+v", got, orig)
	}
	ed0.theme.Deleted = ui.RGB(200, 50, 50)
	if got := ed0.diffColors(); got.deleted != ed0.theme.Deleted {
		t.Fatalf("diffColors cache did not invalidate on theme change: %+v", got)
	}
}

// Mouse wheel notches in an editor glide smoothly via a velocity-preserving
// spring, while precise trackpad scrolling and ReduceMotion stay immediate.
func TestEditorSmoothWheelScroll(t *testing.T) {
	var sb strings.Builder
	for i := range 200 {
		sb.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	st := &State{Buffer: NewBuffer(sb.String())}
	tt := ui.NewTester(func(c *ui.Context) { View(c, st).Fill() }, 600, 300)
	tt.Frame()
	// Mouse wheel notch glides smoothly instead of jumping instantaneously.
	tt.Wheel(300, 150, 0, 100)
	if st.ScrollY() != 0 {
		t.Fatalf("wheel notch jumped immediately to %v", st.ScrollY())
	}
	tt.Advance(50 * time.Millisecond)
	mid := st.ScrollY()
	if mid <= 0 || mid >= 100 {
		t.Fatalf("expected partial smooth scroll at 50ms, got %v", mid)
	}
	// Second notch adds smoothly without losing momentum.
	tt.Wheel(300, 150, 0, 100)
	tt.Advance(time.Second)
	if y := st.ScrollY(); y < 199.5 || y > 200.5 {
		t.Fatalf("after two notches settled at %v, want 200", y)
	}
	// Precise trackpad scroll is direct and immediate.
	tt.Scroll(300, 150, 0, 40)
	if y := st.ScrollY(); y < 239.5 || y > 240.5 {
		t.Fatalf("precise scroll moved to %v, want 240", y)
	}
	// ReduceMotion disables smooth glide.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	tt.Frame()
	tt.Wheel(300, 150, 0, 50)
	if y := st.ScrollY(); y < 289.5 || y > 290.5 {
		t.Fatalf("ReduceMotion wheel moved to %v, want 290", y)
	}
}

// Split DiffView smoothly scrolls both sides in lockstep and keeps separators
// aligned with live scrollY on the exact same frame (no 1-frame lag).
func TestDiffViewSmoothScrollAndLiveSeparators(t *testing.T) {
	var oldS, newS strings.Builder
	for i := range 200 {
		line := "line " + strconv.Itoa(i)
		oldS.WriteString(line + "\n")
		if i == 10 || i == 100 || i == 180 {
			newS.WriteString("changed " + strconv.Itoa(i) + "\n")
		} else {
			newS.WriteString(line + "\n")
		}
	}
	d := &DiffState{Old: NewBuffer(oldS.String()), New: NewBuffer(newS.String()), Layout: DiffSplit}
	tt := ui.NewTester(func(c *ui.Context) { DiffView(c, d).Fill() }, 800, 300)
	tt.Frame()
	tt.Frame()
	// Find the separator text before scrolling.
	var sepLabel string
	for _, s := range tt.Texts() {
		if strings.Contains(s, "unmodified lines") {
			sepLabel = s
			break
		}
	}
	if sepLabel == "" {
		t.Fatalf("no separator found in %v", tt.Texts())
	}
	r0, ok := tt.Find(sepLabel)
	if !ok {
		t.Fatalf("separator %q not found", sepLabel)
	}
	// Wheel down smoothly: both editors move in lockstep and separator moves
	// by the exact live scrollY delta with zero 1-frame lag.
	tt.Wheel(600, 150, 0, 120)
	tt.Advance(50 * time.Millisecond)
	y0, y1 := d.eds[0].scrollY, d.eds[1].scrollY
	if y0 <= 0 || y0 >= 120 || y0 != y1 {
		t.Fatalf("split diff smooth scroll mid-glide: old=%v new=%v", y0, y1)
	}
	if d.built.scroll != y1 {
		t.Fatalf("separator built for stale scroll %v, live scroll is %v", d.built.scroll, y1)
	}
	if r1, ok := tt.Find(sepLabel); ok {
		gotDelta := float64(r0.Y - r1.Y)
		if diff := gotDelta - y1; diff < -1.0 || diff > 1.0 {
			t.Errorf("separator lagged behind live scroll: moved %v, scrollY=%v", gotDelta, y1)
		}
	}
	tt.Advance(time.Second)
	if d.eds[0].scrollY < 119.5 || d.eds[1].scrollY != d.eds[0].scrollY {
		t.Fatalf("split diff settled at old=%v new=%v, want ~120", d.eds[0].scrollY, d.eds[1].scrollY)
	}
}
