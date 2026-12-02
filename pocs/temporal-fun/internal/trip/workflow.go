package trip

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func BookTrip(ctx workflow.Context, req Request) (Result, error) {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumAttempts:    3,
		},
	})
	logger := workflow.GetLogger(ctx)
	logger.Info("booking trip", "trip", req.TripID, "amount_cents", req.AmountCents)

	var a *Activities
	var s saga

	var hotel HotelReservation
	if err := workflow.ExecuteActivity(ctx, a.ReserveHotel, req).Get(ctx, &hotel); err != nil {
		return Result{}, rollback(ctx, &s, req, "ReserveHotel", err)
	}
	s.add("CancelHotel", func(c workflow.Context) error {
		return workflow.ExecuteActivity(c, a.CancelHotel, hotel).Get(c, nil)
	})

	var flight FlightReservation
	if err := workflow.ExecuteActivity(ctx, a.ReserveFlight, req).Get(ctx, &flight); err != nil {
		return Result{}, rollback(ctx, &s, req, "ReserveFlight", err)
	}
	s.add("CancelFlight", func(c workflow.Context) error {
		return workflow.ExecuteActivity(c, a.CancelFlight, flight).Get(c, nil)
	})

	var payment Payment
	if err := workflow.ExecuteActivity(ctx, a.ChargePayment, req).Get(ctx, &payment); err != nil {
		return Result{}, rollback(ctx, &s, req, "ChargePayment", err)
	}

	logger.Info("trip booked", "trip", req.TripID)
	return Result{
		TripID:             req.TripID,
		Status:             StatusBooked,
		HotelConfirmation:  hotel.ConfirmationID,
		FlightConfirmation: flight.ConfirmationID,
		PaymentID:          payment.PaymentID,
	}, nil
}

func rollback(ctx workflow.Context, s *saga, req Request, step string, cause error) error {
	workflow.GetLogger(ctx).Warn("step failed, compensating", "trip", req.TripID, "step", step, "error", cause)
	dctx, cancel := workflow.NewDisconnectedContext(ctx)
	defer cancel()
	if err := s.compensate(dctx); err != nil {
		return temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("trip %s: %s failed and compensation failed: %v", req.TripID, step, err),
			ErrTypeCompensationFailed, cause)
	}
	return temporal.NewNonRetryableApplicationError(
		fmt.Sprintf("trip %s compensated after %s failed", req.TripID, step),
		ErrTypeTripCompensated, cause)
}
