package reliability

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"time"
)

// SMTPProbe validates that SMTP credentials work by attempting an AUTH.
// It does NOT send any email.
func SMTPProbe(host string, port int, username, password string, timeout time.Duration) error {
	auth := smtp.PlainAuth("", username, password, host)

	tlsConfig := &tls.Config{ServerName: host}

	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.Dial("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	if err != nil {
		return fmt.Errorf("smtp tcp dial: %w", err)
	}
	_ = conn.Close()

	client, err := smtp.Dial(net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer client.Close()

	// Gmail (and most providers) require STARTTLS before AUTH on port 587.
	if err := client.StartTLS(tlsConfig); err != nil {
		return fmt.Errorf("starttls: %w", err)
	}

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth (check username/password): %w", err)
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}
	return nil
}

// PortalProbe checks that the portal URL is reachable (HEAD request).
func PortalProbe(url string, timeout time.Duration) error {
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return fmt.Errorf("build portal request: %w", err)
	}
	req.Header.Set("User-Agent", "EB-Shutdown-Notifier/2.0")

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("portal reachable: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return fmt.Errorf("portal returned status %d", resp.StatusCode)
	}
	return nil
}
