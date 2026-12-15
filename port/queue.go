package port

// Queue is a bounded output for a fan-out with a single writer. The reader
// can drain it concurrently. Callers serialize offers and own close.
type Queue[T any] chan T

// Offer queues a frame without waiting for the reader. A positive dropAfter
// marks an optional frame: skip it if more than that many frames are waiting.
// This keeps earlier reliable frames in order. A full queue returns ErrFull.
func (q Queue[T]) Offer(frame T, dropAfter int) error {
	waiting := len(q)
	if dropAfter > 0 && waiting > dropAfter {
		return nil
	}
	if waiting == cap(q) {
		return ErrFull
	}
	q <- frame // only the reader can change the available space, by adding to it
	return nil
}
