package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// DefaultResendEndpoint is the Resend transactional email API endpoint.
const DefaultResendEndpoint = "https://api.resend.com/emails"

const defaultSenderTimeout = 10 * time.Second

// ResendSender delivers messages through the Resend HTTP API.
type ResendSender struct {
	APIKey     string
	From       string
	ReplyTo    string
	Endpoint   string
	HTTPClient *http.Client
}

// NewResendSender creates a ResendSender with the default endpoint.
func NewResendSender(apiKey, from, replyTo string) *ResendSender {
	return &ResendSender{
		APIKey:   strings.TrimSpace(apiKey),
		From:     strings.TrimSpace(from),
		ReplyTo:  strings.TrimSpace(replyTo),
		Endpoint: DefaultResendEndpoint,
	}
}

type resendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
	ReplyTo string   `json:"reply_to,omitempty"`
}

// Send posts one rendered message to the Resend API. Non-2xx responses return
// an error containing only the status code so bodies never leak PII.
func (s *ResendSender) Send(ctx context.Context, msg Message) error {
	endpoint := strings.TrimSpace(s.Endpoint)
	if endpoint == "" {
		endpoint = DefaultResendEndpoint
	}
	payload, err := json.Marshal(resendRequest{
		From:    s.From,
		To:      []string{msg.To},
		Subject: msg.Subject,
		HTML:    msg.HTML,
		Text:    msg.Text,
		ReplyTo: s.ReplyTo,
	})
	if err != nil {
		return fmt.Errorf("resend: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("resend: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.APIKey)
	req.Header.Set("Content-Type", "application/json")

	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultSenderTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("resend: request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("resend: unexpected status %d", resp.StatusCode)
	}
	return nil
}

// SMTPSender delivers messages through an SMTP server. TLSMode selects
// implicit TLS ("tls"), STARTTLS ("starttls") or plaintext ("none").
type SMTPSender struct {
	Host     string
	Port     int
	Username string
	Password string
	TLSMode  string
	From     string
	ReplyTo  string
	Timeout  time.Duration
}

// Send connects to the configured SMTP server and submits one multipart
// message. Authentication is used only when Username is set.
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	host := strings.TrimSpace(s.Host)
	if host == "" {
		return errors.New("smtp: host is required")
	}
	port := s.Port
	if port <= 0 {
		port = 587
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultSenderTimeout
	}
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: timeout}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}

	mode := strings.ToLower(strings.TrimSpace(s.TLSMode))
	if mode == "" {
		mode = "starttls"
	}

	var conn net.Conn
	var err error
	if mode == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp: dial: %w", err)
	}
	_ = conn.SetDeadline(deadline)
	defer func() { _ = conn.Close() }()

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("smtp: handshake: %w", err)
	}
	defer func() { _ = client.Close() }()

	if mode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("smtp: server does not support STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("smtp: starttls: %w", err)
		}
	}
	if strings.TrimSpace(s.Username) != "" {
		auth := smtp.PlainAuth("", s.Username, s.Password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp: auth: %w", err)
		}
	}

	fromAddress := strings.TrimSpace(s.From)
	if parsed, parseErr := mail.ParseAddress(fromAddress); parseErr == nil {
		fromAddress = parsed.Address
	}
	toAddress := strings.TrimSpace(msg.To)
	if parsed, parseErr := mail.ParseAddress(toAddress); parseErr == nil {
		toAddress = parsed.Address
	}
	if err := client.Mail(fromAddress); err != nil {
		return fmt.Errorf("smtp: mail from: %w", err)
	}
	if err := client.Rcpt(toAddress); err != nil {
		return fmt.Errorf("smtp: rcpt to: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp: data: %w", err)
	}
	raw := buildMIMEMessage(s.From, s.ReplyTo, msg)
	if _, err := writer.Write(raw); err != nil {
		_ = writer.Close()
		return fmt.Errorf("smtp: write message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("smtp: finish message: %w", err)
	}
	_ = client.Quit()
	return nil
}

const mimeBoundary = "pizzaiolo-alt-boundary"

func sanitizeHeader(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

func encodeHeader(value string) string {
	value = sanitizeHeader(value)
	for _, r := range value {
		if r > 127 {
			return mime.QEncoding.Encode("utf-8", value)
		}
	}
	return value
}

func buildMIMEMessage(from, replyTo string, msg Message) []byte {
	var buf bytes.Buffer
	writeHeader := func(key, value string) {
		fmt.Fprintf(&buf, "%s: %s\r\n", key, encodeHeader(value))
	}
	writeHeader("From", from)
	writeHeader("To", msg.To)
	if strings.TrimSpace(replyTo) != "" {
		writeHeader("Reply-To", replyTo)
	}
	writeHeader("Subject", msg.Subject)
	buf.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%q\r\n", mimeBoundary)
	buf.WriteString("\r\n")

	writePart := func(contentType, body string) {
		fmt.Fprintf(&buf, "--%s\r\n", mimeBoundary)
		fmt.Fprintf(&buf, "Content-Type: %s; charset=utf-8\r\n", contentType)
		buf.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
		qp := quotedprintable.NewWriter(&buf)
		_, _ = qp.Write([]byte(body))
		_ = qp.Close()
		buf.WriteString("\r\n")
	}
	writePart("text/plain", msg.Text)
	writePart("text/html", msg.HTML)
	fmt.Fprintf(&buf, "--%s--\r\n", mimeBoundary)
	return buf.Bytes()
}
