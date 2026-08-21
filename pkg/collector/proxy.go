package collector

import (
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// NewHTTPClient creates an HTTP client, optionally routing through a SOCKS5 proxy.
// If socks5Addr is empty, returns a standard client.
func NewHTTPClient(socks5Addr string) (*http.Client, error) {
	if socks5Addr == "" {
		return &http.Client{Timeout: 30 * time.Second}, nil
	}

	proxyURL, err := url.Parse("socks5://" + socks5Addr)
	if err != nil {
		return nil, fmt.Errorf("parsing SOCKS5 address %q: %w", socks5Addr, err)
	}

	transport := &http.Transport{
		Proxy: http.ProxyURL(proxyURL),
	}

	return &http.Client{
		Transport: transport,
		Timeout:   60 * time.Second,
	}, nil
}

// SetHTTPClient injects an HTTP client into a collector if it supports it.
// Collectors that accept a custom client have a Client *http.Client field.
func SetHTTPClient(c Collector, client *http.Client) {
	type hasClient interface {
		SetClient(*http.Client)
	}
	if hc, ok := c.(hasClient); ok {
		hc.SetClient(client)
	}
}
