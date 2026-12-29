package layout

import "testing"

func TestRectContains(t *testing.T) {
	r := Rect{X: 10, Y: 5, W: 4, H: 2}
	if !r.Contains(10, 5) || !r.Contains(13, 6) {
		t.Fatal("expected boundary cells inside rect")
	}
	if r.Contains(14, 5) || r.Contains(10, 7) || r.Contains(9, 5) {
		t.Fatal("expected outside cells not to match")
	}
	if (Rect{X: 0, Y: 0, W: 0, H: 5}).Contains(0, 0) {
		t.Fatal("expected empty-width rect not to match")
	}
}

func TestRegistryZOrderAndReset(t *testing.T) {
	reg := NewRegistry()
	reg.Register("pane.list", Rect{X: 0, Y: 0, W: 40, H: 20})
	reg.Register("list.row.2", Rect{X: 2, Y: 4, W: 30, H: 1})
	reg.Register("modal.confirm", Rect{X: 10, Y: 2, W: 20, H: 10})

	if id, ok := reg.Hit(12, 4); !ok || id != "modal.confirm" {
		t.Fatalf("expected topmost modal.confirm, got (%q, %v)", id, ok)
	}
	if id, ok := reg.Hit(3, 4); !ok || id != "list.row.2" {
		t.Fatalf("expected list.row.2, got (%q, %v)", id, ok)
	}
	if id, ok := reg.Hit(1, 1); !ok || id != "pane.list" {
		t.Fatalf("expected pane.list, got (%q, %v)", id, ok)
	}
	if _, ok := reg.Hit(50, 50); ok {
		t.Fatal("expected miss outside all zones")
	}

	reg.Reset()
	if _, ok := reg.Hit(1, 1); ok {
		t.Fatal("expected empty registry after Reset")
	}
}
