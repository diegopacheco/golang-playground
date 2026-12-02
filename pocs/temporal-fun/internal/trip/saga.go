package trip

import (
	"errors"
	"fmt"

	"go.temporal.io/sdk/workflow"
)

type compensation struct {
	name string
	undo func(ctx workflow.Context) error
}

type saga struct {
	steps []compensation
}

func (s *saga) add(name string, undo func(ctx workflow.Context) error) {
	s.steps = append(s.steps, compensation{name: name, undo: undo})
}

func (s *saga) compensate(ctx workflow.Context) error {
	logger := workflow.GetLogger(ctx)
	var errs []error
	for i := len(s.steps) - 1; i >= 0; i-- {
		step := s.steps[i]
		logger.Info("compensating", "step", step.name)
		if err := step.undo(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", step.name, err))
		}
	}
	return errors.Join(errs...)
}
