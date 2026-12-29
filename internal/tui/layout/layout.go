// Package layout provides a lightweight rectangular hit-zone [Registry] for
// Bubble Tea v2 mouse click, double-click, hover, drag, and scroll-under-cursor
// interactions.
package layout

// Rect describes an axis-aligned rectangle in terminal cell coordinates.
type Rect struct {
	X int
	Y int
	W int
	H int
}

// Contains reports whether terminal cell (x, y) lies inside r.
func (r Rect) Contains(x, y int) bool {
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Zone binds an identifier to a rendered [Rect].
type Zone struct {
	ID   string
	Rect Rect
}

// Registry records clickable, hoverable, and scrollable [Zone]s in paint order.
// Hit-testing walks zones in reverse so the topmost overlay or modal wins.
type Registry struct {
	zones []Zone
}

// NewRegistry returns an empty [Registry].
func NewRegistry() *Registry {
	return &Registry{}
}

// Reset clears all recorded [Zone]s before a new render pass.
func (r *Registry) Reset() {
	r.zones = r.zones[:0]
}

// Register appends a [Zone] to the registry. Empty IDs or non-positive rects are ignored.
func (r *Registry) Register(id string, rect Rect) {
	if id == "" || rect.W <= 0 || rect.H <= 0 {
		return
	}
	r.zones = append(r.zones, Zone{ID: id, Rect: rect})
}

// Hit returns the ID of the topmost [Zone] containing (x, y), if any.
func (r *Registry) Hit(x, y int) (string, bool) {
	for i := len(r.zones) - 1; i >= 0; i-- {
		if r.zones[i].Rect.Contains(x, y) {
			return r.zones[i].ID, true
		}
	}
	return "", false
}
