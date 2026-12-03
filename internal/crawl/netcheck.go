package crawl

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// NetworkLane is the BusyError domain used when this machine, not the site,
// cannot reach the internet. The fetcher puts such tasks back on the queue
// without counting an attempt.
const NetworkLane = "network"

// networkWait is how long a task waits when the network is down.
const networkWait = 30 * time.Second

// probeNames are looked up to tell "this site's name does not resolve" from
// "nothing resolves". Only our own resolver is asked; no site is contacted.
var probeNames = []string{"cloudflare.com", "google.com", "github.com"}

// lookupHost is net.DefaultResolver.LookupHost; tests replace it.
var lookupHost = net.DefaultResolver.LookupHost

var netState struct {
	sync.Mutex
	checked time.Time
	down    bool
}

// networkDown reports whether DNS on this machine is failing for everything.
// The answer is cached for 15 seconds so an outage costs a few lookups, not
// one per task.
func networkDown(ctx context.Context) bool {
	netState.Lock()
	defer netState.Unlock()
	if time.Since(netState.checked) < 15*time.Second {
		return netState.down
	}
	down := true
	for _, name := range probeNames {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, err := lookupHost(pctx, name)
		cancel()
		if err == nil {
			down = false
			break
		}
	}
	if ctx.Err() != nil {
		return false // shutting down: say nothing, cache nothing
	}
	netState.checked, netState.down = time.Now(), down
	return down
}

// localOutage turns a DNS failure into a BusyError when every name fails to
// resolve. A short DNS outage on 3 Dec 2026 (twice, about ten minutes each)
// used all five attempts of the pages in flight and dead-lettered them
// (Scripbox, SpruceID). When only the site's own name fails, the error is
// returned unchanged and retried as usual, so a dead domain still gives up.
func localOutage(ctx context.Context, err error) error {
	var dnsErr *net.DNSError
	if !errors.As(err, &dnsErr) || !networkDown(ctx) {
		return err
	}
	return &BusyError{Domain: NetworkLane, For: networkWait}
}
