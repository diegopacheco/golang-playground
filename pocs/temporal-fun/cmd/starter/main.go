package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.temporal.io/sdk/client"
	tlog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/temporal"

	"github.com/diegopacheco/golang-playground/pocs/temporal-fun/internal/config"
	"github.com/diegopacheco/golang-playground/pocs/temporal-fun/internal/trip"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("starter", flag.ContinueOnError)
	req := trip.Request{}
	fs.StringVar(&req.TripID, "trip", fmt.Sprintf("trip-%d", time.Now().UnixNano()), "trip id, also the workflow id")
	fs.StringVar(&req.Customer, "customer", "ana", "customer name")
	fs.StringVar(&req.Hotel, "hotel", "Copacabana Palace", "hotel to reserve")
	fs.StringVar(&req.Flight, "flight", "LA8084", "flight to reserve")
	fs.Int64Var(&req.AmountCents, "amount", 120_000, "trip price in cents")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	c, err := client.Dial(client.Options{
		HostPort:  cfg.HostPort,
		Namespace: cfg.Namespace,
		Identity:  "trip-starter",
		Logger:    tlog.NewStructuredLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
	})
	if err != nil {
		return fmt.Errorf("dial temporal %s: %w", cfg.HostPort, err)
	}
	defer c.Close()

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        req.TripID,
		TaskQueue: cfg.TaskQueue,
	}, trip.BookTrip, req)
	if err != nil {
		return fmt.Errorf("start workflow %s: %w", req.TripID, err)
	}

	var res trip.Result
	err = we.Get(ctx, &res)
	var appErr *temporal.ApplicationError
	switch {
	case err == nil:
		fmt.Printf("trip=%s status=%s hotel=%s flight=%s payment=%s\n", res.TripID, res.Status, res.HotelConfirmation, res.FlightConfirmation, res.PaymentID)
		return nil
	case errors.As(err, &appErr) && appErr.Type() == trip.ErrTypeTripCompensated:
		fmt.Printf("trip=%s status=COMPENSATED reason=%q\n", req.TripID, rootMessage(appErr))
		return nil
	default:
		return fmt.Errorf("workflow %s: %w", req.TripID, err)
	}
}

func rootMessage(err *temporal.ApplicationError) string {
	msg := err.Error()
	for cause := errors.Unwrap(err); cause != nil; cause = errors.Unwrap(cause) {
		msg = cause.Error()
	}
	return msg
}
