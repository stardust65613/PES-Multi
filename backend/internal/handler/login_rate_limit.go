package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

type LoginRateLimiter struct {
	mu sync.Mutex

	ipBuckets       map[string]rateBucket
	identityBuckets map[string]rateBucket

	ipLimit        int
	ipWindow       time.Duration
	identityLimit  int
	identityWindow time.Duration
}

func NewLoginRateLimiter() *LoginRateLimiter {
	return &LoginRateLimiter{
		ipBuckets:       make(map[string]rateBucket),
		identityBuckets: make(map[string]rateBucket),
		ipLimit:         10,
		ipWindow:        time.Minute,
		identityLimit:   5,
		identityWindow:  15 * time.Minute,
	}
}

func (l *LoginRateLimiter) Allow(ip, username string) (bool, time.Duration) {
	now := time.Now()

	username = strings.ToLower(strings.TrimSpace(username))
	sum := sha256.Sum256([]byte(ip + "\x00" + username))
	identityKey := hex.EncodeToString(sum[:])

	l.mu.Lock()
	defer l.mu.Unlock()

	// Remove expired entries to prevent unbounded map growth.
	for key, bucket := range l.ipBuckets {
		if !now.Before(bucket.resetAt) {
			delete(l.ipBuckets, key)
		}
	}

	for key, bucket := range l.identityBuckets {
		if !now.Before(bucket.resetAt) {
			delete(l.identityBuckets, key)
		}
	}

	ipBucket := l.ipBuckets[ip]
	if !now.Before(ipBucket.resetAt) {
		ipBucket = rateBucket{resetAt: now.Add(l.ipWindow)}
	}

	identityBucket := l.identityBuckets[identityKey]
	if !now.Before(identityBucket.resetAt) {
		identityBucket = rateBucket{resetAt: now.Add(l.identityWindow)}
	}

	if ipBucket.count >= l.ipLimit {
		return false, time.Until(ipBucket.resetAt)
	}

	if identityBucket.count >= l.identityLimit {
		return false, time.Until(identityBucket.resetAt)
	}

	ipBucket.count++
	identityBucket.count++

	l.ipBuckets[ip] = ipBucket
	l.identityBuckets[identityKey] = identityBucket

	return true, 0
}

func clientIP(r *http.Request) string {
	// X-Real-IP is set by the trusted Caddy reverse proxy.
	ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP")))
	if ip != nil {
		return ip.String()
	}

	// Fallback for local development without Caddy.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		if parsed := net.ParseIP(host); parsed != nil {
			return parsed.String()
		}
	}

	if parsed := net.ParseIP(r.RemoteAddr); parsed != nil {
		return parsed.String()
	}

	return "unknown"
}

func retryAfterSeconds(duration time.Duration) int {
	seconds := int(math.Ceil(duration.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}
