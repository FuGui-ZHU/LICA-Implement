package sim

type Event struct {
	At    int64
	Kind  string
	Data  any
	order uint64
}

func lessEvent(a, b Event) bool {
	if a.At != b.At {
		return a.At < b.At
	}
	return a.order < b.order
}
