package companion

import "sync"

// sharedCall runs one call at a time for any number of callers: one made while another runs waits for it and is given its
// answer, rather than making its own. Nothing is kept once it ends: a call after it runs afresh. For what is costly to ask
// (the sign-in's reading is several sbx calls).
type sharedCall[T any] struct {
	mu      sync.Mutex
	running chan struct{}
	answer  T
	waiters int
}

// do runs fn, or, while another caller's fn runs, waits for it and gives its answer.
func (c *sharedCall[T]) do(fn func() T) T {
	c.mu.Lock()
	if running := c.running; running != nil {
		c.waiters++
		c.mu.Unlock()
		<-running
		c.mu.Lock()
		defer c.mu.Unlock()
		c.waiters--
		return c.answer
	}
	running := make(chan struct{})
	c.running = running
	c.mu.Unlock()
	answer := fn()
	c.mu.Lock()
	c.answer, c.running = answer, nil
	c.mu.Unlock()
	close(running)
	return answer
}

// waiting is how many callers wait on the call running: for tests.
func (c *sharedCall[T]) waiting() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.waiters
}
