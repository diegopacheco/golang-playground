package leak

type LeakyWorker struct {
	jobs chan string
}

func StartLeakyWorker(handle func(string)) *LeakyWorker {
	w := &LeakyWorker{jobs: make(chan string)}
	go func() {
		for j := range w.jobs {
			handle(j)
		}
	}()
	return w
}

func (w *LeakyWorker) Submit(job string) {
	w.jobs <- job
}

type Worker struct {
	jobs chan string
	done chan struct{}
}

func StartWorker(handle func(string)) *Worker {
	w := &Worker{jobs: make(chan string), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		for j := range w.jobs {
			handle(j)
		}
	}()
	return w
}

func (w *Worker) Submit(job string) {
	w.jobs <- job
}

func (w *Worker) Stop() {
	close(w.jobs)
	<-w.done
}
