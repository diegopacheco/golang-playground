package trip

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

type Activities struct {
	CardLimitCents int64
}

func (a *Activities) ReserveHotel(ctx context.Context, req Request) (HotelReservation, error) {
	r := HotelReservation{ConfirmationID: "HTL-" + req.TripID}
	activity.GetLogger(ctx).Info("hotel reserved", "trip", req.TripID, "hotel", req.Hotel, "confirmation", r.ConfirmationID)
	return r, nil
}

func (a *Activities) ReserveFlight(ctx context.Context, req Request) (FlightReservation, error) {
	r := FlightReservation{ConfirmationID: "FLT-" + req.TripID}
	activity.GetLogger(ctx).Info("flight reserved", "trip", req.TripID, "flight", req.Flight, "confirmation", r.ConfirmationID)
	return r, nil
}

func (a *Activities) ChargePayment(ctx context.Context, req Request) (Payment, error) {
	if req.AmountCents > a.CardLimitCents {
		return Payment{}, temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("payment declined: %d cents exceeds card limit %d", req.AmountCents, a.CardLimitCents),
			ErrTypePaymentDeclined, nil)
	}
	p := Payment{PaymentID: "PAY-" + req.TripID, AmountCents: req.AmountCents}
	activity.GetLogger(ctx).Info("payment charged", "trip", req.TripID, "amount_cents", req.AmountCents, "payment", p.PaymentID)
	return p, nil
}

func (a *Activities) CancelHotel(ctx context.Context, r HotelReservation) error {
	activity.GetLogger(ctx).Info("hotel cancelled", "confirmation", r.ConfirmationID)
	return nil
}

func (a *Activities) CancelFlight(ctx context.Context, r FlightReservation) error {
	activity.GetLogger(ctx).Info("flight cancelled", "confirmation", r.ConfirmationID)
	return nil
}
