package timeline

// These tests are the spec for the timeline. They expect this API:
//
//	// Timeline: a linear undo history with a fixed capacity.
//	func NewTimeline(size int, initial string) *Timeline // entries[0] = initial
//	func (t *Timeline) Current() string
//	func (t *Timeline) Add(entry string)          // drops the redo part, then appends
//	func (t *Timeline) Undo() (string, bool)      // false = nothing to undo
//	func (t *Timeline) Redo() (string, bool)      // false = nothing to redo
//
// Deciding WHEN to Add (a finished word, or a pause in typing) is the
// editor's job, not the timeline's: to the timeline everything is an Add.

import (
	"testing"
)

// ---- helpers ----

func undo(t *testing.T, tl *Timeline, want string) {
	t.Helper()
	got, ok := tl.Undo()
	if !ok || got != want {
		t.Fatalf("Undo() = %q, %v; want %q, true", got, ok, want)
	}
}

func redo(t *testing.T, tl *Timeline, want string) {
	t.Helper()
	got, ok := tl.Redo()
	if !ok || got != want {
		t.Fatalf("Redo() = %q, %v; want %q, true", got, ok, want)
	}
}

func cantUndo(t *testing.T, tl *Timeline) {
	t.Helper()
	if got, ok := tl.Undo(); ok {
		t.Fatalf("Undo() = %q, true; want nothing to undo", got)
	}
}

func cantRedo(t *testing.T, tl *Timeline) {
	t.Helper()
	if got, ok := tl.Redo(); ok {
		t.Fatalf("Redo() = %q, true; want nothing to redo", got)
	}
}

func current(t *testing.T, tl *Timeline, want string) {
	t.Helper()
	if got := tl.Current(); got != want {
		t.Fatalf("Current() = %q, want %q", got, want)
	}
}

func TestStartsAtInitial(t *testing.T) {
	tl := NewTimeline(10, "draft")
	current(t, tl, "draft")
	cantUndo(t, tl) // the starting text is as far back as you can go
	cantRedo(t, tl)
}

func TestEmptyInitial(t *testing.T) {
	tl := NewTimeline(10, "")
	tl.Add("a")
	undo(t, tl, "") // back to an empty note
}

// The trace from first-save-undo-redo-addition-addition.md.
func TestTrace(t *testing.T) {
	const (
		bo   = "arnab is a good bo"
		boy  = "arnab is a good boy"
		very = "arnab is a very good boy"
		x    = "arnab"
	)
	tl := NewTimeline(10, "")

	tl.Add(bo) // first save
	current(t, tl, bo)

	tl.Add(boy) // addition: [bo, boy], i=1
	current(t, tl, boy)

	undo(t, tl, bo)  // i=0
	redo(t, tl, boy) // i=1
	cantRedo(t, tl)  // already at the end
	current(t, tl, boy)

	tl.Add(very) // [.., bo, boy, very], i=2
	undo(t, tl, boy)

	// Adding after an undo: cut the redo part, append, move to the new entry.
	tl.Add(x) // [.., bo, boy, x], i=2 — "very" is gone
	current(t, tl, x)
	cantRedo(t, tl)

	undo(t, tl, boy)
	undo(t, tl, bo)
	undo(t, tl, "")
	cantUndo(t, tl)

	// and forward again: "very" must never come back
	redo(t, tl, bo)
	redo(t, tl, boy)
	redo(t, tl, x)
	cantRedo(t, tl)
}

func TestUndoRedoAtEdgesDontMove(t *testing.T) {
	tl := NewTimeline(10, "a")
	tl.Add("b")

	undo(t, tl, "a")
	cantUndo(t, tl)
	cantUndo(t, tl) // repeated presses at the start stay put
	current(t, tl, "a")

	redo(t, tl, "b")
	cantRedo(t, tl)
	cantRedo(t, tl)
	current(t, tl, "b")
}

// ---- capacity (the circular buffer) ----

func TestCapacityDropsOldest(t *testing.T) {
	tl := NewTimeline(3, "0") // holds 3 entries
	tl.Add("1")
	tl.Add("2")
	tl.Add("3") // "0" falls off

	undo(t, tl, "2")
	undo(t, tl, "1")
	cantUndo(t, tl) // "0" is gone
	current(t, tl, "1")
}

func TestCapacityWrapsManyTimes(t *testing.T) {
	tl := NewTimeline(3, "0")
	for _, e := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		tl.Add(e)
	}
	current(t, tl, "7")
	undo(t, tl, "6")
	undo(t, tl, "5")
	cantUndo(t, tl)
	redo(t, tl, "6")
	redo(t, tl, "7")
	cantRedo(t, tl)
}

func TestCapacityWithUndoInTheMiddle(t *testing.T) {
	tl := NewTimeline(3, "0")
	tl.Add("1")
	tl.Add("2") // full: [0 1 2]
	undo(t, tl, "1")

	tl.Add("x") // drops "2", no wrap needed: [0 1 x]
	undo(t, tl, "1")
	undo(t, tl, "0")
	cantUndo(t, tl)

	redo(t, tl, "1")
	redo(t, tl, "x")
	tl.Add("y") // full again: "0" falls off: [1 x y]
	undo(t, tl, "x")
	undo(t, tl, "1")
	cantUndo(t, tl)
}

func TestSizeOne(t *testing.T) {
	tl := NewTimeline(1, "a")
	tl.Add("b")
	current(t, tl, "b")
	cantUndo(t, tl) // only room for the current text
	cantRedo(t, tl)
}

// An add after undo, once oldest has passed a full lap: entries that are
// still in the array must stay reachable, overwritten ones must not.
func TestUndoAfterCutPastOneLap(t *testing.T) {
	tl := NewTimeline(4, "a")
	for _, s := range []string{"b", "c", "d", "e", "f", "g", "h"} {
		tl.Add(s) // live: e f g h
	}
	undo(t, tl, "g")
	undo(t, tl, "f")
	tl.Add("x") // x replaces g's place in the timeline; e and f stay

	undo(t, tl, "f")
	undo(t, tl, "e")
	cantUndo(t, tl)
}
