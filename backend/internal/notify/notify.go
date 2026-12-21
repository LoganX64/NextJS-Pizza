// Package notify renders and delivers transactional and optional emails.
// Senders are selected by EMAIL_DRIVER: log (metadata-only dev/test sink),
// resend (HTTP API) or smtp. The Notifier interface is transport-agnostic so
// switching drivers never requires handler changes.
//
//nolint:misspell // API contract uses British spelling ("cancelled")
package notify

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
)

// Template names used in Message.Template and captured test messages.
const (
	TemplateVerificationOTP     = "email_verification_otp"
	TemplatePasswordReset       = "password_reset"
	TemplateOrderPlaced         = "order_placed"
	TemplateOrderOutForDelivery = "order_out_for_delivery"
	TemplateOrderDelivered      = "order_delivered"
	TemplateOrderCancelled      = "order_cancelled"
	TemplateRefundProcessed     = "refund_processed"
	TemplateContactAck          = "contact_acknowledgement"
	TemplateContactReply        = "contact_reply"
	TemplateOptionalUpdate      = "optional_update"
)

// Message is a rendered email ready for delivery.
type Message struct {
	Template string
	To       string
	Subject  string
	Text     string
	HTML     string
}

// Sender delivers a rendered Message.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// OrderEmailItem is one order line rendered in an order email.
type OrderEmailItem struct {
	Name           string
	Quantity       int
	LineTotalPaise int64
}

// OrderEmailData carries the order snapshot rendered into order emails.
type OrderEmailData struct {
	OrderNumber         string
	Items               []OrderEmailItem
	SubtotalPaise       int64
	DeliveryFeePaise    int64
	DiscountPaise       int64
	TaxPaise            int64
	TotalPaise          int64
	Currency            string
	EstimatedDeliveryAt *time.Time
	CancellationReason  *string
	RefundAmountPaise   int64
	RefundReason        *string
}

// RefundEmailData carries the refund snapshot rendered into refund emails.
type RefundEmailData struct {
	OrderNumber   string
	AmountPaise   int64
	Reason        *string
	PaymentStatus string
	ProcessedAt   time.Time
}

// ContactEmailData carries the contact message and optional admin reply.
type ContactEmailData struct {
	Subject string
	Message string
	Reply   string
}

// Notifier builds and sends transactional and optional emails. Transactional
// methods always send; SendOptionalUpdate is suppressed when
// notificationsEnabled is false (D67).
type Notifier interface {
	SendVerificationOTP(ctx context.Context, to, fullName, code string, expiresIn time.Duration) error
	SendPasswordReset(ctx context.Context, to, fullName, link string, expiresIn time.Duration) error
	SendOrderPlaced(ctx context.Context, to, fullName string, data OrderEmailData) error
	SendOrderOutForDelivery(ctx context.Context, to, fullName string, data OrderEmailData) error
	SendOrderDelivered(ctx context.Context, to, fullName string, data OrderEmailData) error
	SendOrderCancelled(ctx context.Context, to, fullName string, data OrderEmailData) error
	SendRefundProcessed(ctx context.Context, to, fullName string, data RefundEmailData) error
	SendContactAck(ctx context.Context, to, name string, data ContactEmailData) error
	SendContactReply(ctx context.Context, to, name string, data ContactEmailData) error
	SendOptionalUpdate(ctx context.Context, to, fullName string, notificationsEnabled bool, subject, body string) error
}

// Enqueuer schedules a best-effort background job. Enqueue must never block the
// caller; it returns false when the job could not be accepted.
type Enqueuer interface {
	Enqueue(name string, fn func(context.Context) error) bool
}

// LogSender logs only message metadata, never recipients, subjects, or bodies.
type LogSender struct {
	logger *slog.Logger
}

// NewLogSender creates a LogSender. A nil logger falls back to slog.Default.
func NewLogSender(logger *slog.Logger) *LogSender {
	return &LogSender{logger: logger}
}

// Send logs delivery metadata at Info level. Message contents are intentionally
// omitted.
func (s *LogSender) Send(ctx context.Context, msg Message) error {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.InfoContext(ctx, "email delivery (log driver)",
		"template", msg.Template,
		"text_bytes", len(msg.Text),
		"html_bytes", len(msg.HTML),
	)
	return nil
}

// LogNotifier renders emails and hands them to a Sender.
type LogNotifier struct {
	sender Sender
}

// NewLogNotifier creates a LogNotifier backed by a LogSender.
func NewLogNotifier(logger *slog.Logger) *LogNotifier {
	return &LogNotifier{sender: NewLogSender(logger)}
}

// NewNotifier creates a notifier backed by an arbitrary Sender.
func NewNotifier(sender Sender) *LogNotifier {
	if sender == nil {
		sender = NewLogSender(nil)
	}
	return &LogNotifier{sender: sender}
}

// FromConfig builds the notifier selected by EMAIL_DRIVER. Unknown or empty
// drivers fall back to the metadata-only log driver.
func FromConfig(cfg *config.Config, logger *slog.Logger) Notifier {
	if cfg == nil {
		return NewLogNotifier(logger)
	}
	from := strings.TrimSpace(cfg.EmailFrom)
	replyTo := strings.TrimSpace(cfg.EmailReplyTo)
	switch strings.ToLower(strings.TrimSpace(cfg.EmailDriver)) {
	case "resend":
		sender := NewResendSender(cfg.ResendAPIKey, from, replyTo)
		return NewNotifier(sender)
	case "smtp":
		sender := &SMTPSender{
			Host:     cfg.SMTPHost,
			Port:     cfg.SMTPPort,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			TLSMode:  cfg.SMTPTLS,
			From:     from,
			ReplyTo:  replyTo,
		}
		return NewNotifier(sender)
	default:
		return NewLogNotifier(logger)
	}
}

func (n *LogNotifier) send(ctx context.Context, msg Message) error {
	if n == nil || n.sender == nil {
		return nil
	}
	return n.sender.Send(ctx, msg)
}

// SendVerificationOTP renders and sends an email verification code.
func (n *LogNotifier) SendVerificationOTP(ctx context.Context, to, fullName, code string, expiresIn time.Duration) error {
	expiry := formatExpiry(expiresIn)
	name := displayName(fullName)
	escapedName := html.EscapeString(name)
	escapedCode := html.EscapeString(code)
	escapedExpiry := html.EscapeString(expiry)

	text := fmt.Sprintf(
		"Hi %s,\n\nYour Pizzaiolo verification code is %s. It expires in %s.\n\nIf you did not request this, you can ignore this email.\n",
		name, code, expiry,
	)
	htmlBody := fmt.Sprintf(
		"<p>Hi %s,</p><p>Your Pizzaiolo verification code is <strong>%s</strong>. It expires in %s.</p><p>If you did not request this, you can ignore this email.</p>",
		escapedName, escapedCode, escapedExpiry,
	)
	return n.send(ctx, Message{
		Template: TemplateVerificationOTP,
		To:       to,
		Subject:  "Your Pizzaiolo verification code",
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendPasswordReset renders and sends a password reset link.
func (n *LogNotifier) SendPasswordReset(ctx context.Context, to, fullName, link string, expiresIn time.Duration) error {
	expiry := formatExpiry(expiresIn)
	name := displayName(fullName)
	escapedName := html.EscapeString(name)
	escapedLink := html.EscapeString(link)
	escapedExpiry := html.EscapeString(expiry)

	text := fmt.Sprintf(
		"Hi %s,\n\nReset your Pizzaiolo password using this link: %s\n\nThis link expires in %s. If you did not request this, you can ignore this email.\n",
		name, link, expiry,
	)
	htmlBody := fmt.Sprintf(
		"<p>Hi %s,</p><p>Reset your Pizzaiolo password using this link: <a href=\"%s\">%s</a></p><p>This link expires in %s. If you did not request this, you can ignore this email.</p>",
		escapedName, escapedLink, escapedLink, escapedExpiry,
	)
	return n.send(ctx, Message{
		Template: TemplatePasswordReset,
		To:       to,
		Subject:  "Reset your Pizzaiolo password",
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendOrderPlaced renders and sends the order confirmation after payment capture.
func (n *LogNotifier) SendOrderPlaced(ctx context.Context, to, fullName string, data OrderEmailData) error {
	name := displayName(fullName)
	text, htmlBody := renderOrderSummary(name, data, "Your order is confirmed", "We have received your payment and started preparing your order.")
	return n.send(ctx, Message{
		Template: TemplateOrderPlaced,
		To:       to,
		Subject:  fmt.Sprintf("Your Pizzaiolo order %s is confirmed", data.OrderNumber),
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendOrderOutForDelivery renders and sends the out-for-delivery update.
func (n *LogNotifier) SendOrderOutForDelivery(ctx context.Context, to, fullName string, data OrderEmailData) error {
	name := displayName(fullName)
	text, htmlBody := renderOrderSummary(name, data, "Your order is out for delivery", "Your Pizzaiolo order is on its way.")
	return n.send(ctx, Message{
		Template: TemplateOrderOutForDelivery,
		To:       to,
		Subject:  fmt.Sprintf("Your Pizzaiolo order %s is out for delivery", data.OrderNumber),
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendOrderDelivered renders and sends the delivered update.
func (n *LogNotifier) SendOrderDelivered(ctx context.Context, to, fullName string, data OrderEmailData) error {
	name := displayName(fullName)
	text, htmlBody := renderOrderSummary(name, data, "Your order has been delivered", "Enjoy your meal!")
	return n.send(ctx, Message{
		Template: TemplateOrderDelivered,
		To:       to,
		Subject:  fmt.Sprintf("Your Pizzaiolo order %s has been delivered", data.OrderNumber),
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendOrderCancelled renders and sends the cancellation confirmation, including
// refund details when the cancellation issued a refund.
func (n *LogNotifier) SendOrderCancelled(ctx context.Context, to, fullName string, data OrderEmailData) error {
	name := displayName(fullName)
	escapedName := html.EscapeString(name)
	var text, htmlBody strings.Builder

	fmt.Fprintf(&text, "Hi %s,\n\nYour Pizzaiolo order %s has been cancelled.\n", name, data.OrderNumber)
	fmt.Fprintf(&htmlBody, "<p>Hi %s,</p><p>Your Pizzaiolo order <strong>%s</strong> has been cancelled.</p>",
		escapedName, html.EscapeString(data.OrderNumber))
	if data.CancellationReason != nil && strings.TrimSpace(*data.CancellationReason) != "" {
		reason := strings.TrimSpace(*data.CancellationReason)
		fmt.Fprintf(&text, "\nReason: %s\n", reason)
		fmt.Fprintf(&htmlBody, "<p>Reason: %s</p>", html.EscapeString(reason))
	}
	if data.RefundAmountPaise > 0 {
		amount := formatPaise(data.RefundAmountPaise)
		fmt.Fprintf(&text, "\nA refund of %s has been processed to your original payment method.\n", amount)
		fmt.Fprintf(&htmlBody, "<p>A refund of <strong>%s</strong> has been processed to your original payment method.</p>", html.EscapeString(amount))
		if data.RefundReason != nil && strings.TrimSpace(*data.RefundReason) != "" {
			refundReason := strings.TrimSpace(*data.RefundReason)
			fmt.Fprintf(&text, "Refund reason: %s\n", refundReason)
			fmt.Fprintf(&htmlBody, "<p>Refund reason: %s</p>", html.EscapeString(refundReason))
		}
	}
	text.WriteString("\nIf you have any questions, reply to this email.\n")
	htmlBody.WriteString("<p>If you have any questions, reply to this email.</p>")

	return n.send(ctx, Message{
		Template: TemplateOrderCancelled,
		To:       to,
		Subject:  fmt.Sprintf("Your Pizzaiolo order %s was cancelled", data.OrderNumber),
		Text:     text.String(),
		HTML:     htmlBody.String(),
	})
}

// SendRefundProcessed renders and sends a processed refund confirmation.
func (n *LogNotifier) SendRefundProcessed(ctx context.Context, to, fullName string, data RefundEmailData) error {
	name := displayName(fullName)
	amount := formatPaise(data.AmountPaise)
	text := fmt.Sprintf("Hi %s,\n\nA refund of %s for order %s has been processed", name, amount, data.OrderNumber)
	htmlBody := fmt.Sprintf("<p>Hi %s,</p><p>A refund of <strong>%s</strong> for order <strong>%s</strong> has been processed",
		html.EscapeString(name), html.EscapeString(amount), html.EscapeString(data.OrderNumber))
	if data.Reason != nil && strings.TrimSpace(*data.Reason) != "" {
		reason := strings.TrimSpace(*data.Reason)
		text += fmt.Sprintf(" (reason: %s)", reason)
		htmlBody += fmt.Sprintf(" (reason: %s)", html.EscapeString(reason))
	}
	if data.PaymentStatus != "" {
		text += fmt.Sprintf(". Payment status: %s", data.PaymentStatus)
		htmlBody += fmt.Sprintf(". Payment status: %s", html.EscapeString(data.PaymentStatus))
	}
	text += ".\n\nPlease allow 5-7 business days for the refund to appear on your statement.\n"
	htmlBody += ".</p><p>Please allow 5-7 business days for the refund to appear on your statement.</p>"
	return n.send(ctx, Message{
		Template: TemplateRefundProcessed,
		To:       to,
		Subject:  fmt.Sprintf("Refund processed for order %s", data.OrderNumber),
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendContactAck renders and sends the contact form acknowledgement.
func (n *LogNotifier) SendContactAck(ctx context.Context, to, name string, data ContactEmailData) error {
	display := displayName(name)
	escapedDisplay := html.EscapeString(display)
	escapedSubject := html.EscapeString(data.Subject)
	escapedMessage := html.EscapeString(data.Message)

	text := fmt.Sprintf(
		"Hi %s,\n\nThanks for contacting Pizzaiolo. We have received your message about \"%s\" and will get back to you soon.\n\nYour message:\n%s\n",
		display, data.Subject, data.Message,
	)
	htmlBody := fmt.Sprintf(
		"<p>Hi %s,</p><p>Thanks for contacting Pizzaiolo. We have received your message about <strong>%s</strong> and will get back to you soon.</p><blockquote>%s</blockquote>",
		escapedDisplay, escapedSubject, escapedMessage,
	)
	return n.send(ctx, Message{
		Template: TemplateContactAck,
		To:       to,
		Subject:  "We received your message - Pizzaiolo",
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendContactReply renders and sends an admin reply to a contact message.
func (n *LogNotifier) SendContactReply(ctx context.Context, to, name string, data ContactEmailData) error {
	display := displayName(name)
	escapedDisplay := html.EscapeString(display)
	escapedReply := html.EscapeString(data.Reply)
	escapedSubject := html.EscapeString(data.Subject)
	escapedMessage := html.EscapeString(data.Message)

	text := fmt.Sprintf(
		"Hi %s,\n\nThank you for contacting Pizzaiolo. Here is our reply regarding \"%s\":\n\n%s\n\nYour original message:\n%s\n",
		display, data.Subject, data.Reply, data.Message,
	)
	htmlBody := fmt.Sprintf(
		"<p>Hi %s,</p><p>Thank you for contacting Pizzaiolo. Here is our reply regarding <strong>%s</strong>:</p><p>%s</p><p>Your original message:</p><blockquote>%s</blockquote>",
		escapedDisplay, escapedSubject, escapedReply, escapedMessage,
	)
	subject := "Re: " + data.Subject
	if strings.TrimSpace(data.Subject) == "" {
		subject = "Re: Your message to Pizzaiolo"
	}
	return n.send(ctx, Message{
		Template: TemplateContactReply,
		To:       to,
		Subject:  subject + " - Pizzaiolo",
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendOptionalUpdate renders and sends an optional/marketing update. When
// notificationsEnabled is false the message is suppressed (D67).
func (n *LogNotifier) SendOptionalUpdate(ctx context.Context, to, fullName string, notificationsEnabled bool, subject, body string) error {
	if !notificationsEnabled {
		return nil
	}
	name := displayName(fullName)
	escapedName := html.EscapeString(name)
	escapedBody := html.EscapeString(body)
	escapedBodyHTML := strings.ReplaceAll(escapedBody, "\n", "<br>")
	text := fmt.Sprintf("Hi %s,\n\n%s\n\n%s\n", name, subject, body)
	htmlBody := fmt.Sprintf("<p>Hi %s,</p><p>%s</p><p>%s</p>", escapedName, html.EscapeString(subject), escapedBodyHTML)
	return n.send(ctx, Message{
		Template: TemplateOptionalUpdate,
		To:       to,
		Subject:  subject,
		Text:     text,
		HTML:     htmlBody,
	})
}

func renderOrderSummary(name string, data OrderEmailData, heading, intro string) (string, string) {
	escapedName := html.EscapeString(name)
	escapedNumber := html.EscapeString(data.OrderNumber)

	var text, htmlBody strings.Builder
	fmt.Fprintf(&text, "Hi %s,\n\n%s for order %s.\n%s\n", name, heading, data.OrderNumber, intro)
	fmt.Fprintf(&htmlBody, "<p>Hi %s,</p><p><strong>%s</strong> for order <strong>%s</strong>.</p><p>%s</p>",
		escapedName, html.EscapeString(heading), escapedNumber, html.EscapeString(intro))

	if len(data.Items) > 0 {
		text.WriteString("\nItems:\n")
		htmlBody.WriteString("<ul>")
		for _, item := range data.Items {
			fmt.Fprintf(&text, "- %dx %s (%s)\n", item.Quantity, item.Name, formatPaise(item.LineTotalPaise))
			fmt.Fprintf(&htmlBody, "<li>%dx %s (%s)</li>",
				item.Quantity, html.EscapeString(item.Name), html.EscapeString(formatPaise(item.LineTotalPaise)))
		}
		htmlBody.WriteString("</ul>")
	}

	fmt.Fprintf(&text, "\nSubtotal: %s\nDelivery fee: %s\nDiscount: %s\nTax: %s\nTotal: %s\n",
		formatPaise(data.SubtotalPaise), formatPaise(data.DeliveryFeePaise),
		formatPaise(data.DiscountPaise), formatPaise(data.TaxPaise), formatPaise(data.TotalPaise))
	fmt.Fprintf(&htmlBody, "<p>Subtotal: %s<br>Delivery fee: %s<br>Discount: %s<br>Tax: %s<br><strong>Total: %s</strong></p>",
		html.EscapeString(formatPaise(data.SubtotalPaise)), html.EscapeString(formatPaise(data.DeliveryFeePaise)),
		html.EscapeString(formatPaise(data.DiscountPaise)), html.EscapeString(formatPaise(data.TaxPaise)),
		html.EscapeString(formatPaise(data.TotalPaise)))

	if data.EstimatedDeliveryAt != nil {
		when := data.EstimatedDeliveryAt.UTC().Format("02 Jan 2006 15:04 UTC")
		fmt.Fprintf(&text, "\nEstimated delivery: %s\n", when)
		fmt.Fprintf(&htmlBody, "<p>Estimated delivery: %s</p>", html.EscapeString(when))
	}
	return text.String(), htmlBody.String()
}

func displayName(fullName string) string {
	name := strings.TrimSpace(fullName)
	if name == "" {
		return "there"
	}
	return name
}

func formatPaise(paise int64) string {
	sign := ""
	if paise < 0 {
		sign = "-"
		paise = -paise
	}
	return fmt.Sprintf("%s₹%d.%02d", sign, paise/100, paise%100)
}

func formatExpiry(d time.Duration) string {
	if d <= 0 {
		return "a short time"
	}
	if d%time.Hour == 0 {
		hours := int(d / time.Hour)
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	}
	if d%time.Minute == 0 {
		minutes := int(d / time.Minute)
		if minutes == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", minutes)
	}
	return d.String()
}
