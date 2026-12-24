package cache

import (
	"fmt"
	"strings"
)

// BuildKey monta a chave de cache contendo obrigatoriamente o tenant_id.
// Formato:
// quote:v1:{tenant_id}:{partner}:{coverage}:{document_normalized}:{birth_year}:{plate_normalized}:{vehicle_year}:{value_cents}
func BuildKey(tenantID, partner, coverage, document string, birthYear int, plate string, vehicleYear, valueCents int) string {
	doc := strings.TrimSpace(document)
	pl := strings.ToUpper(strings.TrimSpace(plate))
	cov := strings.ToLower(strings.TrimSpace(coverage))
	if cov == "" {
		cov = "comprehensive"
	}
	return fmt.Sprintf("quote:v1:%s:%s:%s:%s:%d:%s:%d:%d",
		strings.TrimSpace(tenantID),
		strings.TrimSpace(partner),
		cov,
		doc,
		birthYear,
		pl,
		vehicleYear,
		valueCents,
	)
}
