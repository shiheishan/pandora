package errs

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestIsCanceled(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	deadlineCtx, deadlineCancel := context.WithTimeout(context.Background(), 0)
	defer deadlineCancel()

	cases := []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{name: "direct cancellation", ctx: canceledCtx, err: context.Canceled, want: true},
		{name: "wrapped cancellation", ctx: canceledCtx, err: fmt.Errorf("operation: %w", context.Canceled), want: true},
		{name: "errs wrapper cancellation", ctx: canceledCtx, err: Wrap(Unavailable, context.Canceled), want: true},
		{name: "active context", ctx: context.Background(), err: context.Canceled},
		{name: "deadline is not cancellation", ctx: deadlineCtx, err: context.DeadlineExceeded},
		{name: "unrelated error", ctx: canceledCtx, err: errors.New("redis unavailable")},
		{name: "nil context", err: context.Canceled},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsCanceled(tt.ctx, tt.err); got != tt.want {
				t.Fatalf("IsCanceled() = %v, want %v", got, tt.want)
			}
		})
	}
}
