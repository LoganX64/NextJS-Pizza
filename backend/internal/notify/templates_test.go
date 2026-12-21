//nolint:misspell // API contract uses British spelling ("cancelled")
package notify

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
)

type templateSender struct {
	messages []Message
	err      error
}

func (s *templateSender) Send(_ context.Context, msg Message) error {
	if s.err != nil {
		return s.err
	}
	s.messages = append(s.messages, msg)
	return nil
}

func (s *templateSender) last(t *testing.T) Message {
	t.Helper()
	if len(s.messages) == 0 {
		t.Fatal("expected at least one rendered message")
	}
	return s.messages[len(s.messages)-1]
}

func TestFromConfigSelectsEmailDriver(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	t.Run("nil config falls back to log", func(t *testing.T) {
		n := FromConfig(nil, logger)
		ln, ok := n.(*LogNotifier)
		if !ok {
			t.Fatalf("FromConfig(nil) = %T, want *LogNotifier", n)
		}
		if _, ok := ln.sender.(*LogSender); !ok {
			t.Fatalf("sender = %T, want *LogSender", ln.sender)
		}
	})

	t.Run("log driver", func(t *testing.T) {
		cfg := &config.Config{EmailDriver: " log ", EmailFrom: " Pizzaiolo <no-reply@pizzaiolo.local> "}
		n := FromConfig(cfg, logger)
		ln, ok := n.(*LogNotifier)
		if !ok {
			t.Fatalf("FromConfig = %T, want *LogNotifier", n)
		}
		if _, ok := ln.sender.(*LogSender); !ok {
			t.Fatalf("sender = %T, want *LogSender", ln.sender)
		}
	})

	t.Run("unknown driver falls back to log", func(t *testing.T) {
		cfg := &config.Config{EmailDriver: "sendgrid"}
		n := FromConfig(cfg, logger)
		ln, ok := n.(*LogNotifier)
		if !ok {
			t.Fatalf("FromConfig = %T, want *LogNotifier", n)
		}
		if _, ok := ln.sender.(*LogSender); !ok {
			t.Fatalf("sender = %T, want *LogSender", ln.sender)
		}
	})

	t.Run("resend driver", func(t *testing.T) {
		cfg := &config.Config{
			EmailDriver:  "Resend",
			EmailFrom:    " Pizzaiolo <no-reply@pizzaiolo.local> ",
			EmailReplyTo: " hello@pizzaiolo.com ",
			ResendAPIKey: " re_test_key ",
		}
		n := FromConfig(cfg, logger)
		ln, ok := n.(*LogNotifier)
		if !ok {
			t.Fatalf("FromConfig = %T, want *LogNotifier", n)
		}
		rs, ok := ln.sender.(*ResendSender)
		if !ok {
			t.Fatalf("sender = %T, want *ResendSender", ln.sender)
		}
		if rs.APIKey != "re_test_key" || rs.From != "Pizzaiolo <no-reply@pizzaiolo.local>" || rs.ReplyTo != "hello@pizzaiolo.com" {
			t.Fatalf("unexpected resend config: %+v", rs)
		}
		if rs.Endpoint != DefaultResendEndpoint {
			t.Errorf("Endpoint = %q, want default", rs.Endpoint)
		}
	})

	t.Run("smtp driver", func(t *testing.T) {
		cfg := &config.Config{
			EmailDriver:  "smtp",
			EmailFrom:    "Pizzaiolo <no-reply@pizzaiolo.local>",
			EmailReplyTo: "hello@pizzaiolo.com",
			SMTPHost:     "smtp.example.com",
			SMTPPort:     2525,
			SMTPUsername: "user",
			SMTPPassword: "pass",
			SMTPTLS:      "tls",
		}
		n := FromConfig(cfg, logger)
		ln, ok := n.(*LogNotifier)
		if !ok {
			t.Fatalf("FromConfig = %T, want *LogNotifier", n)
		}
		ss, ok := ln.sender.(*SMTPSender)
		if !ok {
			t.Fatalf("sender = %T, want *SMTPSender", ln.sender)
		}
		if ss.Host != "smtp.example.com" || ss.Port != 2525 || ss.Username != "user" || ss.Password != "pass" || ss.TLSMode != "tls" {
			t.Errorf("unexpected smtp config: %+v", ss)
		}
		if ss.From != "Pizzaiolo <no-reply@pizzaiolo.local>" || ss.ReplyTo != "hello@pizzaiolo.com" {
			t.Errorf("unexpected smtp addresses: %+v", ss)
		}
	})
}

func TestAllTemplatesRender(t *testing.T) {
	sender := &templateSender{}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	orderData := OrderEmailData{
		OrderNumber: "PZ-1001",
		Items: []OrderEmailItem{
			{Name: "Margherita", Quantity: 2, LineTotalPaise: 59800},
		},
		SubtotalPaise:    59800,
		DeliveryFeePaise: 4900,
		DiscountPaise:    0,
		TaxPaise:         0,
		TotalPaise:       64700,
	}
	refundData := RefundEmailData{
		OrderNumber: "PZ-1001",
		AmountPaise: 64700,
	}

	steps := []struct {
		name     string
		send     func() error
		template string
		to       string
		wantSubj string
		wantText []string
	}{
		{
			name: "verification otp",
			send: func() error {
				return notifier.SendVerificationOTP(ctx, "otp@example.com", "Ada", "135790", 10*time.Minute)
			},
			template: TemplateVerificationOTP,
			to:       "otp@example.com",
			wantSubj: "Your Pizzaiolo verification code",
			wantText: []string{"Hi Ada", "135790", "10 minutes"},
		},
		{
			name: "password reset",
			send: func() error {
				return notifier.SendPasswordReset(ctx, "reset@example.com", "Ada", "https://pizzaiolo.example/reset?token=abc", time.Hour)
			},
			template: TemplatePasswordReset,
			to:       "reset@example.com",
			wantSubj: "Reset your Pizzaiolo password",
			wantText: []string{"Hi Ada", "https://pizzaiolo.example/reset?token=abc", "1 hour"},
		},
		{
			name:     "order placed",
			send:     func() error { return notifier.SendOrderPlaced(ctx, "placed@example.com", "Ada", orderData) },
			template: TemplateOrderPlaced,
			to:       "placed@example.com",
			wantSubj: "Your Pizzaiolo order PZ-1001 is confirmed",
			wantText: []string{"Hi Ada", "PZ-1001", "Margherita", "₹647.00"},
		},
		{
			name:     "out for delivery",
			send:     func() error { return notifier.SendOrderOutForDelivery(ctx, "ofd@example.com", "Ada", orderData) },
			template: TemplateOrderOutForDelivery,
			to:       "ofd@example.com",
			wantSubj: "Your Pizzaiolo order PZ-1001 is out for delivery",
			wantText: []string{"out for delivery", "PZ-1001"},
		},
		{
			name:     "delivered",
			send:     func() error { return notifier.SendOrderDelivered(ctx, "delivered@example.com", "Ada", orderData) },
			template: TemplateOrderDelivered,
			to:       "delivered@example.com",
			wantSubj: "Your Pizzaiolo order PZ-1001 has been delivered",
			wantText: []string{"delivered", "Enjoy your meal"},
		},
		{
			name:     "order cancelled",
			send:     func() error { return notifier.SendOrderCancelled(ctx, "cancelled@example.com", "Ada", orderData) },
			template: TemplateOrderCancelled,
			to:       "cancelled@example.com",
			wantSubj: "Your Pizzaiolo order PZ-1001 was cancelled",
			wantText: []string{"has been cancelled", "PZ-1001"},
		},
		{
			name:     "refund processed",
			send:     func() error { return notifier.SendRefundProcessed(ctx, "refund@example.com", "Ada", refundData) },
			template: TemplateRefundProcessed,
			to:       "refund@example.com",
			wantSubj: "Refund processed for order PZ-1001",
			wantText: []string{"₹647.00", "PZ-1001", "5-7 business days"},
		},
		{
			name: "contact ack",
			send: func() error {
				return notifier.SendContactAck(ctx, "ack@example.com", "Ada", ContactEmailData{Subject: "General enquiry", Message: "Hello there"})
			},
			template: TemplateContactAck,
			to:       "ack@example.com",
			wantSubj: "We received your message - Pizzaiolo",
			wantText: []string{"General enquiry", "Hello there"},
		},
		{
			name: "contact reply",
			send: func() error {
				return notifier.SendContactReply(ctx, "reply@example.com", "Ada", ContactEmailData{Subject: "General enquiry", Message: "Hello there", Reply: "Thanks for reaching out"})
			},
			template: TemplateContactReply,
			to:       "reply@example.com",
			wantSubj: "Re: General enquiry - Pizzaiolo",
			wantText: []string{"Thanks for reaching out", "Hello there"},
		},
		{
			name: "optional update",
			send: func() error {
				return notifier.SendOptionalUpdate(ctx, "opt@example.com", "Ada", true, "Weekend offer", "20% off")
			},
			template: TemplateOptionalUpdate,
			to:       "opt@example.com",
			wantSubj: "Weekend offer",
			wantText: []string{"20% off", "Weekend offer"},
		},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			before := len(sender.messages)
			if err := step.send(); err != nil {
				t.Fatalf("send: %v", err)
			}
			if len(sender.messages) != before+1 {
				t.Fatalf("messages = %d, want %d", len(sender.messages), before+1)
			}
			msg := sender.last(t)
			if msg.Template != step.template {
				t.Errorf("Template = %q, want %q", msg.Template, step.template)
			}
			if msg.To != step.to {
				t.Errorf("To = %q, want %q", msg.To, step.to)
			}
			if msg.Subject != step.wantSubj {
				t.Errorf("Subject = %q, want %q", msg.Subject, step.wantSubj)
			}
			if msg.Text == "" || msg.HTML == "" {
				t.Fatalf("expected both text and html bodies, got text=%q html=%q", msg.Text, msg.HTML)
			}
			for _, want := range step.wantText {
				if !strings.Contains(msg.Text, want) {
					t.Errorf("Text missing %q: %q", want, msg.Text)
				}
				if !strings.Contains(msg.HTML, want) {
					t.Errorf("HTML missing %q: %q", want, msg.HTML)
				}
			}
		})
	}
}

func TestOrderTemplatesEscapeAndFormatDetails(t *testing.T) {
	sender := &templateSender{}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	estimated := time.Date(2026, time.December, 21, 18, 30, 0, 0, time.UTC)
	data := OrderEmailData{
		OrderNumber: "PZ-<1>",
		Items: []OrderEmailItem{
			{Name: `<script>alert("x")</script>`, Quantity: 1, LineTotalPaise: 12345},
			{Name: "Farmhouse", Quantity: 3, LineTotalPaise: 90000},
		},
		SubtotalPaise:       102345,
		DeliveryFeePaise:    4900,
		DiscountPaise:       5000,
		TaxPaise:            0,
		TotalPaise:          102245,
		EstimatedDeliveryAt: &estimated,
	}

	for _, tc := range []struct {
		name string
		send func() error
	}{
		{"placed", func() error { return notifier.SendOrderPlaced(ctx, "to@example.com", "Ada <b>", data) }},
		{"out_for_delivery", func() error { return notifier.SendOrderOutForDelivery(ctx, "to@example.com", "Ada <b>", data) }},
		{"delivered", func() error { return notifier.SendOrderDelivered(ctx, "to@example.com", "Ada <b>", data) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.send(); err != nil {
				t.Fatalf("send: %v", err)
			}
			msg := sender.last(t)
			if strings.Contains(msg.HTML, "<script>") {
				t.Errorf("HTML contains unescaped item name: %q", msg.HTML)
			}
			if strings.Contains(msg.HTML, "Ada <b>") {
				t.Errorf("HTML contains unescaped full name: %q", msg.HTML)
			}
			if strings.Contains(msg.HTML, "PZ-<1>") {
				t.Errorf("HTML contains unescaped order number: %q", msg.HTML)
			}
			for _, want := range []string{
				"&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;",
				"&lt;script&gt;",
				"Ada &lt;b&gt;",
				"PZ-&lt;1&gt;",
				"1x",
				"3x",
				"₹123.45",
				"₹900.00",
				"₹1023.45",
				"₹49.00",
				"₹50.00",
				"₹1022.45",
				"Estimated delivery: 21 Dec 2026 18:30 UTC",
			} {
				if !strings.Contains(msg.HTML, want) {
					t.Errorf("HTML missing %q: %q", want, msg.HTML)
				}
			}
			for _, want := range []string{
				"Hi Ada <b>,",
				"PZ-<1>",
				`<script>alert("x")</script>`,
				"₹123.45",
				"₹1022.45",
				"Estimated delivery: 21 Dec 2026 18:30 UTC",
			} {
				if !strings.Contains(msg.Text, want) {
					t.Errorf("Text missing %q: %q", want, msg.Text)
				}
			}
		})
	}
}

func TestOrderCancelledIncludesReasonAndRefund(t *testing.T) {
	sender := &templateSender{}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	reason := "  Customer changed mind <now>  "
	refundReason := "  Goodwill <refund>  "
	data := OrderEmailData{
		OrderNumber:        "PZ-2002",
		TotalPaise:         64700,
		CancellationReason: &reason,
		RefundAmountPaise:  64700,
		RefundReason:       &refundReason,
	}
	if err := notifier.SendOrderCancelled(ctx, "to@example.com", "Ada", data); err != nil {
		t.Fatalf("SendOrderCancelled: %v", err)
	}
	msg := sender.last(t)
	for _, want := range []string{"Customer changed mind <now>", "₹647.00", "Goodwill <refund>"} {
		if !strings.Contains(msg.Text, want) {
			t.Errorf("Text missing %q: %q", want, msg.Text)
		}
	}
	for _, want := range []string{"Customer changed mind &lt;now&gt;", "₹647.00", "Goodwill &lt;refund&gt;"} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("HTML missing %q: %q", want, msg.HTML)
		}
	}
	if strings.Contains(msg.HTML, "<now>") || strings.Contains(msg.HTML, "<refund>") {
		t.Errorf("HTML did not escape reasons: %q", msg.HTML)
	}

	// No refund or blank reasons should omit those sections.
	blank := "   "
	noRefund := OrderEmailData{OrderNumber: "PZ-2003", CancellationReason: &blank}
	if err := notifier.SendOrderCancelled(ctx, "to@example.com", "Ada", noRefund); err != nil {
		t.Fatalf("SendOrderCancelled without refund: %v", err)
	}
	msg = sender.last(t)
	if strings.Contains(msg.Text, "refund") || strings.Contains(msg.HTML, "refund") {
		t.Errorf("expected no refund text when amount is zero: text=%q html=%q", msg.Text, msg.HTML)
	}
	if strings.Contains(msg.Text, "Reason:") || strings.Contains(msg.HTML, "Reason:") {
		t.Errorf("expected blank reason to be omitted: text=%q html=%q", msg.Text, msg.HTML)
	}
}

func TestRefundProcessedTemplateDetails(t *testing.T) {
	sender := &templateSender{}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	reason := "  Damaged <item>  "
	data := RefundEmailData{
		OrderNumber:   "PZ-3003",
		AmountPaise:   12345,
		Reason:        &reason,
		PaymentStatus: "refunded",
		ProcessedAt:   time.Now(),
	}
	if err := notifier.SendRefundProcessed(ctx, "to@example.com", "", data); err != nil {
		t.Fatalf("SendRefundProcessed: %v", err)
	}
	msg := sender.last(t)
	if !strings.Contains(msg.Text, "Hi there,") || !strings.Contains(msg.HTML, "Hi there,") {
		t.Errorf("expected default greeting: text=%q html=%q", msg.Text, msg.HTML)
	}
	if !strings.Contains(msg.Text, "₹123.45") || !strings.Contains(msg.Text, "PZ-3003") {
		t.Errorf("Text missing amount/order: %q", msg.Text)
	}
	if !strings.Contains(msg.Text, "reason: Damaged <item>") {
		t.Errorf("Text missing reason: %q", msg.Text)
	}
	if !strings.Contains(msg.HTML, "reason: Damaged &lt;item&gt;") {
		t.Errorf("HTML missing escaped reason: %q", msg.HTML)
	}
	if strings.Contains(msg.HTML, "<item>") {
		t.Errorf("HTML did not escape reason: %q", msg.HTML)
	}
	if !strings.Contains(msg.Text, "Payment status: refunded") || !strings.Contains(msg.HTML, "Payment status: refunded") {
		t.Errorf("expected payment status: text=%q html=%q", msg.Text, msg.HTML)
	}

	// Blank reason and empty payment status should be omitted.
	blank := "  "
	if err := notifier.SendRefundProcessed(ctx, "to@example.com", "Ada", RefundEmailData{
		OrderNumber: "PZ-3004",
		AmountPaise: 500,
		Reason:      &blank,
	}); err != nil {
		t.Fatalf("SendRefundProcessed minimal: %v", err)
	}
	msg = sender.last(t)
	if strings.Contains(msg.Text, "reason:") || strings.Contains(msg.Text, "Payment status") {
		t.Errorf("expected optional sections omitted: %q", msg.Text)
	}
	if !strings.Contains(msg.Text, "₹5.00") {
		t.Errorf("expected paise formatting ₹5.00: %q", msg.Text)
	}
}

func TestContactTemplatesEscapeAndSubjectFallback(t *testing.T) {
	sender := &templateSender{}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	data := ContactEmailData{
		Subject: "Order <support>",
		Message: "My <pizza> arrived cold & late",
		Reply:   "Sorry! <b>Refund</b> is on its way",
	}
	if err := notifier.SendContactAck(ctx, "to@example.com", "Ada <script>", data); err != nil {
		t.Fatalf("SendContactAck: %v", err)
	}
	msg := sender.last(t)
	if !strings.Contains(msg.HTML, "Ada &lt;script&gt;") || strings.Contains(msg.HTML, "Ada <script>") {
		t.Errorf("HTML did not escape name: %q", msg.HTML)
	}
	if !strings.Contains(msg.HTML, "Order &lt;support&gt;") || !strings.Contains(msg.HTML, "My &lt;pizza&gt; arrived cold &amp; late") {
		t.Errorf("HTML did not escape subject/message: %q", msg.HTML)
	}
	if !strings.Contains(msg.Text, "Order <support>") || !strings.Contains(msg.Text, "My <pizza> arrived cold & late") {
		t.Errorf("Text should keep raw values: %q", msg.Text)
	}

	if err := notifier.SendContactReply(ctx, "to@example.com", "Ada", data); err != nil {
		t.Fatalf("SendContactReply: %v", err)
	}
	msg = sender.last(t)
	if msg.Subject != "Re: Order <support> - Pizzaiolo" {
		t.Errorf("Subject = %q", msg.Subject)
	}
	if !strings.Contains(msg.HTML, "Sorry! &lt;b&gt;Refund&lt;/b&gt; is on its way") || strings.Contains(msg.HTML, "<b>Refund</b>") {
		t.Errorf("HTML did not escape reply: %q", msg.HTML)
	}
	if !strings.Contains(msg.Text, "Sorry! <b>Refund</b> is on its way") {
		t.Errorf("Text should keep raw reply: %q", msg.Text)
	}

	// Empty subject falls back to a generic reply subject.
	if err := notifier.SendContactReply(ctx, "to@example.com", "Ada", ContactEmailData{Message: "Hello", Reply: "Hi"}); err != nil {
		t.Fatalf("SendContactReply empty subject: %v", err)
	}
	msg = sender.last(t)
	if msg.Subject != "Re: Your message to Pizzaiolo - Pizzaiolo" {
		t.Errorf("Subject = %q", msg.Subject)
	}
}

func TestOptionalUpdateSuppressedWhenDisabled(t *testing.T) {
	sender := &templateSender{}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	if err := notifier.SendOptionalUpdate(ctx, "to@example.com", "Ada", false, "Weekend offer", "20% off"); err != nil {
		t.Fatalf("SendOptionalUpdate disabled: %v", err)
	}
	if len(sender.messages) != 0 {
		t.Fatalf("expected no message when notifications disabled, got %d", len(sender.messages))
	}

	if err := notifier.SendOptionalUpdate(ctx, "to@example.com", "Ada <x>", true, "Offer <today>", "Line one <b>\nLine two"); err != nil {
		t.Fatalf("SendOptionalUpdate enabled: %v", err)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(sender.messages))
	}
	msg := sender.last(t)
	if msg.Template != TemplateOptionalUpdate || msg.Subject != "Offer <today>" {
		t.Errorf("unexpected message: %+v", msg)
	}
	for _, want := range []string{"Ada &lt;x&gt;", "Offer &lt;today&gt;", "Line one &lt;b&gt;<br>Line two"} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("HTML missing %q: %q", want, msg.HTML)
		}
	}
	if strings.Contains(msg.HTML, "<x>") || strings.Contains(msg.HTML, "<today>") || strings.Contains(msg.HTML, "<b>") {
		t.Errorf("HTML did not escape optional update: %q", msg.HTML)
	}
	if !strings.Contains(msg.Text, "Hi Ada <x>,") || !strings.Contains(msg.Text, "Line one <b>\nLine two") {
		t.Errorf("unexpected text body: %q", msg.Text)
	}
}

func TestNotifierPropagatesSenderErrors(t *testing.T) {
	sender := &templateSender{err: errors.New("sender down")}
	notifier := NewNotifier(sender)
	ctx := context.Background()

	calls := []func() error{
		func() error { return notifier.SendVerificationOTP(ctx, "a@example.com", "Ada", "123456", time.Minute) },
		func() error { return notifier.SendPasswordReset(ctx, "a@example.com", "Ada", "https://x", time.Minute) },
		func() error {
			return notifier.SendOrderPlaced(ctx, "a@example.com", "Ada", OrderEmailData{OrderNumber: "PZ-1"})
		},
		func() error {
			return notifier.SendOrderOutForDelivery(ctx, "a@example.com", "Ada", OrderEmailData{OrderNumber: "PZ-1"})
		},
		func() error {
			return notifier.SendOrderDelivered(ctx, "a@example.com", "Ada", OrderEmailData{OrderNumber: "PZ-1"})
		},
		func() error {
			return notifier.SendOrderCancelled(ctx, "a@example.com", "Ada", OrderEmailData{OrderNumber: "PZ-1"})
		},
		func() error {
			return notifier.SendRefundProcessed(ctx, "a@example.com", "Ada", RefundEmailData{OrderNumber: "PZ-1", AmountPaise: 100})
		},
		func() error {
			return notifier.SendContactAck(ctx, "a@example.com", "Ada", ContactEmailData{Subject: "Feedback", Message: "Hi"})
		},
		func() error {
			return notifier.SendContactReply(ctx, "a@example.com", "Ada", ContactEmailData{Subject: "Feedback", Message: "Hi", Reply: "Hello"})
		},
		func() error { return notifier.SendOptionalUpdate(ctx, "a@example.com", "Ada", true, "Subject", "Body") },
	}
	for i, call := range calls {
		if err := call(); !errors.Is(err, sender.err) {
			t.Errorf("call %d error = %v, want sender error", i, err)
		}
	}
}

func TestNotifierNilSafety(t *testing.T) {
	ctx := context.Background()
	var nilNotifier *LogNotifier
	if err := nilNotifier.SendVerificationOTP(ctx, "a@example.com", "Ada", "123456", time.Minute); err != nil {
		t.Errorf("nil receiver send error = %v", err)
	}
	empty := &LogNotifier{}
	if err := empty.SendPasswordReset(ctx, "a@example.com", "Ada", "https://x", time.Minute); err != nil {
		t.Errorf("nil sender send error = %v", err)
	}
	fallback := NewNotifier(nil)
	if _, ok := fallback.sender.(*LogSender); !ok {
		t.Fatalf("NewNotifier(nil) sender = %T, want *LogSender", fallback.sender)
	}
	if err := fallback.SendContactAck(ctx, "a@example.com", "", ContactEmailData{Subject: "Feedback", Message: "Hi"}); err != nil {
		t.Errorf("fallback notifier send error = %v", err)
	}
}

func TestFormatPaise(t *testing.T) {
	cases := []struct {
		paise int64
		want  string
	}{
		{0, "₹0.00"},
		{5, "₹0.05"},
		{99, "₹0.99"},
		{100, "₹1.00"},
		{12345, "₹123.45"},
		{64700, "₹647.00"},
		{-12345, "-₹123.45"},
		{-5, "-₹0.05"},
	}
	for _, tc := range cases {
		if got := formatPaise(tc.paise); got != tc.want {
			t.Errorf("formatPaise(%d) = %q, want %q", tc.paise, got, tc.want)
		}
	}
}

func TestFormatExpiry(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "a short time"},
		{-time.Minute, "a short time"},
		{time.Hour, "1 hour"},
		{2 * time.Hour, "2 hours"},
		{time.Minute, "1 minute"},
		{10 * time.Minute, "10 minutes"},
		{90 * time.Second, "1m30s"},
	}
	for _, tc := range cases {
		if got := formatExpiry(tc.d); got != tc.want {
			t.Errorf("formatExpiry(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestDisplayName(t *testing.T) {
	cases := map[string]string{
		"":             "there",
		"   ":          "there",
		" Ada ":        "Ada",
		"Ada Lovelace": "Ada Lovelace",
	}
	for input, want := range cases {
		if got := displayName(input); got != want {
			t.Errorf("displayName(%q) = %q, want %q", input, got, want)
		}
	}
}
