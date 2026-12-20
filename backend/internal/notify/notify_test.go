package notify

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLogSenderLogsOnlyMetadata(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	sender := NewLogSender(logger)

	msg := Message{
		Template: "email_verification_otp",
		To:       "recipient-secret@example.com",
		Subject:  "Subject Secret Value",
		Text:     "Your secret code is 424242 and this is body text.",
		HTML:     "<p>Your secret code is <b>424242</b></p>",
	}
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "email delivery (log driver)") {
		t.Fatalf("expected log message in output: %q", out)
	}
	for _, want := range []string{"template=email_verification_otp", "text_bytes=", "html_bytes="} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in logs: %q", want, out)
		}
	}
	for _, secret := range []string{
		"recipient-secret@example.com",
		"Subject Secret Value",
		"424242",
		"Your secret code",
		"<p>",
	} {
		if strings.Contains(out, secret) {
			t.Errorf("logs leaked sensitive content %q: %q", secret, out)
		}
	}
}

func TestLogSenderNilLogger(t *testing.T) {
	sender := NewLogSender(nil)
	if err := sender.Send(context.Background(), Message{Template: "test"}); err != nil {
		t.Fatalf("Send with nil logger: %v", err)
	}
}

type recordingSender struct {
	messages []Message
}

func (r *recordingSender) Send(_ context.Context, msg Message) error {
	r.messages = append(r.messages, msg)
	return nil
}

func TestLogNotifierVerificationOTP(t *testing.T) {
	rec := &recordingSender{}
	notifier := &LogNotifier{sender: rec}

	code := "135790"
	err := notifier.SendVerificationOTP(context.Background(), "user@example.com", "Ada <script>", code, 10*time.Minute)
	if err != nil {
		t.Fatalf("SendVerificationOTP: %v", err)
	}
	if len(rec.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(rec.messages))
	}
	msg := rec.messages[0]
	if msg.Template != "email_verification_otp" {
		t.Errorf("Template = %q", msg.Template)
	}
	if msg.To != "user@example.com" {
		t.Errorf("To = %q", msg.To)
	}
	if msg.Subject != "Your Pizzaiolo verification code" {
		t.Errorf("Subject = %q", msg.Subject)
	}
	if !strings.Contains(msg.Text, code) {
		t.Errorf("Text missing code: %q", msg.Text)
	}
	if !strings.Contains(msg.HTML, code) {
		t.Errorf("HTML missing code: %q", msg.HTML)
	}
	if !strings.Contains(msg.Text, "10 minutes") || !strings.Contains(msg.HTML, "10 minutes") {
		t.Errorf("expected expiry in bodies: text=%q html=%q", msg.Text, msg.HTML)
	}
	if strings.Contains(msg.HTML, "<script>") {
		t.Errorf("HTML did not escape full name: %q", msg.HTML)
	}
	if !strings.Contains(msg.HTML, "&lt;script&gt;") {
		t.Errorf("expected escaped full name in HTML: %q", msg.HTML)
	}
}

func TestLogNotifierPasswordReset(t *testing.T) {
	rec := &recordingSender{}
	notifier := &LogNotifier{sender: rec}

	link := "https://pizzaiolo.example/reset?token=abc123&next=home"
	err := notifier.SendPasswordReset(context.Background(), "user@example.com", "Ada", link, time.Hour)
	if err != nil {
		t.Fatalf("SendPasswordReset: %v", err)
	}
	if len(rec.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(rec.messages))
	}
	msg := rec.messages[0]
	if msg.Template != "password_reset" {
		t.Errorf("Template = %q", msg.Template)
	}
	if msg.Subject != "Reset your Pizzaiolo password" {
		t.Errorf("Subject = %q", msg.Subject)
	}
	if !strings.Contains(msg.Text, link) {
		t.Errorf("Text missing raw link: %q", msg.Text)
	}
	escapedLink := "https://pizzaiolo.example/reset?token=abc123&amp;next=home"
	if !strings.Contains(msg.HTML, escapedLink) {
		t.Errorf("HTML missing escaped link %q: %q", escapedLink, msg.HTML)
	}
	if strings.Contains(msg.HTML, "&next=home") && !strings.Contains(msg.HTML, "&amp;next=home") {
		t.Errorf("HTML link not escaped: %q", msg.HTML)
	}
	if !strings.Contains(msg.Text, "1 hour") || !strings.Contains(msg.HTML, "1 hour") {
		t.Errorf("expected expiry in bodies: text=%q html=%q", msg.Text, msg.HTML)
	}
}

func TestNewLogNotifierUsesLogSender(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	notifier := NewLogNotifier(logger)
	if err := notifier.SendVerificationOTP(context.Background(), "to@example.com", "Ada", "999999", time.Minute); err != nil {
		t.Fatalf("SendVerificationOTP: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "email delivery (log driver)") {
		t.Fatalf("expected log sender output, got %q", out)
	}
	if strings.Contains(out, "999999") || strings.Contains(out, "to@example.com") {
		t.Fatalf("log output leaked sensitive data: %q", out)
	}
}
