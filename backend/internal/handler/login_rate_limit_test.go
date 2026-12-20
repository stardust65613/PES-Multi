package handler

import (
	"strconv"
	"testing"
	"time"
)

func TestLoginRateLimiterIPLimit(t *testing.T) {
	limiter := NewLoginRateLimiter()

	for i := 0; i < 10; i++ {
		allowed, _ := limiter.Allow(
			"192.168.1.10",
			"user"+strconv.Itoa(i),
		)

		if !allowed {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}

	allowed, retry := limiter.Allow(
		"192.168.1.10",
		"another-user",
	)

	if allowed {
		t.Fatal("11th request from the same IP should be rate limited")
	}

	if retry <= 0 {
		t.Fatal("retry duration should be positive")
	}
}

func TestLoginRateLimiterIdentityLimit(t *testing.T) {
	limiter := NewLoginRateLimiter()

	for i := 0; i < 5; i++ {
		allowed, _ := limiter.Allow("192.168.1.10", "user")
		if !allowed {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}

	allowed, _ := limiter.Allow("192.168.1.10", "user")

	if allowed {
		t.Fatal("6th request for the same identity should be limited")
	}
}

func TestLoginRateLimiterDifferentIPs(t *testing.T) {
	limiter := NewLoginRateLimiter()

	for i := 0; i < 5; i++ {
		allowed, _ := limiter.Allow("192.168.1.10", "user")
		if !allowed {
			t.Fatal("request should be allowed")
		}
	}

	allowed, _ := limiter.Allow("192.168.1.11", "user")

	if !allowed {
		t.Fatal("different IP should have an independent limit")
	}
}

func TestLoginRateLimiterWindowReset(t *testing.T) {
	limiter := NewLoginRateLimiter()
	limiter.ipWindow = time.Millisecond
	limiter.identityWindow = time.Millisecond

	for i := 0; i < 5; i++ {
		limiter.Allow("192.168.1.10", "user")
	}

	time.Sleep(5 * time.Millisecond)

	allowed, _ := limiter.Allow("192.168.1.10", "user")

	if !allowed {
		t.Fatal("request should be allowed after the rate limit window expires")
	}
}
