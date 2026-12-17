package port

// Queue is a bounded output for a fan-out with a single writer. The reader
// can drain it concurrently. Callers serialize offers and own close.
type Queue[T any] chan T

// Offer queues a frame without waiting for the reader. An optional frame is
// skipped once more than half the queue waits, so a reliable one still finds
// room, and earlier reliable frames stay in order. A full queue returns
// ErrFull.
func (q Queue[T]) Offer(frame T, optional bool) error {
	waiting := len(q)
	if optional && waiting > cap(q)/2 {
		return nil
	}
	if waiting == cap(q) {
		return ErrFull
	}
	q <- frame // only the reader can change the available space, by adding to it
	return nil
}
