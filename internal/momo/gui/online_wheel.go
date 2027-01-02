package gui

import "github.com/egoist/mygo/ui"

// onlineWheel turns vertical wheel notches into sideways movement in an
// Online row tracked by state. At either end the enclosing page gets the wheel.
func onlineWheel(row ui.Element, state *ui.ScrollState) ui.Element {
	return row.OnScroll(func(ev ui.ScrollEvent) bool {
		// MyGo also sends finger pans and touchpad gestures through OnScroll.
		// Leave those, horizontal input and modified wheels to native routing.
		if ev.Precise || ev.Mods != 0 || ev.DX != 0 || ev.DY == 0 {
			return false
		}
		// Several notches can arrive before the next frame publishes X.
		x, end := state.X(), state.MaxX()
		if target, _, pending := state.Target(); pending && !state.Scrolling() {
			x = min(max(target, 0), end)
		}
		next := min(max(x+ev.DY, 0), end)
		if next == x {
			return false
		}
		state.ScrollTo(next, 0)
		return true
	})
}
