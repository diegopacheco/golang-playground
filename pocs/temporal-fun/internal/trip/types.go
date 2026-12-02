package trip

const (
	StatusBooked = "BOOKED"

	ErrTypePaymentDeclined    = "PaymentDeclined"
	ErrTypeTripCompensated    = "TripCompensated"
	ErrTypeCompensationFailed = "CompensationFailed"
)

type Request struct {
	TripID      string `json:"trip_id"`
	Customer    string `json:"customer"`
	Hotel       string `json:"hotel"`
	Flight      string `json:"flight"`
	AmountCents int64  `json:"amount_cents"`
}

type HotelReservation struct {
	ConfirmationID string `json:"confirmation_id"`
}

type FlightReservation struct {
	ConfirmationID string `json:"confirmation_id"`
}

type Payment struct {
	PaymentID   string `json:"payment_id"`
	AmountCents int64  `json:"amount_cents"`
}

type Result struct {
	TripID             string `json:"trip_id"`
	Status             string `json:"status"`
	HotelConfirmation  string `json:"hotel_confirmation"`
	FlightConfirmation string `json:"flight_confirmation"`
	PaymentID          string `json:"payment_id"`
}
