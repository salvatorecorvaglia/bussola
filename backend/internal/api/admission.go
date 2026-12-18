package api

import (
	"bussola/internal/explorer"
	"context"
	"sync"
	"time"
)

// Bound concurrent response trees across networks, including stream refreshes.
var expensive = make(chan struct{}, 4)

func admit(ctx context.Context) bool {
	select {
	case expensive <- struct{}{}:
		return true
	default:
		timer := time.NewTimer(200 * time.Millisecond)
		defer timer.Stop()
		select {
		case expensive <- struct{}{}:
			return true
		case <-ctx.Done():
			return false
		case <-timer.C:
			return false
		}
	}
}
func release() { <-expensive }

type refresh struct {
	done     chan struct{}
	data     *explorer.Dashboard
	err      error
	canceled bool
}

// HTTP and stream encoders only read the result. A canceled leader must
// never cancel another client's refresh.
func sharedDashboard(service explorer.Service) func(context.Context) (*explorer.Dashboard, error) {
	var mu sync.Mutex
	var current *refresh
	return func(ctx context.Context) (*explorer.Dashboard, error) {
		for ctx.Err() == nil {
			mu.Lock()
			if f := current; f != nil {
				mu.Unlock()
				select {
				case <-ctx.Done():
					return nil, explorer.TimedOut
				case <-f.done:
					if f.canceled {
						continue
					}
					return f.data, f.err
				}
			}
			f := &refresh{done: make(chan struct{})}
			current = f
			mu.Unlock()
			if admit(ctx) {
				f.data, f.err = service.Dashboard(ctx)
				release()
			} else {
				f.err = explorer.Unavailable
			}
			f.canceled = ctx.Err() != nil
			if f.canceled && f.data == nil {
				f.err = explorer.TimedOut
			}
			mu.Lock()
			current = nil
			close(f.done)
			mu.Unlock()
			return f.data, f.err
		}
		return nil, explorer.TimedOut
	}
}
