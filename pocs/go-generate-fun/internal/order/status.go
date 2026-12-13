package order

import "slices"

//go:generate go tool stringer -type=Status -trimprefix=Status

type Status int

const (
	StatusPending Status = iota
	StatusPaid
	StatusShipped
	StatusDelivered
	StatusCancelled
)

func All() []Status {
	return []Status{StatusPending, StatusPaid, StatusShipped, StatusDelivered, StatusCancelled}
}

func (s Status) Next() []Status {
	switch s {
	case StatusPending:
		return []Status{StatusPaid, StatusCancelled}
	case StatusPaid:
		return []Status{StatusShipped, StatusCancelled}
	case StatusShipped:
		return []Status{StatusDelivered}
	default:
		return nil
	}
}

func (s Status) CanMoveTo(next Status) bool {
	return slices.Contains(s.Next(), next)
}
