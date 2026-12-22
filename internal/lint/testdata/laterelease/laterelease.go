package laterelease

import "sync/atomic"

type job struct{ busy atomic.Bool }

func (j *job) begin(run func() int) <-chan int {
	ch := make(chan int, 1)
	go func() {
		defer j.busy.Store(false) // want laterelease
		ch <- run()
	}()
	go func() {
		out := func() int {
			defer j.busy.Store(false)
			return run()
		}()
		ch <- out
	}()
	return ch
}

func (j *job) wait(run func() int) int {
	defer j.busy.Store(false)
	return run()
}
