package crawl

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

func stubResolver(t *testing.T, works bool) {
	t.Helper()
	old := lookupHost
	lookupHost = func(ctx context.Context, host string) ([]string, error) {
		if works {
			return []string{"192.0.2.1"}, nil
		}
		return nil, &net.DNSError{Err: "server misbehaving", Name: host, IsTemporary: true}
	}
	netState.Lock()
	netState.checked = time.Time{}
	netState.Unlock()
	t.Cleanup(func() {
		lookupHost = old
		netState.Lock()
		netState.checked = time.Time{}
		netState.Unlock()
	})
}

func dnsFail(host string) error {
	return fmt.Errorf("Get %q: dial tcp: lookup %s: %w", "https://"+host+"/robots.txt", host,
		&net.DNSError{Err: "no such host", Name: host, IsNotFound: true})
}

func TestLocalOutageWhenNothingResolves(t *testing.T) {
	stubResolver(t, false)
	err := localOutage(context.Background(), dnsFail("api.ashbyhq.com"))
	var busy *BusyError
	if !errors.As(err, &busy) || busy.Domain != NetworkLane {
		t.Fatalf("want a network BusyError, got %v", err)
	}
}

func TestSiteDNSFailureIsNotAnOutage(t *testing.T) {
	stubResolver(t, true)
	in := dnsFail("gone.example")
	if err := localOutage(context.Background(), in); err != in {
		t.Fatalf("a single dead name must stay a normal error, got %v", err)
	}
}

func TestNonDNSErrorIsUnchanged(t *testing.T) {
	stubResolver(t, false)
	in := errors.New("connection reset by peer")
	if err := localOutage(context.Background(), in); err != in {
		t.Fatalf("want the error unchanged, got %v", err)
	}
}
