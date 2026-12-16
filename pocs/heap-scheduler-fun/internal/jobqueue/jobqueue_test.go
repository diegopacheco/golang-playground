package jobqueue

import (
	"slices"
	"testing"
	"time"
)

func TestPopOrder(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   []Job
		want []string
	}{
		{
			"earliest runAt leaves first no matter the insert order",
			[]Job{{"c", base.Add(3 * time.Second), 1}, {"a", base.Add(time.Second), 1}, {"b", base.Add(2 * time.Second), 1}},
			[]string{"a", "b", "c"},
		},
		{
			"same runAt is broken by higher priority so urgent work is not starved",
			[]Job{{"low", base, 1}, {"high", base, 9}, {"mid", base, 5}},
			[]string{"high", "mid", "low"},
		},
		{
			"full tie keeps insert order so equal jobs run fairly",
			[]Job{{"first", base, 3}, {"second", base, 3}, {"third", base, 3}},
			[]string{"first", "second", "third"},
		},
		{
			"runAt wins over priority because a job must never run early",
			[]Job{{"later-urgent", base.Add(time.Second), 99}, {"now-lazy", base, 0}},
			[]string{"now-lazy", "later-urgent"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var q Queue
			for _, j := range tt.in {
				q.Push(j)
			}
			var got []string
			for {
				j, ok := q.Pop()
				if !ok {
					break
				}
				got = append(got, j.Name)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPeekDoesNotRemoveAndEmptyQueueReportsFalse(t *testing.T) {
	var q Queue
	if _, ok := q.Peek(); ok {
		t.Fatal("Peek on empty queue must report false so the scheduler disarms its timer")
	}
	if _, ok := q.Pop(); ok {
		t.Fatal("Pop on empty queue must report false")
	}
	q.Push(Job{Name: "only"})
	if j, ok := q.Peek(); !ok || j.Name != "only" || q.Len() != 1 {
		t.Fatalf("Peek = %v %v len %d, want only, true, 1", j, ok, q.Len())
	}
}
