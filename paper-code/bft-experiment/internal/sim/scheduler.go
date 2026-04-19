package sim

import "container/heap"

type Scheduler struct {
	nextOrder uint64
	queue     eventQueue
}

func NewScheduler() *Scheduler {
	s := &Scheduler{}
	heap.Init(&s.queue)
	return s
}

func (s *Scheduler) Schedule(event Event) {
	event.order = s.nextOrder
	s.nextOrder++
	heap.Push(&s.queue, event)
}

func (s *Scheduler) ScheduleBroadcast(deliveries []Delivery) {
	for _, delivery := range deliveries {
		s.Schedule(Event{At: delivery.At, Kind: "delivery", Data: delivery})
	}
}

func (s *Scheduler) Pop() (Event, bool) {
	if s.Empty() {
		return Event{}, false
	}
	return heap.Pop(&s.queue).(Event), true
}

func (s *Scheduler) Empty() bool {
	return s.queue.Len() == 0
}

type eventQueue []Event

func (q eventQueue) Len() int {
	return len(q)
}

func (q eventQueue) Less(i, j int) bool {
	return lessEvent(q[i], q[j])
}

func (q eventQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
}

func (q *eventQueue) Push(x any) {
	*q = append(*q, x.(Event))
}

func (q *eventQueue) Pop() any {
	old := *q
	n := len(old)
	event := old[n-1]
	*q = old[:n-1]
	return event
}
