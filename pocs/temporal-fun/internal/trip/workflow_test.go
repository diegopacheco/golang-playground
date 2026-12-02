package trip

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
)

const testLimit = 100_000

func TestBookTrip(t *testing.T) {
	tests := []struct {
		name        string
		amount      int64
		mocks       func(env *testsuite.TestWorkflowEnvironment, a *Activities)
		wantOrder   []string
		wantErrType string
		wantCause   string
	}{
		{
			name:      "approved payment keeps every reservation and runs no compensation",
			amount:    testLimit,
			wantOrder: []string{"ReserveHotel", "ReserveFlight", "ChargePayment"},
		},
		{
			name:        "declined payment cancels flight before hotel so undo runs in reverse booking order",
			amount:      testLimit + 1,
			wantOrder:   []string{"ReserveHotel", "ReserveFlight", "ChargePayment", "CancelFlight", "CancelHotel"},
			wantErrType: ErrTypeTripCompensated,
			wantCause:   ErrTypePaymentDeclined,
		},
		{
			name:   "flight failure only cancels the hotel because no flight was ever reserved",
			amount: 500,
			mocks: func(env *testsuite.TestWorkflowEnvironment, a *Activities) {
				env.OnActivity(a.ReserveFlight, mock.Anything, mock.Anything).
					Return(FlightReservation{}, temporal.NewNonRetryableApplicationError("sold out", "SoldOut", nil))
			},
			wantOrder:   []string{"ReserveHotel", "ReserveFlight", "CancelHotel"},
			wantErrType: ErrTypeTripCompensated,
			wantCause:   "SoldOut",
		},
		{
			name:   "a failing compensation does not skip the remaining ones so the hotel is still released",
			amount: testLimit + 1,
			mocks: func(env *testsuite.TestWorkflowEnvironment, a *Activities) {
				env.OnActivity(a.CancelFlight, mock.Anything, mock.Anything).
					Return(temporal.NewNonRetryableApplicationError("airline down", "AirlineDown", nil))
			},
			wantOrder:   []string{"ReserveHotel", "ReserveFlight", "ChargePayment", "CancelFlight", "CancelHotel"},
			wantErrType: ErrTypeCompensationFailed,
			wantCause:   ErrTypePaymentDeclined,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			acts := &Activities{CardLimitCents: testLimit}
			env.RegisterWorkflow(BookTrip)
			env.RegisterActivity(acts)
			if tt.mocks != nil {
				tt.mocks(env, acts)
			}
			var order []string
			env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
				order = append(order, info.ActivityType.Name)
			})

			env.ExecuteWorkflow(BookTrip, Request{TripID: "t1", Customer: "ana", Hotel: "Ritz", Flight: "LA123", AmountCents: tt.amount})

			if !env.IsWorkflowCompleted() {
				t.Fatal("workflow did not complete")
			}
			if !slices.Equal(order, tt.wantOrder) {
				t.Fatalf("activity order %v want %v", order, tt.wantOrder)
			}
			err := env.GetWorkflowError()
			if tt.wantErrType == "" {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				var res Result
				if err := env.GetWorkflowResult(&res); err != nil {
					t.Fatal(err)
				}
				if res.Status != StatusBooked || res.HotelConfirmation != "HTL-t1" || res.FlightConfirmation != "FLT-t1" || res.PaymentID != "PAY-t1" {
					t.Fatalf("unexpected result %+v", res)
				}
				return
			}
			var appErr *temporal.ApplicationError
			if !errors.As(err, &appErr) || appErr.Type() != tt.wantErrType {
				t.Fatalf("error %v want type %s", err, tt.wantErrType)
			}
			if !hasCauseType(err, tt.wantCause) {
				t.Fatalf("error %v must keep the original cause %s so operators see why the trip was undone", err, tt.wantCause)
			}
		})
	}
}

func hasCauseType(err error, typ string) bool {
	for err != nil {
		var appErr *temporal.ApplicationError
		if errors.As(err, &appErr) && appErr.Type() == typ {
			return true
		}
		if appErr == nil {
			return false
		}
		err = appErr.Unwrap()
	}
	return false
}
