package cmd

// 限流后降低在途上限，避免单次探测成功就立刻恢复整个工作池。调用方持有调度锁。
type admissionWindow struct {
	limit, passed int
	room          chan struct{}
}

func (d *dispatcher) reduceParallel() {
	w := &d.window
	limit := w.limit
	if limit == 0 {
		limit = max(1, d.stats.Peak)
	}
	w.limit = max(1, limit/2)
	if w.limit < limit {
		d.stats.Reductions++
	}
	w.passed = 0
}

func (d *dispatcher) releaseSlot(reason string) {
	w := &d.window
	if w.room != nil {
		close(w.room)
		w.room = nil
	}
	if w.limit == 0 {
		return
	}
	if reason != "" || !d.gate.until.IsZero() {
		w.passed = 0
		return
	}
	w.passed++
	if w.passed >= max(4, 2*w.limit) {
		w.limit++
		w.passed = 0
		if w.limit >= d.stats.Peak {
			w.limit = 0
		}
	}
}
