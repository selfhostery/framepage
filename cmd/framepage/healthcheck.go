package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"framepage/internal/config"
)

// healthTimeout bounds one `framepage healthcheck` run, so a hung server is
// reported as unhealthy instead of blocking Docker's check.
const healthTimeout = 5 * time.Second

// runHealthcheck is `framepage healthcheck`: it asks the server running in
// the same container (FRAMEPAGE_ADDR) for /api/health and returns the exit
// code Docker's HEALTHCHECK expects: 0 healthy, 1 not. The image has no shell
// and no curl or wget, so the server binary checks itself.
func runHealthcheck() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Println("unhealthy:", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), healthTimeout)
	defer cancel()
	if err := checkHealth(ctx, http.DefaultClient, cfg.Addr); err != nil {
		fmt.Println("unhealthy:", err)
		return 1
	}
	fmt.Println("ok")
	return 0
}

// checkHealth calls GET /api/health on the server listening on addr. A server
// listening on all interfaces (0.0.0.0, ::, or no host) is reached on the
// loopback address.
func checkHealth(ctx context.Context, client *http.Client, addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("address %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(host, port) + "/api/health"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, res.Status)
	}
	return nil
}
