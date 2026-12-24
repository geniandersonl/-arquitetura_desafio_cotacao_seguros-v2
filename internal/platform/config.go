package platform

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port                    string
	Tenants                 map[string]bool
	RedisAddr               string
	CacheTTL                time.Duration
	PartnerTimeout          time.Duration
	BreakerFailureThreshold int
	BreakerOpenTimeout      time.Duration
	BreakerHalfOpenMax      int
	PartnerURLs             map[string]string
}

func LoadConfig() Config {
	tenantsRaw := getenv("TENANTS", "corretora-a,corretora-b")
	tenants := make(map[string]bool)
	for _, t := range strings.Split(tenantsRaw, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tenants[t] = true
		}
	}

	return Config{
		Port:                    getenv("PORT", "8080"),
		Tenants:                 tenants,
		RedisAddr:               getenv("REDIS_ADDR", "localhost:6379"),
		CacheTTL:                time.Duration(getenvInt("CACHE_TTL_SECONDS", 300)) * time.Second,
		PartnerTimeout:          time.Duration(getenvInt("PARTNER_TIMEOUT_MS", 800)) * time.Millisecond,
		BreakerFailureThreshold: getenvInt("BREAKER_FAILURE_THRESHOLD", 5),
		BreakerOpenTimeout:      time.Duration(getenvInt("BREAKER_OPEN_TIMEOUT_SECONDS", 15)) * time.Second,
		BreakerHalfOpenMax:      getenvInt("BREAKER_HALF_OPEN_MAX", 2),
		PartnerURLs: map[string]string{
			"partner-slow":      getenv("PARTNER_SLOW_URL", "http://localhost:9001"),
			"partner-flaky":     getenv("PARTNER_FLAKY_URL", "http://localhost:9002"),
			"partner-degrading": getenv("PARTNER_DEGRADING_URL", "http://localhost:9003"),
		},
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
