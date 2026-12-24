package main

import (
	"encoding/json"
	"log"
	"net/http"

	"prumo-cota/internal/cache"
	"prumo-cota/internal/partner"
	"prumo-cota/internal/platform"
	"prumo-cota/internal/quotation"
	"prumo-cota/internal/resilience"
)

func main() {
	cfg := platform.LoadConfig()
	store := cache.NewMemoryStore()

	var clients []*partner.Client
	for name, url := range cfg.PartnerURLs {
		br := resilience.NewBreaker(
			name,
			cfg.BreakerFailureThreshold,
			cfg.BreakerOpenTimeout,
			cfg.BreakerHalfOpenMax,
			func(p string, from, to resilience.State) {
				log.Printf("breaker transition partner=%s from=%s to=%s", p, from, to)
			},
		)
		clients = append(clients, partner.NewClient(name, url, cfg.PartnerTimeout, br))
	}

	svc := quotation.NewService(clients, store, cfg.CacheTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/quotes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		tenantID := r.Header.Get("X-Tenant-Id")
		if tenantID == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"X-Tenant-Id is required"}`))
			return
		}
		if !cfg.Tenants[tenantID] {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"broker not enabled on this platform"}`))
			return
		}
		var req quotation.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid body"}`))
			return
		}
		resp, err := svc.Quote(r.Context(), tenantID, req)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"partner insurer unavailable"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Tenant-Id", tenantID)
		_ = json.NewEncoder(w).Encode(resp)
	})

	log.Printf("quotation-api listening on :%s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))
}
