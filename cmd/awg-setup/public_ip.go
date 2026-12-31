package main

// KI-25: opt-in public IPv4 endpoint detection through one fixed HTTPS echo.
//
// The planner in internal/setup stays pure and makes no network call.  This
// adapter is only reached from the first-device wizard when the operator
// passes --detect-public-ip, leaves the endpoint prompt empty, and the egress
// interface's only IPv4 address is not globally routable.  One named host is
// contacted over IPv4-only HTTPS; there is no retry, redirect, proxy or
// fallback host.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/EgolOS/awg-openbsd/internal/setup"
)

const (
	publicIPServiceHost = "api4.ipify.org"
	publicIPServiceURL  = "https://" + publicIPServiceHost + "/"
	publicIPSource      = "detected via HTTPS echo (" + publicIPServiceHost + ")"
	publicIPTimeout     = 2 * time.Second
	publicIPMaxBody     = 64
)

// publicIPFetch is the seam used by the wizard tests.  The production value
// is probePublicIPv4; no environment variable or command-line value can
// replace it.
var publicIPFetch = probePublicIPv4

type publicIPFailure struct{ message string }

func (e *publicIPFailure) Error() string { return e.message }

func publicIPFailuref(format string, args ...any) error {
	return &publicIPFailure{message: fmt.Sprintf(format, args...)}
}

// probePublicIPv4 performs the one HTTPS echo request permitted by KI-25.
func probePublicIPv4(ctx context.Context) (netip.Addr, error) {
	return requestPublicIPv4(ctx, nil)
}

// requestPublicIPv4 is probePublicIPv4 with an injectable RoundTripper for
// tests.  transport == nil builds the hardened production transport.
func requestPublicIPv4(ctx context.Context, transport http.RoundTripper) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, publicIPTimeout)
	defer cancel()

	if transport == nil {
		transport = newPublicIPv4Transport()
	}
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, publicIPServiceURL, nil)
	if err != nil {
		return netip.Addr{}, publicIPFailuref("request could not be built")
	}
	req.Header.Set("User-Agent", "awg-setup")
	req.Header.Set("Accept", "text/plain")

	resp, err := client.Do(req)
	if err != nil {
		return netip.Addr{}, publicIPFailuref("%s", publicIPErrorClass(ctx, err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, publicIPMaxBody+1))
		return netip.Addr{}, publicIPFailuref("HTTP status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, publicIPMaxBody+1))
	if err != nil {
		return netip.Addr{}, publicIPFailuref("%s", publicIPErrorClass(ctx, err))
	}
	if len(body) > publicIPMaxBody {
		return netip.Addr{}, publicIPFailuref("response exceeds %d bytes", publicIPMaxBody)
	}

	address, err := parsePublicIPv4(body)
	if err != nil {
		return netip.Addr{}, err
	}
	return address, nil
}

func newPublicIPv4Transport() *http.Transport {
	dialer := &net.Dialer{Timeout: publicIPTimeout, KeepAlive: -1}
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
			// Force IPv4 even if the caller asks for another network or the
			// name later gains AAAA records.
			return dialer.DialContext(ctx, "tcp4", address)
		},
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     false,
		DisableCompression:    true,
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   publicIPTimeout,
		ResponseHeaderTimeout: publicIPTimeout,
	}
}

// parsePublicIPv4 accepts only one globally routable IPv4 literal, optionally
// surrounded by ASCII whitespace.  The echo host is fixed; this parser never
// resolves names or accepts IPv6.
func parsePublicIPv4(body []byte) (netip.Addr, error) {
	if len(body) > publicIPMaxBody {
		return netip.Addr{}, publicIPFailuref("response exceeds %d bytes", publicIPMaxBody)
	}
	text := strings.TrimSpace(string(body))
	if text == "" || len(strings.Fields(text)) != 1 {
		return netip.Addr{}, publicIPFailuref("response is not a single IP address")
	}
	address, err := netip.ParseAddr(text)
	if err != nil || !address.Is4() || !setup.IsGlobalEndpoint(address) {
		return netip.Addr{}, publicIPFailuref("response is not a single globally routable IPv4 address")
	}
	return address, nil
}

// publicIPErrorClass drops transport details from operator-facing text: only
// a stable category is printed, never a response body, address list or PEM.
func publicIPErrorClass(ctx context.Context, err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "request timed out after 2s"
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return "request was cancelled"
	}

	if isTLSCertificateError(err) {
		return "TLS certificate verification failed"
	}

	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "DNS resolution failed"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "request timed out after 2s"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return "connection failed"
	}
	return "request failed"
}

// isTLSCertificateError matches both value and pointer forms of the x509
// verification errors: net/http wraps *tls.CertificateVerificationError while
// hand-built test doubles and older call paths may carry the x509 value.
func isTLSCertificateError(err error) bool {
	var certVerifyErr *tls.CertificateVerificationError
	if errors.As(err, &certVerifyErr) {
		return true
	}
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		return true
	}
	var unknownAuthorityPtr *x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthorityPtr) {
		return true
	}
	var hostnameErr x509.HostnameError
	if errors.As(err, &hostnameErr) {
		return true
	}
	var hostnameErrPtr *x509.HostnameError
	if errors.As(err, &hostnameErrPtr) {
		return true
	}
	var certInvalid x509.CertificateInvalidError
	if errors.As(err, &certInvalid) {
		return true
	}
	var certInvalidPtr *x509.CertificateInvalidError
	if errors.As(err, &certInvalidPtr) {
		return true
	}
	return false
}
