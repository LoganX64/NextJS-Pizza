// Package notify delivers transactional emails (verification codes and
// password reset links). The log driver only records metadata so secrets are
// never written to logs.
package notify

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"time"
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

// Notifier builds and sends transactional emails.
type Notifier interface {
	SendVerificationOTP(ctx context.Context, to, fullName, code string, expiresIn time.Duration) error
	SendPasswordReset(ctx context.Context, to, fullName, link string, expiresIn time.Duration) error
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
	logger.Info("email delivery (log driver)",
		"template", msg.Template,
		"text_bytes", len(msg.Text),
		"html_bytes", len(msg.HTML),
	)
	return nil
}

// LogNotifier renders transactional emails and hands them to a Sender.
type LogNotifier struct {
	sender Sender
}

// NewLogNotifier creates a LogNotifier backed by a LogSender.
func NewLogNotifier(logger *slog.Logger) *LogNotifier {
	return &LogNotifier{sender: NewLogSender(logger)}
}

// SendVerificationOTP renders and sends an email verification code.
func (n *LogNotifier) SendVerificationOTP(ctx context.Context, to, fullName, code string, expiresIn time.Duration) error {
	expiry := formatExpiry(expiresIn)
	name := fullName
	if name == "" {
		name = "there"
	}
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
	return n.sender.Send(ctx, Message{
		Template: "email_verification_otp",
		To:       to,
		Subject:  "Your Pizzaiolo verification code",
		Text:     text,
		HTML:     htmlBody,
	})
}

// SendPasswordReset renders and sends a password reset link.
func (n *LogNotifier) SendPasswordReset(ctx context.Context, to, fullName, link string, expiresIn time.Duration) error {
	expiry := formatExpiry(expiresIn)
	name := fullName
	if name == "" {
		name = "there"
	}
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
	return n.sender.Send(ctx, Message{
		Template: "password_reset",
		To:       to,
		Subject:  "Reset your Pizzaiolo password",
		Text:     text,
		HTML:     htmlBody,
	})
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
