package quotation

import "prumo-cota/internal/partner"

type Driver struct {
	Document  string `json:"document"`
	BirthYear int    `json:"birth_year"`
}

type Vehicle struct {
	Plate      string `json:"plate"`
	Model      string `json:"model"`
	Year       int    `json:"year"`
	ValueCents int    `json:"value_cents"`
}

type Request struct {
	Driver   Driver  `json:"driver"`
	Vehicle  Vehicle `json:"vehicle"`
	Coverage string  `json:"coverage"`
}

type Response struct {
	TenantID        string          `json:"tenant_id"`
	Quotes          []partner.Quote `json:"quotes"`
	ElapsedMs       int64           `json:"elapsed_ms"`
	Degraded        bool            `json:"degraded"`
	MissingPartners []string        `json:"missing_partners,omitempty"`
}
