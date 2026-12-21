package notify

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	defaultDispatcherCapacity = 256
	defaultJobTimeout         = 15 * time.Second
)

type dispatchJob struct {
	name string
	fn   func(context.Context) error
}

// Dispatcher wraps a Notifier and runs each delivery on a bounded background
// worker. Enqueue never blocks the request path; when the buffer is full the
// job is dropped and logged (best-effort, D68). Close drains queued jobs and is
// idempotent.
type Dispatcher struct {
	inner    Notifier
	logger   *slog.Logger
	timeout  time.Duration
	queue    chan dispatchJob
	done     chan struct{}
	mu       sync.RWMutex
	closed   bool
	start    sync.Once
	closeOne sync.Once
}

var (
	_ Notifier = (*Dispatcher)(nil)
	_ Enqueuer = (*Dispatcher)(nil)
)

// NewDispatcher starts a dispatcher around inner. A nil logger falls back to
// slog.Default; a non-positive capacity uses the default bounded queue.
func NewDispatcher(inner Notifier, logger *slog.Logger, capacity int) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	if capacity <= 0 {
		capacity = defaultDispatcherCapacity
	}
	if inner == nil {
		inner = NewLogNotifier(logger)
	}
	d := &Dispatcher{
		inner:   inner,
		logger:  logger,
		timeout: defaultJobTimeout,
		queue:   make(chan dispatchJob, capacity),
		done:    make(chan struct{}),
	}
	d.start.Do(func() { go d.run() })
	return d
}

// Inner returns the wrapped notifier.
func (d *Dispatcher) Inner() Notifier {
	if d == nil {
		return nil
	}
	return d.inner
}

// Enqueue schedules fn on the worker without blocking. It returns false when
// the dispatcher is closed or the bounded queue is full.
func (d *Dispatcher) Enqueue(name string, fn func(context.Context) error) bool {
	if d == nil || fn == nil {
		return false
	}
	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		d.logger.Warn("notification job dropped: dispatcher closed", "job", name)
		return false
	}
	select {
	case d.queue <- dispatchJob{name: name, fn: fn}:
		d.mu.RUnlock()
		return true
	default:
		d.mu.RUnlock()
		d.logger.Warn("notification job dropped: queue full", "job", name)
		return false
	}
}

// Close stops accepting jobs, drains the queue and waits for the worker. It is
// safe to call multiple times and concurrently.
func (d *Dispatcher) Close() {
	if d == nil {
		return
	}
	d.closeOne.Do(func() {
		d.mu.Lock()
		d.closed = true
		close(d.queue)
		d.mu.Unlock()
		<-d.done
	})
}

func (d *Dispatcher) run() {
	defer close(d.done)
	for job := range d.queue {
		d.runJob(job)
	}
}

func (d *Dispatcher) runJob(job dispatchJob) {
	defer func() {
		if recovered := recover(); recovered != nil {
			d.logger.Error("notification worker panic recovered",
				"job", job.name,
				"panic_type", fmt.Sprintf("%T", recovered),
			)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
	defer cancel()
	if err := job.fn(ctx); err != nil {
		d.logger.Warn("notification delivery failed",
			"job", job.name,
			"error_type", fmt.Sprintf("%T", err),
		)
	}
}

func (d *Dispatcher) enqueueCall(name string, fn func(context.Context) error) error {
	d.Enqueue(name, fn)
	return nil
}

// --- Notifier implementation ------------------------------------------------

func (d *Dispatcher) SendVerificationOTP(ctx context.Context, to, fullName, code string, expiresIn time.Duration) error {
	return d.enqueueCall(TemplateVerificationOTP, func(jobCtx context.Context) error {
		return d.inner.SendVerificationOTP(jobCtx, to, fullName, code, expiresIn)
	})
}

func (d *Dispatcher) SendPasswordReset(ctx context.Context, to, fullName, link string, expiresIn time.Duration) error {
	return d.enqueueCall(TemplatePasswordReset, func(jobCtx context.Context) error {
		return d.inner.SendPasswordReset(jobCtx, to, fullName, link, expiresIn)
	})
}

func (d *Dispatcher) SendOrderPlaced(ctx context.Context, to, fullName string, data OrderEmailData) error {
	return d.enqueueCall(TemplateOrderPlaced, func(jobCtx context.Context) error {
		return d.inner.SendOrderPlaced(jobCtx, to, fullName, data)
	})
}

func (d *Dispatcher) SendOrderOutForDelivery(ctx context.Context, to, fullName string, data OrderEmailData) error {
	return d.enqueueCall(TemplateOrderOutForDelivery, func(jobCtx context.Context) error {
		return d.inner.SendOrderOutForDelivery(jobCtx, to, fullName, data)
	})
}

func (d *Dispatcher) SendOrderDelivered(ctx context.Context, to, fullName string, data OrderEmailData) error {
	return d.enqueueCall(TemplateOrderDelivered, func(jobCtx context.Context) error {
		return d.inner.SendOrderDelivered(jobCtx, to, fullName, data)
	})
}

func (d *Dispatcher) SendOrderCancelled(ctx context.Context, to, fullName string, data OrderEmailData) error {
	return d.enqueueCall(TemplateOrderCancelled, func(jobCtx context.Context) error {
		return d.inner.SendOrderCancelled(jobCtx, to, fullName, data)
	})
}

func (d *Dispatcher) SendRefundProcessed(ctx context.Context, to, fullName string, data RefundEmailData) error {
	return d.enqueueCall(TemplateRefundProcessed, func(jobCtx context.Context) error {
		return d.inner.SendRefundProcessed(jobCtx, to, fullName, data)
	})
}

func (d *Dispatcher) SendContactAck(ctx context.Context, to, name string, data ContactEmailData) error {
	return d.enqueueCall(TemplateContactAck, func(jobCtx context.Context) error {
		return d.inner.SendContactAck(jobCtx, to, name, data)
	})
}

func (d *Dispatcher) SendContactReply(ctx context.Context, to, name string, data ContactEmailData) error {
	return d.enqueueCall(TemplateContactReply, func(jobCtx context.Context) error {
		return d.inner.SendContactReply(jobCtx, to, name, data)
	})
}

func (d *Dispatcher) SendOptionalUpdate(ctx context.Context, to, fullName string, notificationsEnabled bool, subject, body string) error {
	return d.enqueueCall(TemplateOptionalUpdate, func(jobCtx context.Context) error {
		return d.inner.SendOptionalUpdate(jobCtx, to, fullName, notificationsEnabled, subject, body)
	})
}
