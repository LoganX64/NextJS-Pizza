//nolint:misspell // API contract uses British spelling ("cancelled")
package notify

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newTestLogger() (*slog.Logger, *lockedBuffer) {
	buf := &lockedBuffer{}
	logger := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return logger, buf
}

type dispatcherSender struct {
	mu       sync.Mutex
	messages []Message
	onSend   func(ctx context.Context, msg Message) error
}

func (s *dispatcherSender) Send(ctx context.Context, msg Message) error {
	s.mu.Lock()
	s.messages = append(s.messages, msg)
	s.mu.Unlock()
	if s.onSend != nil {
		return s.onSend(ctx, msg)
	}
	return nil
}

func (s *dispatcherSender) snapshot() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.messages...)
}

func TestDispatcherForwardsAllNotifierMethods(t *testing.T) {
	logger, buf := newTestLogger()
	sender := &dispatcherSender{}
	inner := NewNotifier(sender)
	d := NewDispatcher(inner, logger, 0)
	if d.Inner() != inner {
		t.Fatal("Inner() did not return wrapped notifier")
	}
	if cap(d.queue) != defaultDispatcherCapacity {
		t.Errorf("default queue capacity = %d, want %d", cap(d.queue), defaultDispatcherCapacity)
	}

	ctx := context.Background()
	orderData := OrderEmailData{
		OrderNumber: "PZ-1001",
		Items:       []OrderEmailItem{{Name: "Margherita", Quantity: 1, LineTotalPaise: 19900}},
		TotalPaise:  19900,
	}
	refundData := RefundEmailData{OrderNumber: "PZ-1001", AmountPaise: 19900}
	contactData := ContactEmailData{Subject: "General enquiry", Message: "Hello", Reply: "Hi there"}

	calls := []struct {
		name     string
		call     func() error
		template string
		to       string
	}{
		{"otp", func() error {
			return d.SendVerificationOTP(ctx, "otp@example.com", "Ada", "123456", 10*time.Minute)
		}, TemplateVerificationOTP, "otp@example.com"},
		{"reset", func() error {
			return d.SendPasswordReset(ctx, "reset@example.com", "Ada", "https://pizzaiolo.example/reset", time.Hour)
		}, TemplatePasswordReset, "reset@example.com"},
		{"placed", func() error { return d.SendOrderPlaced(ctx, "placed@example.com", "Ada", orderData) }, TemplateOrderPlaced, "placed@example.com"},
		{"out", func() error {
			return d.SendOrderOutForDelivery(ctx, "out@example.com", "Ada", orderData)
		}, TemplateOrderOutForDelivery, "out@example.com"},
		{"delivered", func() error { return d.SendOrderDelivered(ctx, "delivered@example.com", "Ada", orderData) }, TemplateOrderDelivered, "delivered@example.com"},
		{"cancelled", func() error {
			return d.SendOrderCancelled(ctx, "cancelled@example.com", "Ada", orderData)
		}, TemplateOrderCancelled, "cancelled@example.com"},
		{"refund", func() error { return d.SendRefundProcessed(ctx, "refund@example.com", "Ada", refundData) }, TemplateRefundProcessed, "refund@example.com"},
		{"ack", func() error { return d.SendContactAck(ctx, "ack@example.com", "Ada", contactData) }, TemplateContactAck, "ack@example.com"},
		{"reply", func() error { return d.SendContactReply(ctx, "reply@example.com", "Ada", contactData) }, TemplateContactReply, "reply@example.com"},
		{"optional", func() error {
			return d.SendOptionalUpdate(ctx, "optional@example.com", "Ada", true, "Offer", "20% off")
		}, TemplateOptionalUpdate, "optional@example.com"},
	}
	for _, call := range calls {
		if err := call.call(); err != nil {
			t.Fatalf("%s: %v", call.name, err)
		}
	}
	d.Close()
	d.Close() // idempotent

	messages := sender.snapshot()
	if len(messages) != len(calls) {
		t.Fatalf("delivered messages = %d, want %d", len(messages), len(calls))
	}
	for i, call := range calls {
		if messages[i].Template != call.template || messages[i].To != call.to {
			t.Errorf("message %d = %q -> %q, want %q -> %q", i, messages[i].Template, messages[i].To, call.template, call.to)
		}
		if messages[i].Subject == "" || messages[i].Text == "" || messages[i].HTML == "" {
			t.Errorf("message %d incomplete: %+v", i, messages[i])
		}
	}
	if strings.Contains(buf.String(), "notification") {
		t.Errorf("unexpected notification logs on happy path: %q", buf.String())
	}
}

func TestDispatcherEnqueueRunsJobsAndCloseDrains(t *testing.T) {
	logger, buf := newTestLogger()
	d := NewDispatcher(NewLogNotifier(logger), logger, 16)

	var (
		mu    sync.Mutex
		order []int
	)
	for i := 1; i <= 5; i++ {
		job := i
		if !d.Enqueue("job", func(context.Context) error {
			mu.Lock()
			order = append(order, job)
			mu.Unlock()
			return nil
		}) {
			t.Fatalf("Enqueue(%d) returned false", job)
		}
	}
	d.Close()
	d.Close()

	mu.Lock()
	got := append([]int(nil), order...)
	mu.Unlock()
	if len(got) != 5 {
		t.Fatalf("executed jobs = %v, want 5 jobs", got)
	}
	for i, value := range got {
		if value != i+1 {
			t.Fatalf("job execution order = %v, want FIFO 1..5", got)
		}
	}

	if d.Enqueue("late", func(context.Context) error { return nil }) {
		t.Error("Enqueue after Close returned true")
	}
	if err := d.SendVerificationOTP(context.Background(), "late@example.com", "Ada", "123456", time.Minute); err != nil {
		t.Errorf("Send after Close error = %v, want nil", err)
	}
	logs := buf.String()
	if !strings.Contains(logs, "notification job dropped: dispatcher closed") || !strings.Contains(logs, "job=late") {
		t.Errorf("expected closed-drop log, got %q", logs)
	}
}

func TestDispatcherEnqueueNonBlockingAndDropsWhenQueueFull(t *testing.T) {
	logger, buf := newTestLogger()
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	sender := &dispatcherSender{
		onSend: func(context.Context, Message) error {
			startOnce.Do(func() { close(started) })
			<-release
			return nil
		},
	}
	d := NewDispatcher(NewNotifier(sender), logger, 1)

	if err := d.SendVerificationOTP(context.Background(), "first@example.com", "Ada", "123456", time.Minute); err != nil {
		t.Fatalf("SendVerificationOTP: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start first job")
	}

	var secondRan atomic.Bool
	if !d.Enqueue("job-two", func(context.Context) error {
		secondRan.Store(true)
		return nil
	}) {
		t.Fatal("Enqueue(job-two) returned false, want queued")
	}
	start := time.Now()
	if d.Enqueue("job-three", func(context.Context) error {
		t.Error("dropped job must not run")
		return nil
	}) {
		t.Fatal("Enqueue(job-three) returned true, want queue-full drop")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Enqueue blocked for %v", elapsed)
	}

	close(release)
	d.Close()

	if !secondRan.Load() {
		t.Error("queued job-two did not run before Close returned")
	}
	messages := sender.snapshot()
	if len(messages) != 1 || messages[0].To != "first@example.com" {
		t.Errorf("delivered messages = %+v, want only first job's message", messages)
	}
	logs := buf.String()
	if !strings.Contains(logs, "notification job dropped: queue full") || !strings.Contains(logs, "job=job-three") {
		t.Errorf("expected queue-full log, got %q", logs)
	}
}

func TestDispatcherRecoversPanicAndIsolatesFailures(t *testing.T) {
	logger, buf := newTestLogger()
	sender := &dispatcherSender{
		onSend: func(_ context.Context, msg Message) error {
			switch msg.To {
			case "panic@example.com":
				panic("secret panic value panic@example.com")
			case "fail@example.com":
				return errors.New("secret smtp failure fail@example.com")
			default:
				return nil
			}
		},
	}
	d := NewDispatcher(NewNotifier(sender), logger, 8)

	_ = d.SendVerificationOTP(context.Background(), "panic@example.com", "Ada", "111111", time.Minute)
	_ = d.SendVerificationOTP(context.Background(), "fail@example.com", "Ada", "222222", time.Minute)
	_ = d.SendVerificationOTP(context.Background(), "ok@example.com", "Ada", "333333", time.Minute)
	d.Close()

	messages := sender.snapshot()
	if len(messages) != 3 {
		t.Fatalf("attempted messages = %d, want 3", len(messages))
	}
	if messages[2].To != "ok@example.com" {
		t.Errorf("later job did not run after panic/failure: %+v", messages)
	}

	logs := buf.String()
	for _, want := range []string{
		"notification worker panic recovered",
		"panic_type=string",
		"notification delivery failed",
		"error_type=*errors.errorString",
		"job=email_verification_otp",
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs missing %q: %q", want, logs)
		}
	}
	for _, secret := range []string{
		"secret panic value",
		"secret smtp failure",
		"panic@example.com",
		"fail@example.com",
		"ok@example.com",
		"333333",
	} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs leaked sensitive value %q: %q", secret, logs)
		}
	}
}

func TestDispatcherJobContextDetachedAndTimesOut(t *testing.T) {
	logger, buf := newTestLogger()
	type result struct {
		hasDeadline bool
		remaining   time.Duration
		err         error
	}
	results := make(chan result, 1)
	sender := &dispatcherSender{
		onSend: func(ctx context.Context, _ Message) error {
			deadline, ok := ctx.Deadline()
			remaining := time.Duration(0)
			if ok {
				remaining = time.Until(deadline)
			}
			<-ctx.Done()
			results <- result{hasDeadline: ok, remaining: remaining, err: ctx.Err()}
			return ctx.Err()
		},
	}
	d := NewDispatcher(NewNotifier(sender), logger, 4)
	d.timeout = 50 * time.Millisecond

	callerCtx, cancel := context.WithCancel(context.Background())
	cancel() // caller context is already done before delivery starts

	start := time.Now()
	if err := d.SendVerificationOTP(callerCtx, "timeout@example.com", "Ada", "123456", time.Minute); err != nil {
		t.Fatalf("SendVerificationOTP: %v", err)
	}
	d.Close()
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Errorf("job took %v, expected prompt timeout", elapsed)
	}

	select {
	case res := <-results:
		if !res.hasDeadline {
			t.Error("job context has no deadline")
		}
		if res.remaining <= 0 || res.remaining > 50*time.Millisecond {
			t.Errorf("job deadline remaining = %v, want (0, 50ms]", res.remaining)
		}
		if !errors.Is(res.err, context.DeadlineExceeded) {
			t.Errorf("job ctx error = %v, want context.DeadlineExceeded", res.err)
		}
	default:
		t.Fatal("sender did not run job")
	}
	if !errors.Is(callerCtx.Err(), context.Canceled) {
		t.Errorf("caller context unexpectedly mutated: %v", callerCtx.Err())
	}
	logs := buf.String()
	if !strings.Contains(logs, "notification delivery failed") || !strings.Contains(logs, "error_type=context.deadlineExceededError") {
		t.Errorf("expected timeout failure log, got %q", logs)
	}
	if strings.Contains(logs, "timeout@example.com") || strings.Contains(logs, "123456") {
		t.Errorf("logs leaked sensitive data: %q", logs)
	}
}

func TestDispatcherNilSafety(t *testing.T) {
	var nilD *Dispatcher
	if nilD.Enqueue("x", func(context.Context) error { return nil }) {
		t.Error("nil dispatcher Enqueue returned true")
	}
	if nilD.Inner() != nil {
		t.Error("nil dispatcher Inner() != nil")
	}
	nilD.Close()
	if err := nilD.SendVerificationOTP(context.Background(), "a@example.com", "Ada", "123456", time.Minute); err != nil {
		t.Errorf("nil dispatcher Send error = %v", err)
	}

	logger, _ := newTestLogger()
	d := NewDispatcher(nil, logger, -5)
	if d.Inner() == nil {
		t.Fatal("NewDispatcher(nil) Inner() = nil")
	}
	if cap(d.queue) != defaultDispatcherCapacity {
		t.Errorf("negative capacity = %d, want default %d", cap(d.queue), defaultDispatcherCapacity)
	}
	if d.Enqueue("nil-fn", nil) {
		t.Error("Enqueue with nil fn returned true")
	}
	if !d.Enqueue("noop", func(context.Context) error { return nil }) {
		t.Error("Enqueue(noop) returned false")
	}
	d.Close()
	d.Close()

	// NewDispatcher with nil logger falls back to slog.Default.
	d2 := NewDispatcher(NewLogNotifier(nil), nil, 1)
	if err := d2.SendOptionalUpdate(context.Background(), "a@example.com", "Ada", false, "Subject", "Body"); err != nil {
		t.Errorf("SendOptionalUpdate error = %v", err)
	}
	d2.Close()
}

func TestDispatcherConcurrentEnqueueAndClose(t *testing.T) {
	logger, _ := newTestLogger()
	d := NewDispatcher(NewLogNotifier(logger), logger, 64)

	var (
		accepted atomic.Int64
		executed atomic.Int64
		wg       sync.WaitGroup
	)
	closerDone := make(chan struct{})
	go func() {
		defer close(closerDone)
		time.Sleep(time.Millisecond)
		d.Close()
	}()
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if d.Enqueue("concurrent", func(context.Context) error {
					executed.Add(1)
					return nil
				}) {
					accepted.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	<-closerDone
	d.Close()

	if accepted.Load() != executed.Load() {
		t.Errorf("accepted jobs = %d, executed jobs = %d; Close must drain accepted jobs", accepted.Load(), executed.Load())
	}
	if accepted.Load() == 0 {
		t.Error("expected at least one job to be accepted")
	}
}
