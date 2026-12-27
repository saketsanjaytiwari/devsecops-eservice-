package main

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const maxTrackedClients = 10000

type bucket struct {
	tokens float64
	last   time.Time
}

// limiter is a per-client token bucket held in memory.
type limiter struct {
	mu      sync.Mutex
	rate    float64 // tokens added per second
	burst   float64
	clients map[string]*bucket
}

func newLimiter(rate, burst float64) *limiter {
	return &limiter{rate: rate, burst: burst, clients: map[string]*bucket{}}
}

func (l *limiter) allow(client string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.clients[client]
	if !ok {
		if len(l.clients) >= maxTrackedClients {
			l.clients = map[string]*bucket{}
		}
		b = &bucket{tokens: l.burst, last: now}
		l.clients[client] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// clientIP trusts X-Forwarded-For only when the API sits behind our own proxy.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func rateLimit(l *limiter, next http.Handler) http.Handler {
	trustProxy := os.Getenv("TRUST_PROXY") == "true"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" && !l.allow(clientIP(r, trustProxy), time.Now()) {
			w.Header().Set("Retry-After", "1")
			respond(w, http.StatusTooManyRequests, "Too many requests")
			return
		}
		next.ServeHTTP(w, r)
	})
}
