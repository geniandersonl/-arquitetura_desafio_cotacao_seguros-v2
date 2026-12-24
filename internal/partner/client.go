package partner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"prumo-cota/internal/resilience"
)

type Quote struct {
	Partner         string `json:"partner"`
	QuoteID         string `json:"quote_id"`
	PremiumCents    int    `json:"premium_cents"`
	Currency        string `json:"currency"`
	CoverageCents   int    `json:"coverage_cents"`
	ValidForSeconds int    `json:"valid_for_seconds"`
}

type Client struct {
	name       string
	baseURL    string
	httpClient *http.Client
	breaker    *resilience.Breaker
}

func NewClient(name, baseURL string, timeout time.Duration, breaker *resilience.Breaker) *Client {
	return &Client{
		name:    name,
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		breaker: breaker,
	}
}

func (c *Client) Name() string {
	return c.name
}

func (c *Client) FetchQuote(ctx context.Context, tenantID string, payload any) (Quote, error) {
	if c.breaker != nil {
		if err := c.breaker.Allow(); err != nil {
			return Quote{}, err
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Quote{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/quote", bytes.NewReader(body))
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Id", tenantID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if c.breaker != nil {
			c.breaker.RecordFailure()
		}
		return Quote{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		if c.breaker != nil {
			c.breaker.RecordFailure()
		}
		return Quote{}, fmt.Errorf("partner %s returned status %d", c.name, resp.StatusCode)
	}

	var q Quote
	if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
		if c.breaker != nil {
			c.breaker.RecordFailure()
		}
		return Quote{}, err
	}

	if c.breaker != nil {
		c.breaker.RecordSuccess()
	}
	return q, nil
}
