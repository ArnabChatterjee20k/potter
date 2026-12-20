package timeline

// for undo redo tree
type Timeline struct {
	// circuler
	history     []string
	size        int
	head        int
	currentSize int
	oldest      int
}

func NewTimeline(size int, entry string) *Timeline {
	history := make([]string, size)
	history[0] = entry
	currentSize := 1 // always head+1 during addition
	return &Timeline{size: size, history: history, currentSize: currentSize, oldest: 0}
}

func (t *Timeline) Undo() (string, bool) {
	if t.head == t.oldest {
		return "", false
	}
	t.head--
	return t.Current(), true
}

func (t *Timeline) Redo() (string, bool) {
	if t.head == t.currentSize-1 {
		return "", false
	}
	t.head++
	return t.Current(), true
}

func (t *Timeline) Add(entry string) {
	t.head++
	t.history[t.head%t.size] = entry
	t.currentSize = t.head + 1
	// once wrapped oldest should icnrement at each add and not once per wrap
	// t.oldest = t.currentSize/t.size % t.size which is the floor value would increment it per wrap. Correct is once wrapped it should always increment
	if t.currentSize-t.oldest > t.size {
		t.oldest++
	}
}

func (t *Timeline) Current() string {
	return t.history[t.head%t.size]
}
