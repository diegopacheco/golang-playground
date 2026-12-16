package jobqueue

import (
	"container/heap"
	"time"
)

type Job struct {
	Name     string
	RunAt    time.Time
	Priority int
}

type entry struct {
	job Job
	seq uint64
}

type entries []entry

func (e entries) Len() int { return len(e) }

func (e entries) Less(i, j int) bool {
	a, b := e[i], e[j]
	if !a.job.RunAt.Equal(b.job.RunAt) {
		return a.job.RunAt.Before(b.job.RunAt)
	}
	if a.job.Priority != b.job.Priority {
		return a.job.Priority > b.job.Priority
	}
	return a.seq < b.seq
}

func (e entries) Swap(i, j int) { e[i], e[j] = e[j], e[i] }

func (e *entries) Push(x any) { *e = append(*e, x.(entry)) }

func (e *entries) Pop() any {
	old := *e
	last := old[len(old)-1]
	*e = old[:len(old)-1]
	return last
}

type Queue struct {
	items entries
	seq   uint64
}

func (q *Queue) Push(j Job) {
	q.seq++
	heap.Push(&q.items, entry{job: j, seq: q.seq})
}

func (q *Queue) Pop() (Job, bool) {
	if len(q.items) == 0 {
		return Job{}, false
	}
	return heap.Pop(&q.items).(entry).job, true
}

func (q *Queue) Peek() (Job, bool) {
	if len(q.items) == 0 {
		return Job{}, false
	}
	return q.items[0].job, true
}

func (q *Queue) Len() int { return len(q.items) }
