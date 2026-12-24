package quotation

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"prumo-cota/internal/cache"
	"prumo-cota/internal/partner"
)

type Service struct {
	partners []*partner.Client
	cache    cache.Store
	cacheTTL time.Duration
}

func NewService(partners []*partner.Client, cacheStore cache.Store, cacheTTL time.Duration) *Service {
	return &Service{
		partners: partners,
		cache:    cacheStore,
		cacheTTL: cacheTTL,
	}
}

func (s *Service) Quote(ctx context.Context, tenantID string, req Request) (Response, error) {
	start := time.Now()
	quotes := make([]partner.Quote, 0, len(s.partners))
	var missing []string

	for _, p := range s.partners {
		key := cache.BuildKey(
			tenantID,
			p.Name(),
			req.Coverage,
			req.Driver.Document,
			req.Driver.BirthYear,
			req.Vehicle.Plate,
			req.Vehicle.Year,
			req.Vehicle.ValueCents,
		)

		if s.cache != nil {
			if raw, ok, err := s.cache.Get(ctx, key); err == nil && ok {
				var cached partner.Quote
				if jsonErr := json.Unmarshal([]byte(raw), &cached); jsonErr == nil {
					quotes = append(quotes, cached)
					continue
				}
			}
		}

		q, err := p.FetchQuote(ctx, tenantID, req)
		if err != nil {
			missing = append(missing, p.Name())
			continue
		}

		if s.cache != nil {
			if raw, mErr := json.Marshal(q); mErr == nil {
				_ = s.cache.Set(ctx, key, string(raw), s.cacheTTL)
			}
		}
		quotes = append(quotes, q)
	}

	sort.Slice(quotes, func(i, j int) bool {
		return quotes[i].PremiumCents < quotes[j].PremiumCents
	})

	return Response{
		TenantID:        tenantID,
		Quotes:          quotes,
		ElapsedMs:       time.Since(start).Milliseconds(),
		Degraded:        len(missing) > 0,
		MissingPartners: missing,
	}, nil
}
