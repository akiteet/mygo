package ui

import (
	"reflect"
	"testing"
	"time"
)

func TestTextRangeInlineObjectsMergeAndKey(t *testing.T) {
	edA := &editor{ranges: []TextRange{
		{Start: 2, End: 3, ObjectWidth: 72, ObjectHeight: 16, ObjectDescent: 4, Atomic: true},
	}}
	edB := &editor{ranges: []TextRange{
		{Start: 2, End: 3, ObjectWidth: 120, ObjectHeight: 16, ObjectDescent: 4, Atomic: true},
	}}
	keyA := edA.rangeKey(0, 6)
	keyB := edB.rangeKey(0, 6)
	if keyA == "" || keyB == "" || keyA == keyB {
		t.Fatalf("expected distinct non-empty rangeKeys for different ObjectWidth: keyA=%q keyB=%q", keyA, keyB)
	}

	// Overlapping style + object ranges preserve both style and object metrics,
	// while adjacent objects of different widths stay separate.
	edMerge := &editor{ranges: []TextRange{
		{Start: 0, End: 4, Color: RGB(10, 20, 30)},
		{Start: 1, End: 2, ObjectWidth: 64, ObjectHeight: 14, ObjectDescent: 4},
		{Start: 2, End: 3, ObjectWidth: 96, ObjectHeight: 14, ObjectDescent: 4},
	}}
	edMerge.sortRanges()
	want := []TextRange{
		{Start: 0, End: 1, Color: RGB(10, 20, 30)},
		{Start: 1, End: 2, Color: RGB(10, 20, 30), ObjectWidth: 64, ObjectHeight: 14, ObjectDescent: 4},
		{Start: 2, End: 3, Color: RGB(10, 20, 30), ObjectWidth: 96, ObjectHeight: 14, ObjectDescent: 4},
		{Start: 3, End: 4, Color: RGB(10, 20, 30)},
	}
	if !reflect.DeepEqual(edMerge.ranges, want) {
		t.Fatalf("merged ranges = %+v, want %+v", edMerge.ranges, want)
	}
}

func TestTextAreaInlineObjectsDrawEditWrapAndIME(t *testing.T) {
	const objRune = '\uFFFC'
	type drawnObj struct {
		at int
		r  Rect
	}

	var draft string
	var area *node
	var drawn []drawnObj
	var width float32 = 320

	rangesFor := func(s string) []TextRange {
		var out []TextRange
		i := 0
		for _, r := range s {
			if r == objRune {
				out = append(out, TextRange{
					Start:         i,
					End:           i + 1,
					ObjectWidth:   84,
					ObjectHeight:  16,
					ObjectDescent: 4,
					Atomic:        true,
				})
			}
			i++
		}
		return out
	}

	draft = "hi " + string(objRune) + " ok\nnext " + string(objRune) + "!"
	tt := coreNewTester(func(c *context) {
		drawn = drawn[:0]
		area = coreTextAreaBase(c, &draft).
			Width(width).
			Lines(1, 8).
			FontSize(14).
			Label("Composer").
			AutoFocus()
		area.TextRanges(rangesFor(draft)...)
		area.DrawObjects(func(p *Painter, at int, r Rect) {
			drawn = append(drawn, drawnObj{at: at, r: r})
			p.Fill(r, RGB(200, 100, 60), 6)
		})
	}, 420, 260)
	defer tt.rt.close()

	tt.Frame()

	// Paragraph 0: "hi \uFFFC ok" (object at rune 3).
	// Paragraph 1: "next \uFFFC!" (para 0 has 7 runes + '\n' = 8; "next " = 5 -> object at rune 13).
	if len(drawn) != 2 {
		t.Fatalf("expected 2 drawn inline objects, got %+v", drawn)
	}
	if drawn[0].at != 3 || drawn[1].at != 13 {
		t.Fatalf("drawn object global rune indices = (%d, %d), want (3, 13)", drawn[0].at, drawn[1].at)
	}
	for idx, d := range drawn {
		if d.r.W < 83 || d.r.W > 85 || d.r.H < 19 || d.r.H > 21 {
			t.Fatalf("object %d rect = %+v, want ~84x20", idx, d.r)
		}
	}
	if drawn[1].r.Y <= drawn[0].r.Y {
		t.Fatalf("second paragraph object should be below first: %+v vs %+v", drawn[0].r, drawn[1].r)
	}

	// Caret navigation before/after object at rune 3, plus Shift+Left/Right selection.
	area.SetTextSelection(4, 4)
	tt.Frame()
	tt.Key(0, KeyLeft)
	tt.Frame()
	if a, b := area.TextSelection(); a != 3 || b != 3 {
		t.Fatalf("Left across inline object: got (%d, %d), want (3, 3)", a, b)
	}
	tt.Key(0, KeyRight)
	tt.Frame()
	if a, b := area.TextSelection(); a != 4 || b != 4 {
		t.Fatalf("Right across inline object: got (%d, %d), want (4, 4)", a, b)
	}
	tt.Key(Shift, KeyLeft)
	tt.Frame()
	if a, b := area.TextSelection(); a != 3 || b != 4 {
		t.Fatalf("Shift+Left across inline object: got (%d, %d), want (3, 4)", a, b)
	}

	// Click left edge vs right edge of first inline object places caret before (3) or after (4).
	obj0 := drawn[0].r
	ed := area.st.editor
	ed.press(obj0.X-area.x+4, obj0.Y-area.y+obj0.H/2, 1, 0)
	ed.release()
	if a, b := ed.selection(); a != 3 || b != 3 {
		t.Fatalf("click left side of object: got (%d, %d), want (3, 3)", a, b)
	}
	ed.press(obj0.X-area.x+obj0.W-4, obj0.Y-area.y+obj0.H/2, 1, 0)
	ed.release()
	if a, b := ed.selection(); a != 4 || b != 4 {
		t.Fatalf("click right side of object: got (%d, %d), want (4, 4)", a, b)
	}

	// Type before the first object: object moves to rune 4 and shifts right.
	prevX := obj0.X
	area.SetTextSelection(3, 3)
	tt.Frame()
	tt.Type("A")
	tt.Frame()
	if draft != "hi A"+string(objRune)+" ok\nnext "+string(objRune)+"!" {
		t.Fatalf("draft after typing before object = %q", draft)
	}
	if len(drawn) != 2 || drawn[0].at != 4 || drawn[0].r.X <= prevX {
		t.Fatalf("object after typing before it = %+v (prevX=%v)", drawn, prevX)
	}

	// IME composition directly before the first object: DrawObjects must still
	// report global buffer index 4 (not shifted by preedit runes) while shifting X right.
	xBeforeIME := drawn[0].r.X
	area.SetTextSelection(4, 4)
	tt.Frame()
	ed.client.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	tt.Frame()
	if len(drawn) != 2 || drawn[0].at != 4 || drawn[1].at != 14 {
		t.Fatalf("drawn object indices during IME = %+v, want (4, 14)", drawn)
	}
	if drawn[0].r.X <= xBeforeIME {
		t.Fatalf("expected object X to shift right during IME preedit: before=%v during=%v", xBeforeIME, drawn[0].r.X)
	}
	ed.client.SetMarkedText(nil, "", TextInputRange{})
	tt.Frame()

	// Backspace right after the first object deletes it atomically; Undo restores it.
	area.SetTextSelection(5, 5)
	tt.Frame()
	tt.Key(0, KeyBackspace)
	tt.Frame()
	if draft != "hi A ok\nnext "+string(objRune)+"!" {
		t.Fatalf("draft after Backspace on inline object = %q", draft)
	}
	if len(drawn) != 1 || drawn[0].at != 13 {
		t.Fatalf("expected 1 remaining object at 13, got %+v", drawn)
	}
	tt.Key(Cmd, KeyZ)
	tt.Frame()
	if draft != "hi A"+string(objRune)+" ok\nnext "+string(objRune)+"!" {
		t.Fatalf("draft after Undo = %q", draft)
	}
	if len(drawn) != 2 || drawn[0].at != 4 {
		t.Fatalf("expected Undo to restore inline object at 4, got %+v", drawn)
	}

	// Delete right before the first object deletes it atomically.
	area.SetTextSelection(4, 4)
	tt.Frame()
	tt.Key(0, KeyDelete)
	tt.Frame()
	if draft != "hi A ok\nnext "+string(objRune)+"!" {
		t.Fatalf("draft after Delete on inline object = %q", draft)
	}

	// Narrow width causes line wrap around wide inline object, growing Lines(1, 8) height.
	draft = "hello world " + string(objRune) + " tail"
	width = 320
	tt.Frame()
	wideH := area.h
	width = 110
	tt.Frame()
	narrowH := area.h
	if narrowH <= wideH {
		t.Fatalf("expected narrow TextArea to wrap inline object and grow height: wideH=%v narrowH=%v", wideH, narrowH)
	}
}

func TestTextInputSingleLineInlineObjectsAndPassword(t *testing.T) {
	const objRune = '\uFFFC'
	draft := "a" + string(objRune) + "b"
	password := false
	var input *node
	var drawnAt []int
	var drawnRects []Rect

	tt := coreNewTester(func(c *context) {
		drawnAt = drawnAt[:0]
		drawnRects = drawnRects[:0]
		input = coreTextInputBase(c, &draft).Width(240).FontSize(14).AutoFocus()
		if password {
			input.Password()
		}
		input.TextRanges(TextRange{
			Start:         1,
			End:           2,
			ObjectWidth:   50,
			ObjectHeight:  14,
			ObjectDescent: 4,
			Atomic:        true,
		})
		input.DrawObjects(func(p *Painter, at int, r Rect) {
			drawnAt = append(drawnAt, at)
			drawnRects = append(drawnRects, r)
		})
	}, 300, 100)
	defer tt.rt.close()

	tt.Frame()
	if len(drawnAt) != 1 || drawnAt[0] != 1 || drawnRects[0].W < 49 || drawnRects[0].W > 51 {
		t.Fatalf("single-line inline object = at:%v rects:%+v", drawnAt, drawnRects)
	}

	// IME composition before object keeps global index 1.
	input.SetTextSelection(1, 1)
	tt.Frame()
	xBefore := drawnRects[0].X
	input.st.editor.client.SetMarkedText(nil, "xyz", TextInputRange{Start: 3, End: 3})
	tt.Frame()
	if len(drawnAt) != 1 || drawnAt[0] != 1 || drawnRects[0].X <= xBefore {
		t.Fatalf("single-line IME inline object = at:%v rects:%+v (xBefore=%v)", drawnAt, drawnRects, xBefore)
	}
	input.st.editor.client.UnmarkText()

	// Password mode draws no inline objects.
	password = true
	tt.Frame()
	if len(drawnAt) != 0 {
		t.Fatalf("expected no inline objects drawn in password mode, got %v", drawnAt)
	}
}

func TestTextAreaInlineObjectsClickAndTypePreservesObjects(t *testing.T) {
	const objRune = '\uFFFC'
	widths := []float32{120, 96}
	draft := string(objRune) + string(objRune)
	showRanges := true
	var area *node
	var drawnAt []int

	tt := coreNewTester(func(c *context) {
		drawnAt = drawnAt[:0]
		area = coreTextAreaBase(c, &draft).
			Width(420).
			Lines(1, 4).
			FontSize(14).
			AutoFocus()
		if showRanges {
			var ranges []TextRange
			idx, obj := 0, 0
			for _, r := range draft {
				if r == objRune {
					w := float32(96)
					if obj < len(widths) {
						w = widths[obj]
					}
					obj++
					ranges = append(ranges, TextRange{
						Start:         idx,
						End:           idx + 1,
						ObjectWidth:   w,
						ObjectHeight:  17,
						ObjectDescent: 5,
						Atomic:        true,
					})
				}
				idx++
			}
			area.TextRanges(ranges...)
		}
		area.DrawObjects(func(p *Painter, at int, r Rect) {
			drawnAt = append(drawnAt, at)
		})
	}, 520, 180)
	defer tt.rt.close()

	tt.Frame()
	if len(drawnAt) != 2 || drawnAt[0] != 0 || drawnAt[1] != 1 {
		t.Fatalf("initial drawn objects = %v, want [0 1]", drawnAt)
	}

	// Single clicks across both wide inline objects must collapse the caret
	// without dragging a selection across bare U+FFFC glyphs during settle().
	ox, oy := area.x+area.st.editor.originX, area.y+area.st.editor.originY+10
	cases := []struct {
		dx   float32
		want int
	}{
		{dx: 3, want: 0},
		{dx: 15, want: 0},
		{dx: 40, want: 0},
		{dx: 80, want: 1},
		{dx: 110, want: 1},
		{dx: 140, want: 1},
		{dx: 185, want: 2},
		{dx: 260, want: 2},
	}
	for _, tc := range cases {
		tt.Advance(time.Second)
		tt.ClickAt(ox+tc.dx, oy)
		a, b := area.TextSelection()
		if a != tc.want || b != tc.want {
			t.Fatalf("ClickAt dx=%v selected (%d, %d), want collapsed (%d, %d)", tc.dx, a, b, tc.want, tc.want)
		}
	}

	// Clicking left half of card 0 (dx=40) and typing must insert before both cards.
	tt.Advance(time.Second)
	tt.ClickAt(ox+40, oy)
	tt.Type("你好")
	tt.Frame()
	if draft != "你好"+string(objRune)+string(objRune) || len(drawnAt) != 2 || drawnAt[0] != 2 || drawnAt[1] != 3 {
		t.Fatalf("after click dx=40 + type: draft=%q drawnAt=%v", draft, drawnAt)
	}

	// Reset and click right half of card 0 (dx=80): typing must insert between cards.
	draft = string(objRune) + string(objRune)
	tt.Frame()
	tt.Advance(time.Second)
	tt.ClickAt(ox+80, oy)
	tt.Type("中")
	tt.Frame()
	if draft != string(objRune)+"中"+string(objRune) || len(drawnAt) != 2 || drawnAt[0] != 0 || drawnAt[1] != 2 {
		t.Fatalf("after click dx=80 + type: draft=%q drawnAt=%v", draft, drawnAt)
	}

	// Stopping TextRanges clears inline objects cleanly on the next frame.
	showRanges = false
	tt.Frame()
	if len(drawnAt) != 0 {
		t.Fatalf("expected 0 drawn objects when TextRanges omitted, got %v", drawnAt)
	}

	// External text replacement clears shown ranges cleanly with no stale objects.
	showRanges = true
	draft = string(objRune) + string(objRune)
	tt.Frame()
	draft = "plain"
	tt.Frame()
	tt.Advance(time.Second)
	tt.ClickAt(ox+20, oy)
	tt.Frame()
	if len(drawnAt) != 0 || draft != "plain" {
		t.Fatalf("expected clean state after external replace: draft=%q drawnAt=%v", draft, drawnAt)
	}
}

func TestTextAreaBufferInlineObjectsClickAndTypePreservesObjects(t *testing.T) {
	const objRune = '\uFFFC'
	buf := NewTextBuffer(string(objRune) + string(objRune))
	var area *node
	var drawnAt []int

	tt := coreNewTester(func(c *context) {
		drawnAt = drawnAt[:0]
		area = coreTextAreaBufferBase(c, buf).
			Width(420).
			Lines(1, 4).
			FontSize(14).
			AutoFocus()
		s := buf.String()
		var ranges []TextRange
		idx := 0
		for _, r := range s {
			if r == objRune {
				ranges = append(ranges, TextRange{
					Start:         idx,
					End:           idx + 1,
					ObjectWidth:   120,
					ObjectHeight:  17,
					ObjectDescent: 5,
					Atomic:        true,
				})
			}
			idx++
		}
		area.TextRanges(ranges...)
		area.DrawObjects(func(p *Painter, at int, r Rect) {
			drawnAt = append(drawnAt, at)
		})
	}, 520, 180)
	defer tt.rt.close()

	tt.Frame()
	ox, oy := area.x+area.st.editor.originX, area.y+area.st.editor.originY+10
	tt.Advance(time.Second)
	tt.ClickAt(ox+40, oy)
	if a, b := area.TextSelection(); a != 0 || b != 0 {
		t.Fatalf("buffer ClickAt dx=40 selected (%d, %d), want (0, 0)", a, b)
	}
	tt.Type("前")
	tt.Frame()
	if got := buf.String(); got != "前"+string(objRune)+string(objRune) || len(drawnAt) != 2 || drawnAt[0] != 1 || drawnAt[1] != 2 {
		t.Fatalf("buffer after click dx=40 + type: buf=%q drawnAt=%v", got, drawnAt)
	}
}
