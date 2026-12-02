package trip

import (
	"errors"
	"testing"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
)

func TestChargePayment(t *testing.T) {
	tests := []struct {
		name         string
		amount       int64
		wantDeclined bool
	}{
		{name: "amount below the card limit is charged", amount: 999},
		{name: "amount equal to the card limit is charged so the limit is inclusive", amount: 1000},
		{name: "amount above the card limit is declined and must not be retried", amount: 1001, wantDeclined: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestActivityEnvironment()
			acts := &Activities{CardLimitCents: 1000}
			env.RegisterActivity(acts)

			val, err := env.ExecuteActivity(acts.ChargePayment, Request{TripID: "t9", AmountCents: tt.amount})
			if !tt.wantDeclined {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				var p Payment
				if err := val.Get(&p); err != nil {
					t.Fatal(err)
				}
				if p.PaymentID != "PAY-t9" || p.AmountCents != tt.amount {
					t.Fatalf("unexpected payment %+v", p)
				}
				return
			}
			var appErr *temporal.ApplicationError
			if !errors.As(err, &appErr) || appErr.Type() != ErrTypePaymentDeclined || !appErr.NonRetryable() {
				t.Fatalf("error %v must be a non retryable %s", err, ErrTypePaymentDeclined)
			}
		})
	}
}

func TestReservationIDsAreStableSoRetriesDoNotDoubleBook(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	acts := &Activities{}
	env.RegisterActivity(acts)
	req := Request{TripID: "same"}

	var ids []string
	for range 2 {
		val, err := env.ExecuteActivity(acts.ReserveHotel, req)
		if err != nil {
			t.Fatal(err)
		}
		var r HotelReservation
		if err := val.Get(&r); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ConfirmationID)
	}
	if ids[0] != ids[1] {
		t.Fatalf("retry produced a different reservation %v", ids)
	}
}
