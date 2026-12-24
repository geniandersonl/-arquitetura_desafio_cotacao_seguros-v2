# Prumo Cota — Arquitetura de Solução (SAD + PoC)

Este repositório contém a entrega do desafio **Fundamentos de Arquitetura de Solução**: a proteção da plataforma de cotação de seguro auto (**Prumo Cota**) contra a instabilidade das três seguradoras parceiras (`partner-slow`, `partner-flaky` e `partner-degrading`), reduzindo custos de consulta repetida e garantindo isolamento estrito entre corretoras (`X-Tenant-Id`).

O coração da solução protege a fronteira de saída com as seguradoras (`internal/partner/client.go`) e a orquestração da cotação (`internal/quotation/service.go`) usando **timeout explícito**, **circuit breaker por parceira**, **cache isolado por corretora no Redis** e **fallback por resposta parcial degradada**. Com isso, uma parceira lenta ou em rajada de erros deixa de derrubar a cotação inteira em `502` e deixa de consumir `R$ 0,04` por chamada condenada ao fracasso, ao custo de manter um Redis efêmero na borda, tolerar respostas parciais explicitamente sinalizadas (`degraded: true`) durante falhas e aceitar consistência eventual de até `300 s` por cotação em cache.

## Links da entrega

* **SAD (Solution Architecture Document):** [docs/sad.md](docs/sad.md)
* **Evidências:** [docs/evidencias/](docs/evidencias/)
* **Enunciado:** [docs/enunciado.md](docs/enunciado.md)

## Como subir o ambiente e reproduzir

```bash
# Subir ambiente (API, Redis, Jaeger, Prometheus, OTel Collector e mocks)
make up
make ps

# Executar testes determinísticos
make test

# Reproduzir carga padrão (10 baseline + 200 com 50 em voo)
make reproduce
```

## O que foi implementado e o que ficou como proposta

* **Implementado no PoC:**
  * Circuit breaker por parceira com estados `closed`, `open` e `half-open` (`internal/resilience/breaker.go`) e curto-circuito sem chamar a parceira quando `open`.
  * Timeout HTTP explícito (`PARTNER_TIMEOUT_MS=800`) contabilizado como falha para o breaker (`internal/partner/client.go`).
  * Cache por parceira no Redis com chave contendo obrigatoriamente o `tenant_id` (`internal/cache/redis_store.go`).
  * Fallback por resposta parcial com campo `degraded` e `missing_partners` no contrato de resposta (`internal/quotation/request.go`, `internal/quotation/service.go`).
  * Instrumentação OpenTelemetry de negócio (`prumo_breaker_state`, `prumo_breaker_transitions_total`, `prumo_cache_requests_total`) e marcações de trace (`breaker.short_circuit`, `cache.hit`).
  * Testes unitários determinísticos de breaker, chave de cache e fallback (`internal/resilience/breaker_test.go`, `internal/quotation/service_test.go`).
* **Proposta documentada no SAD (fora do escopo do PoC):**
  * Persistência imutável de auditoria por 5 anos (SUSEP) em object storage com Object Lock.
  * Limite de concorrência por parceira (bulkhead) e rate limiting por corretora.
  * Estado compartilhado de circuit breaker entre múltiplas réplicas da API.

## Chave de cache

```text
quote:v1:{tenant_id}:{partner}:{coverage}:{document_normalized}:{birth_year}:{plate_normalized}:{vehicle_year}:{value_cents}
```

O `tenant_id` (lido exclusivamente do cabeçalho `X-Tenant-Id`) é o primeiro segmento variável da chave, impedindo que uma corretora receba o prêmio negociado por outra.

## Métricas e atributos emitidos

| Métrica | Tipo | Atributos | Uso |
| --- | --- | --- | --- |
| `prumo_breaker_state` | Gauge (`0=closed`, `1=open`, `2=half-open`) | `partner` | Acompanhar estado atual do circuito |
| `prumo_breaker_transitions_total` | Counter | `partner`, `from`, `to` | Contar transições de estado |
| `prumo_cache_requests_total` | Counter | `partner`, `result` (`hit`/`miss`), `tenant_id` | Calcular hit rate em PromQL |
| `http_client_request_duration_seconds` *(reaproveitada)* | Histogram | `server_address` | Latência por parceira |

> Nenhum CPF, placa ou `quote_id` é emitido como atributo de span ou métrica.

## O que eu faria diferente com mais tempo

* Adicionar **bulkhead** por parceira para limitar chamadas simultâneas antes de atingir o limiar de saturação da `partner-degrading`.
* Adicionar **singleflight** por chave de cache para evitar estampida de requisições idênticas (thundering herd) na expiração do TTL.
* Persistir um log de auditoria append-only assíncrono (outbox → stream → S3 Object Lock) para atender integralmente à retenção de 5 anos da SUSEP.
