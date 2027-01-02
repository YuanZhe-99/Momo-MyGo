package gui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// onlineWheelTester nests a row of clickable items inside a scrolling page.
func onlineWheelTester(t *testing.T) (*ui.Tester, *ui.ScrollState, *ui.ScrollState) {
	t.Helper()
	row, page := ui.NewScrollState(), ui.NewScrollState()
	w := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(page).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			onlineWheel(ui.ScrollView().TrackScroll(row), row).Style(
				s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(120), s.NoShrink(true),
			).Children(func() {
				for range 4 {
					ui.Box().Style(s.Width(120), s.Height(100), s.NoShrink(true)).OnClick(func() { row.ScrollTo(80, 0) })
				}
			})
			ui.Box().Style(s.Height(600), s.NoShrink(true))
		})
	}, 240, 200)
	t.Cleanup(w.Close)
	return w, row, page
}

// TestOnlineWheelRouting checks the full input path, including native wheel
// glides on the parent when the row cannot move any farther.
func TestOnlineWheelRouting(t *testing.T) {
	w, row, page := onlineWheelTester(t)
	p := ui.Point{X: 100, Y: 40}
	for _, step := range []struct {
		dy, x, y float32
	}{
		{40, 40, 0},
		{-10, 30, 0},
		{300, 240, 0},
		{20, 240, 20},
		{-300, 0, 20},
		{-20, 0, 0},
	} {
		w.Wheel(p, 0, step.dy, false, 0)
		w.Advance(time.Second)
		if row.X() != step.x || page.Y() != step.y {
			t.Fatalf("wheel %v moved row/page to %v/%v, want %v/%v", step.dy, row.X(), page.Y(), step.x, step.y)
		}
	}
	row.ScrollTo(50, 0)
	w.Wheel(p, 0, 10, false, 0)
	if row.X() != 60 {
		t.Fatalf("wheel lost pending scroll, row X %v", row.X())
	}
	w.Wheel(ui.Point{X: 100, Y: 160}, 0, 20, false, 0)
	w.Advance(time.Second)
	if row.X() != 60 || page.Y() != 20 {
		t.Fatalf("wheel outside row moved row/page to %v/%v", row.X(), page.Y())
	}
	w.Resize(600, 200)
	w.Wheel(p, 0, 40, false, 0)
	w.Advance(time.Second)
	if row.MaxX() != 0 || page.Y() != 60 {
		t.Fatalf("fitting row trapped wheel, max X %v, page Y %v", row.MaxX(), page.Y())
	}
}

// TestOnlineWheelModifiers checks that the row preserves native Shift scrolling
// and leaves modified gestures available to enclosing handlers.
func TestOnlineWheelModifiers(t *testing.T) {
	w, row, page := onlineWheelTester(t)
	p := ui.Point{X: 100, Y: 40}
	w.Wheel(p, 0, 20, false, ui.Shift)
	w.Advance(time.Second)
	w.Wheel(p, 0, 10, false, ui.Ctrl)
	w.Wheel(p, 0, 10, false, ui.Super)
	w.Advance(time.Second)
	if row.X() != 20 || page.Y() != 20 {
		t.Fatalf("modified wheels moved row/page to %v/%v", row.X(), page.Y())
	}
}

// TestOnlineWheelNativeInput protects native scrolling, clicks and arrow keys.
func TestOnlineWheelNativeInput(t *testing.T) {
	w, row, page := onlineWheelTester(t)
	p := ui.Point{X: 100, Y: 40}
	w.Scroll(p, 24, 2)
	if row.X() != 24 || page.Y() != 0 {
		t.Fatalf("touchpad moved row/page to %v/%v", row.X(), page.Y())
	}
	w.Key(0, ui.KeyRight)
	if row.X() <= 24 || page.Y() != 0 {
		t.Fatalf("right arrow moved row/page to %v/%v", row.X(), page.Y())
	}
	w.ClickAt(p)
	if row.X() != 80 {
		t.Fatalf("clicked control scrolled to %v", row.X())
	}
	w.FingerDown(p)
	w.FingerMove(ui.Point{X: 85, Y: 40}) // Cross the pan threshold before moving content.
	w.FingerMove(ui.Point{X: 50, Y: 40})
	w.FingerCancel()
	if row.X() <= 80 || page.Y() != 0 {
		t.Fatalf("horizontal swipe moved row/page to %v/%v", row.X(), page.Y())
	}
	x := row.X()
	w.FingerDown(p)
	w.FingerMove(ui.Point{X: 100, Y: 25})
	w.FingerMove(ui.Point{X: 100, Y: 10})
	w.FingerCancel()
	if row.X() != x || page.Y() <= 0 {
		t.Fatalf("vertical swipe moved row/page to %v/%v from %v/0", row.X(), page.Y(), x)
	}
}
