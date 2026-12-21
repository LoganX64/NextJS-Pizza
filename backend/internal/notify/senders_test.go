package notify

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResendSenderPostsMessage(t *testing.T) {
	type resendPayload struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		HTML    string   `json:"html"`
		Text    string   `json:"text"`
		ReplyTo string   `json:"reply_to"`
	}
	var (
		mu       sync.Mutex
		method   string
		path     string
		auth     string
		ct       string
		payload  resendPayload
		rawKeys  map[string]any
		reqCount int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		mu.Lock()
		reqCount++
		method = r.Method
		path = r.URL.Path
		auth = r.Header.Get("Authorization")
		ct = r.Header.Get("Content-Type")
		_ = json.Unmarshal(body, &payload)
		_ = json.Unmarshal(body, &rawKeys)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"msg_123"}`))
	}))
	defer server.Close()

	sender := NewResendSender(" re_test_key ", " Pizzaiolo <no-reply@pizzaiolo.local> ", " hello@pizzaiolo.com ")
	sender.Endpoint = server.URL + "/emails"
	msg := Message{
		Template: TemplateVerificationOTP,
		To:       "user@example.com",
		Subject:  "Your code",
		Text:     "Your code is 123456",
		HTML:     "<p>Your code is <strong>123456</strong></p>",
	}
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if reqCount != 1 {
		t.Fatalf("requests = %d, want 1", reqCount)
	}
	if method != http.MethodPost || path != "/emails" {
		t.Errorf("request = %s %s, want POST /emails", method, path)
	}
	if auth != "Bearer re_test_key" {
		t.Errorf("Authorization = %q", auth)
	}
	if ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	if payload.From != "Pizzaiolo <no-reply@pizzaiolo.local>" || payload.ReplyTo != "hello@pizzaiolo.com" {
		t.Errorf("unexpected from/reply_to: %+v", payload)
	}
	if len(payload.To) != 1 || payload.To[0] != "user@example.com" {
		t.Errorf("To = %v", payload.To)
	}
	if payload.Subject != msg.Subject || payload.Text != msg.Text || payload.HTML != msg.HTML {
		t.Errorf("payload content mismatch: %+v", payload)
	}
	wantKeys := []string{"from", "to", "subject", "html", "text", "reply_to"}
	if len(rawKeys) != len(wantKeys) {
		t.Errorf("payload keys = %v, want %v", rawKeys, wantKeys)
	}
	for _, key := range wantKeys {
		if _, ok := rawKeys[key]; !ok {
			t.Errorf("payload missing key %q", key)
		}
	}
}

func TestResendSenderOmitsEmptyReplyTo(t *testing.T) {
	var keys map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &keys)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	sender := NewResendSender("re_key", "no-reply@pizzaiolo.local", "")
	sender.Endpoint = server.URL
	if err := sender.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi", Text: "t", HTML: "h"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if _, ok := keys["reply_to"]; ok {
		t.Errorf("expected reply_to to be omitted, got %v", keys["reply_to"])
	}
}

func TestResendSenderErrorDoesNotLeakBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"invalid recipient secret-user@example.com"}`))
	}))
	defer server.Close()

	sender := NewResendSender("re_key", "no-reply@pizzaiolo.local", "")
	sender.Endpoint = server.URL
	err := sender.Send(context.Background(), Message{To: "secret-user@example.com", Subject: "Hi", Text: "t", HTML: "h"})
	if err == nil {
		t.Fatal("expected error for non-2xx response")
	}
	if !strings.Contains(err.Error(), "422") {
		t.Errorf("error should mention status code: %v", err)
	}
	if strings.Contains(err.Error(), "secret-user@example.com") || strings.Contains(err.Error(), "invalid recipient") {
		t.Errorf("error leaked response body: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResendSenderDefaultEndpointAndRequestErrors(t *testing.T) {
	t.Run("empty endpoint uses default", func(t *testing.T) {
		var gotURL string
		sender := NewResendSender("re_key", "no-reply@pizzaiolo.local", "")
		sender.Endpoint = "  "
		sender.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotURL = r.URL.String()
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		})}
		if err := sender.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi"}); err != nil {
			t.Fatalf("Send: %v", err)
		}
		if gotURL != DefaultResendEndpoint {
			t.Errorf("endpoint = %q, want %q", gotURL, DefaultResendEndpoint)
		}
	})

	t.Run("transport error", func(t *testing.T) {
		sender := NewResendSender("re_key", "no-reply@pizzaiolo.local", "")
		sender.HTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		})}
		err := sender.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi"})
		if err == nil || !strings.Contains(err.Error(), "resend: request failed") {
			t.Fatalf("error = %v, want request failed", err)
		}
	})

	t.Run("invalid endpoint", func(t *testing.T) {
		sender := NewResendSender("re_key", "no-reply@pizzaiolo.local", "")
		sender.Endpoint = "http://[::1"
		err := sender.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi"})
		if err == nil || !strings.Contains(err.Error(), "resend: build request") {
			t.Fatalf("error = %v, want build request error", err)
		}
	})
}

type fakeSMTPServer struct {
	host       string
	port       int
	listener   net.Listener
	extensions []string

	mu       sync.Mutex
	auth     []string
	mailFrom []string
	rcptTo   []string
	data     []byte
	conns    sync.WaitGroup
}

func startFakeSMTP(t *testing.T, extensions ...string) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("unexpected listener address type %T", listener.Addr())
	}
	server := &fakeSMTPServer{
		host:       "127.0.0.1",
		port:       tcpAddr.Port,
		listener:   listener,
		extensions: extensions,
	}
	server.conns.Add(1)
	go func() {
		defer server.conns.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			server.conns.Add(1)
			go func() {
				defer server.conns.Done()
				server.handle(conn)
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		server.conns.Wait()
	})
	return server
}

func (s *fakeSMTPServer) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	writeLine := func(line string) bool {
		if _, err := writer.WriteString(line + "\r\n"); err != nil {
			return false
		}
		return writer.Flush() == nil
	}
	if !writeLine("220 fake.local ESMTP") {
		return
	}
	var (
		inData  bool
		dataBuf bytes.Buffer
	)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				s.mu.Lock()
				s.data = append([]byte(nil), dataBuf.Bytes()...)
				s.mu.Unlock()
				if !writeLine("250 2.0.0 OK queued") {
					return
				}
				continue
			}
			if strings.HasPrefix(line, "..") {
				line = line[1:]
			}
			dataBuf.WriteString(line)
			dataBuf.WriteString("\r\n")
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			if len(s.extensions) == 0 {
				if !writeLine("250 fake.local") {
					return
				}
				continue
			}
			if !writeLine("250-fake.local") {
				return
			}
			for _, ext := range s.extensions {
				if !writeLine("250-" + ext) {
					return
				}
			}
			if !writeLine("250 OK") {
				return
			}
		case strings.HasPrefix(upper, "AUTH PLAIN "):
			s.mu.Lock()
			s.auth = append(s.auth, line)
			s.mu.Unlock()
			if !writeLine("235 2.7.0 Authentication successful") {
				return
			}
		case strings.HasPrefix(upper, "MAIL FROM:"):
			s.mu.Lock()
			s.mailFrom = append(s.mailFrom, line[len("MAIL FROM:"):])
			s.mu.Unlock()
			if !writeLine("250 2.1.0 OK") {
				return
			}
		case strings.HasPrefix(upper, "RCPT TO:"):
			s.mu.Lock()
			s.rcptTo = append(s.rcptTo, line[len("RCPT TO:"):])
			s.mu.Unlock()
			if !writeLine("250 2.1.5 OK") {
				return
			}
		case upper == "DATA":
			if !writeLine("354 End data with <CR><LF>.<CR><LF>") {
				return
			}
			inData = true
		case upper == "QUIT":
			_ = writeLine("221 2.0.0 Bye")
			return
		case upper == "RSET", upper == "NOOP":
			if !writeLine("250 2.0.0 OK") {
				return
			}
		default:
			if !writeLine("500 5.5.1 Command unrecognized") {
				return
			}
		}
	}
}

func (s *fakeSMTPServer) snapshot() (auth, mailFrom, rcptTo []string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.auth...),
		append([]string(nil), s.mailFrom...),
		append([]string(nil), s.rcptTo...),
		append([]byte(nil), s.data...)
}

func parseRenderedMIME(t *testing.T, raw []byte) (text, html string) {
	t.Helper()
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read MIME message: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("parse content type: %v", err)
	}
	if mediaType != "multipart/alternative" {
		t.Fatalf("media type = %q, want multipart/alternative", mediaType)
	}
	boundary := params["boundary"]
	if boundary == "" {
		t.Fatal("missing multipart boundary")
	}
	reader := multipart.NewReader(msg.Body, boundary)
	parts := map[string]string{}
	for {
		part, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("next part: %v", err)
		}
		partType, partParams, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("parse part content type: %v", err)
		}
		if partParams["charset"] != "utf-8" {
			t.Errorf("part charset = %q, want utf-8", partParams["charset"])
		}
		if enc := part.Header.Get("Content-Transfer-Encoding"); enc != "quoted-printable" {
			t.Errorf("part transfer encoding = %q, want quoted-printable", enc)
		}
		decoded, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil {
			t.Fatalf("decode part: %v", err)
		}
		// The quoted-printable writer canonicalizes line endings to CRLF;
		// compare content with LF-normalized newlines.
		parts[partType] = strings.ReplaceAll(string(decoded), "\r\n", "\n")
	}
	return parts["text/plain"], parts["text/html"]
}

func TestSMTPSenderPlaintextNoAuth(t *testing.T) {
	server := startFakeSMTP(t)
	sender := &SMTPSender{
		Host:    server.host,
		Port:    server.port,
		TLSMode: "none",
		From:    "Pizzaiolo <no-reply@pizzaiolo.local>",
		ReplyTo: "hello@pizzaiolo.com",
	}
	msg := Message{
		Template: TemplateOrderPlaced,
		To:       "Ada <ada@example.com>",
		Subject:  "Héllo order = 1",
		Text:     "Hi Ada,\n\nYour order is confirmed. Total: ₹647.00\nLine with = sign and <tag>",
		HTML:     "<p>Hi Ada,</p><p>Total: ₹647.00</p>",
	}
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}

	auth, mailFrom, rcptTo, data := server.snapshot()
	if len(auth) != 0 {
		t.Errorf("expected no AUTH commands, got %v", auth)
	}
	if len(mailFrom) != 1 || mailFrom[0] != "<no-reply@pizzaiolo.local>" {
		t.Errorf("MAIL FROM = %v", mailFrom)
	}
	if len(rcptTo) != 1 || rcptTo[0] != "<ada@example.com>" {
		t.Errorf("RCPT TO = %v", rcptTo)
	}

	parsed, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse delivered message: %v", err)
	}
	decoder := new(mime.WordDecoder)
	subject, err := decoder.DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("decode subject: %v", err)
	}
	if subject != msg.Subject {
		t.Errorf("Subject = %q, want %q", subject, msg.Subject)
	}
	if parsed.Header.Get("Reply-To") != "hello@pizzaiolo.com" {
		t.Errorf("Reply-To = %q", parsed.Header.Get("Reply-To"))
	}
	if parsed.Header.Get("To") != "Ada <ada@example.com>" {
		t.Errorf("To header = %q", parsed.Header.Get("To"))
	}
	text, html := parseRenderedMIME(t, data)
	if text != msg.Text {
		t.Errorf("text part = %q, want %q", text, msg.Text)
	}
	if html != msg.HTML {
		t.Errorf("html part = %q, want %q", html, msg.HTML)
	}
}

func TestSMTPSenderAuthPlain(t *testing.T) {
	server := startFakeSMTP(t, "AUTH PLAIN")
	sender := &SMTPSender{
		Host:     server.host,
		Port:     server.port,
		Username: "smtp-user",
		Password: "smtp-secret",
		TLSMode:  "none",
		From:     "no-reply@pizzaiolo.local",
	}
	if err := sender.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi", Text: "t", HTML: "h"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	auth, _, _, _ := server.snapshot()
	if len(auth) != 1 {
		t.Fatalf("AUTH commands = %v, want 1", auth)
	}
	const prefix = "AUTH PLAIN "
	if !strings.HasPrefix(strings.ToUpper(auth[0]), prefix) {
		t.Fatalf("unexpected AUTH command: %q", auth[0])
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(auth[0][len(prefix):]))
	if err != nil {
		t.Fatalf("decode auth payload: %v", err)
	}
	if string(decoded) != "\x00smtp-user\x00smtp-secret" {
		t.Errorf("auth payload = %q", decoded)
	}
}

func TestSMTPSenderStartTLSErrors(t *testing.T) {
	server := startFakeSMTP(t)
	for _, mode := range []string{"starttls", "", " STARTTLS "} {
		sender := &SMTPSender{
			Host:    server.host,
			Port:    server.port,
			TLSMode: mode,
			From:    "no-reply@pizzaiolo.local",
		}
		err := sender.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi", Text: "t", HTML: "h"})
		if err == nil || !strings.Contains(err.Error(), "does not support STARTTLS") {
			t.Errorf("TLSMode %q error = %v, want STARTTLS unsupported", mode, err)
		}
	}
}

func TestSMTPSenderConfigurationErrors(t *testing.T) {
	t.Run("missing host", func(t *testing.T) {
		sender := &SMTPSender{From: "no-reply@pizzaiolo.local"}
		err := sender.Send(context.Background(), Message{To: "a@example.com"})
		if err == nil || !strings.Contains(err.Error(), "host is required") {
			t.Fatalf("error = %v, want host required", err)
		}
	})

	t.Run("dial failure", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		_ = listener.Close()
		sender := &SMTPSender{
			Host:    "127.0.0.1",
			Port:    port,
			TLSMode: "none",
			Timeout: time.Second,
			From:    "no-reply@pizzaiolo.local",
		}
		err = sender.Send(context.Background(), Message{To: "a@example.com"})
		if err == nil || !strings.Contains(err.Error(), "smtp: dial") {
			t.Fatalf("error = %v, want dial error", err)
		}
	})

	t.Run("stalled server times out", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		defer func() { _ = listener.Close() }()
		done := make(chan struct{})
		go func() {
			defer close(done)
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = io.Copy(io.Discard, conn)
		}()
		port := listener.Addr().(*net.TCPAddr).Port
		sender := &SMTPSender{
			Host:    "127.0.0.1",
			Port:    port,
			TLSMode: "none",
			Timeout: 50 * time.Millisecond,
			From:    "no-reply@pizzaiolo.local",
		}
		start := time.Now()
		err = sender.Send(context.Background(), Message{To: "a@example.com"})
		if err == nil {
			t.Fatal("expected timeout error from stalled server")
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("Send took %v, expected prompt timeout", elapsed)
		}
		_ = listener.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("stalled server goroutine did not exit")
		}
	})
}

func TestBuildMIMEMessageStructure(t *testing.T) {
	msg := Message{
		Template: TemplateOrderPlaced,
		To:       "user@example.com",
		Subject:  "Plain subject",
		Text:     "Line one\nLine two with = sign and ₹ amount\n" + strings.Repeat("long text ", 20),
		HTML:     "<p>Héllo</p><p>" + strings.Repeat("long html ", 20) + "</p>",
	}
	raw := buildMIMEMessage("Pizzaiolo <no-reply@pizzaiolo.local>", "hello@pizzaiolo.com", msg)
	// Header and part separators must use CRLF; ensure no bare LF in headers.
	head, _, _ := bytes.Cut(raw, []byte("\r\n\r\n"))
	if bytes.Contains(bytes.ReplaceAll(head, []byte("\r\n"), nil), []byte("\n")) {
		t.Errorf("header section contains bare LF: %q", head)
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read MIME message: %v", err)
	}
	if parsed.Header.Get("From") != "Pizzaiolo <no-reply@pizzaiolo.local>" {
		t.Errorf("From = %q", parsed.Header.Get("From"))
	}
	if parsed.Header.Get("To") != "user@example.com" {
		t.Errorf("To = %q", parsed.Header.Get("To"))
	}
	if parsed.Header.Get("Reply-To") != "hello@pizzaiolo.com" {
		t.Errorf("Reply-To = %q", parsed.Header.Get("Reply-To"))
	}
	if parsed.Header.Get("Subject") != "Plain subject" {
		t.Errorf("Subject = %q", parsed.Header.Get("Subject"))
	}
	if parsed.Header.Get("MIME-Version") != "1.0" {
		t.Errorf("MIME-Version = %q", parsed.Header.Get("MIME-Version"))
	}
	text, html := parseRenderedMIME(t, raw)
	if text != msg.Text {
		t.Errorf("text part mismatch:\n got %q\nwant %q", text, msg.Text)
	}
	if html != msg.HTML {
		t.Errorf("html part mismatch:\n got %q\nwant %q", html, msg.HTML)
	}
}

func TestBuildMIMEMessageOmitsBlankReplyTo(t *testing.T) {
	raw := buildMIMEMessage("no-reply@pizzaiolo.local", "   ", Message{To: "a@example.com", Subject: "Hi", Text: "t", HTML: "h"})
	if bytes.Contains(raw, []byte("Reply-To:")) {
		t.Errorf("expected Reply-To header to be omitted: %q", raw)
	}
}

func TestBuildMIMEMessageEncodesAndSanitizesHeaders(t *testing.T) {
	msg := Message{
		To:      "user@example.com",
		Subject: "Héllo wörld",
		Text:    "body",
		HTML:    "<p>body</p>",
	}
	raw := buildMIMEMessage("Pizzaiolo <no-reply@pizzaiolo.local>", "", msg)
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read MIME message: %v", err)
	}
	rawSubject := parsed.Header.Get("Subject")
	if !strings.HasPrefix(strings.ToLower(rawSubject), "=?utf-8?q?") {
		t.Errorf("expected Q-encoded non-ASCII subject, got %q", rawSubject)
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(rawSubject)
	if err != nil {
		t.Fatalf("decode subject: %v", err)
	}
	if decoded != msg.Subject {
		t.Errorf("decoded subject = %q, want %q", decoded, msg.Subject)
	}

	injected := buildMIMEMessage(
		"Pizzaiolo <no-reply@pizzaiolo.local>\r\nX-Evil: yes",
		"hello@pizzaiolo.com\r\nBcc: attacker@example.com",
		Message{
			To:      "user@example.com\r\nCc: attacker@example.com",
			Subject: "Hello\r\nBcc: attacker@example.com",
			Text:    "body",
			HTML:    "<p>body</p>",
		},
	)
	parsedInjected, err := mail.ReadMessage(bytes.NewReader(injected))
	if err != nil {
		t.Fatalf("read injected message: %v", err)
	}
	for _, header := range []string{"Bcc", "Cc", "X-Evil"} {
		if got := parsedInjected.Header.Get(header); got != "" {
			t.Errorf("injected header %s = %q", header, got)
		}
	}
	if got := parsedInjected.Header.Get("Subject"); got != "Hello  Bcc: attacker@example.com" {
		t.Errorf("sanitized Subject = %q", got)
	}
	if got := parsedInjected.Header.Get("Reply-To"); got != "hello@pizzaiolo.com  Bcc: attacker@example.com" {
		t.Errorf("sanitized Reply-To = %q", got)
	}
	if got := parsedInjected.Header.Get("From"); got != "Pizzaiolo <no-reply@pizzaiolo.local>  X-Evil: yes" {
		t.Errorf("sanitized From = %q", got)
	}
	if got := parsedInjected.Header.Get("To"); got != "user@example.com  Cc: attacker@example.com" {
		t.Errorf("sanitized To = %q", got)
	}
	if strings.Contains(string(injected), "\r\nBcc:") || strings.Contains(string(injected), "\r\nX-Evil:") || strings.Contains(string(injected), "\r\nCc:") {
		t.Errorf("injected headers found in raw message: %q", injected)
	}
}

func TestHeaderHelpers(t *testing.T) {
	if got := sanitizeHeader("  Hello\r\nWorld  "); got != "Hello  World" {
		t.Errorf("sanitizeHeader = %q", got)
	}
	if got := sanitizeHeader("a\rb\nc"); got != "a b c" {
		t.Errorf("sanitizeHeader = %q", got)
	}
	if got := encodeHeader("plain ascii"); got != "plain ascii" {
		t.Errorf("encodeHeader ASCII = %q", got)
	}
	encoded := encodeHeader("café")
	if !strings.HasPrefix(strings.ToLower(encoded), "=?utf-8?q?") {
		t.Errorf("encodeHeader non-ASCII = %q", encoded)
	}
	if decoded, err := new(mime.WordDecoder).DecodeHeader(encoded); err != nil || decoded != "café" {
		t.Errorf("decode encoded header = %q, %v", decoded, err)
	}
}

func TestSMTPSenderRejectedRecipient(t *testing.T) {
	// A server that rejects RCPT should surface a "rcpt to" error. Reuse the
	// fake server by pointing at a port with a listener that rejects RCPT.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = listener.Close() }()
	port := listener.Addr().(*net.TCPAddr).Port
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		send := func(line string) {
			_, _ = writer.WriteString(line + "\r\n")
			_ = writer.Flush()
		}
		send("220 fake.local ESMTP")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				send("250 fake.local")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				send("250 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				send("550 5.1.1 Mailbox unavailable")
			case upper == "QUIT":
				send("221 Bye")
				return
			default:
				send("250 OK")
			}
		}
	}()
	sender := &SMTPSender{
		Host:    "127.0.0.1",
		Port:    port,
		TLSMode: "none",
		From:    "no-reply@pizzaiolo.local",
	}
	err = sender.Send(context.Background(), Message{To: "missing@example.com", Subject: "Hi", Text: "t", HTML: "h"})
	if err == nil || !strings.Contains(err.Error(), "smtp: rcpt to") {
		t.Fatalf("error = %v, want rcpt to error", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("rejecting server goroutine did not exit")
	}
}
