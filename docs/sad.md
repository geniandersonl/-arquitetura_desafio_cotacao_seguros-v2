# Solution Architecture Document (SAD) — Prumo Cota

## 1. Introdução

### Propósito
Definir e justificar a arquitetura da plataforma **Prumo Cota** após a intervenção de resiliência, cache e observabilidade na fronteira com as três seguradoras parceiras (`partner-slow`, `partner-flaky` e `partner-degrading`). Este documento orienta três leitores: o CTO da Prumo (custo e payback), a operação de plantão (alertas e runbook) e o encarregado de dados/auditoria (isolamento multi-tenant LGPD e rastreabilidade SUSEP).

### Escopo
* **Implementado no PoC:** timeout HTTP + circuit breaker por parceira (`internal/resilience/breaker.go`, `internal/partner/client.go`), cache por parceira no Redis com isolamento por `tenant_id` (`internal/cache/redis_store.go`), fallback por resposta parcial degradada (`internal/quotation/service.go`, `internal/quotation/request.go`) e métricas/spans de negócio.
* **Fora de escopo (proposta no SAD):** retry com backoff, bulkhead, rate limiting, autenticação, Kubernetes e persistência real de auditoria por 5 anos.

### Restrições vs. Decisões
* **Restrições (fixas pelo cenário):** Go 1.25; Docker Compose v2; Redis como cache; OpenTelemetry → Collector → Jaeger/Prometheus; diagramas em Mermaid; não alterar `cmd/partner-mock/` nem perfis das parceiras; chave de cache contendo `tenant_id`; nunca inventar prêmio.
* **Decisões (escolhas desta arquitetura):** circuit breaker próprio determinístico por parceira (sem lib pesada), TTL de 300 s alinhado ao `valid_for_seconds`, timeout de 800 ms contado como falha no breaker, e fallback por resposta parcial (`degraded: true`).

### Pressupostos

| ID | Pressuposto | Valor | Origem | Consequência se for falso |
| --- | --- | --- | --- | --- |
| P1 | Taxa de recotação da mesma placa/corretora em 5 min | 35% | Estimativa de negócio para corretores em atendimento | Hit rate cai abaixo de 35% e o payback operacional atrasa |
| P2 | Volume de cotações por dia útil | 120.000 (360.000 consultas/dia) | Seção *O cenário* do enunciado | Economia mensal absoluta varia proporcionalmente |
| P3 | TTL técnico aceito pelas parceiras | 300 s (`valid_for_seconds`) | `PARTNER_QUOTE_TTL_SECONDS` em `cmd/partner-mock/config.go` | Se o prêmio expirar antes de 300 s, o cache precisa ser reduzido |

---

## 2. Visão Geral

### C4 Nível 1 — Contexto
```mermaid
flowchart LR
  broker(["Corretora<br/><i>pessoa · X-Tenant-Id</i>"])
  prumo["Prumo Cota<br/><i>sistema · agregador de cotações</i>"]
  slow["partner-slow<br/><i>sistema externo · 1500ms</i>"]
  flaky["partner-flaky<br/><i>sistema externo · 40% 503</i>"]
  degrading["partner-degrading<br/><i>sistema externo · degrada &gt;5 conc.</i>"]

  broker -- "POST /quotes<br/>HTTP/JSON · X-Tenant-Id" --> prumo
  prumo -- "consulta prêmio<br/>HTTP/JSON" --> slow
  prumo -- "consulta prêmio<br/>HTTP/JSON" --> flaky
  prumo -- "consulta prêmio<br/>HTTP/JSON" --> degrading
```

### C4 Nível 2 — Contêiner (Antes)
```mermaid
flowchart LR
  broker(["Corretora"])
  api["quotation-api<br/><i>Go · série, sem timeout, sem cache</i>"]
  redis[("Redis<br/><i>ocioso</i>")]
  otel["OTel Collector<br/><i>gRPC 4317</i>"]
  jaeger["Jaeger"]
  prom["Prometheus"]
  p1["partner-slow:9001"]
  p2["partner-flaky:9002"]
  p3["partner-degrading:9003"]

  broker -- "POST /quotes · HTTP/JSON" --> api
  api -- "HTTP sem timeout (1)" --> p1
  api -- "HTTP sem timeout (2)" --> p2
  api -- "HTTP sem timeout (3)" --> p3
  api -. "sem uso" .-> redis
  api -- "traces/métricas genéricas" --> otel
  otel --> jaeger
  otel --> prom
```

### C4 Nível 2 — Contêiner (Depois)
```mermaid
flowchart LR
  broker(["Corretora"])
  api["quotation-api<br/><i>Go · breaker + cache + fallback</i>"]
  redis[("Redis 7<br/><i>cache por parceira + tenant_id</i>")]
  otel["OTel Collector<br/><i>gRPC 4317</i>"]
  jaeger["Jaeger"]
  prom["Prometheus"]
  p1["partner-slow:9001"]
  p2["partner-flaky:9002"]
  p3["partner-degrading:9003"]

  broker -- "POST /quotes · HTTP/JSON" --> api
  api -- "GET/SETEX TTL 300s<br/>RESP" --> redis
  api -- "HTTP timeout 800ms + breaker" --> p1
  api -- "HTTP timeout 800ms + breaker" --> p2
  api -- "HTTP timeout 800ms + breaker" --> p3
  api -- "traces + métricas de negócio" --> otel
  otel --> jaeger
  otel --> prom
```

### Delta entre Antes e Depois
* `internal/partner/client.go` passa a aplicar timeout de `800 ms` e circuit breaker por parceira.
* `internal/quotation/service.go` passa a consultar/gravar cache por parceira no Redis e a retornar resposta parcial (`degraded: true`) em vez de abortar tudo com `502`.
* `internal/quotation/request.go` expõe `degraded` e `missing_partners` na resposta HTTP.
* `internal/platform/telemetry.go` / pacotes novos passam a emitir métricas de breaker e cache.

---

## 3. Requisitos Funcionais e Não Funcionais

### Requisitos Funcionais
| ID | Requisito (frase testável) | Origem |
| --- | --- | --- |
| RF-01 | O sistema deve validar `X-Tenant-Id` e retornar `400` quando ausente ou `403` quando fora de `TENANTS`. | Base |
| RF-02 | O sistema deve retornar as cotações ordenadas por `premium_cents` crescente. | Base |
| RF-03 | O sistema deve validar cobertura (`comprehensive` ou `third_party`) e campos obrigatórios do motorista e veículo. | Base |
| RF-04 | Quando uma parceira falhar, sofrer timeout ou estiver com circuito aberto, o sistema deve devolver as cotações disponíveis das demais parceiras marcando `degraded: true` e listando a ausente em `missing_partners`. | Nova arquitetura |
| RF-05 | O sistema deve isolar entradas de cache por `tenant_id` na chave, impedindo vazamento de prêmios entre corretoras. | Nova arquitetura |
| RF-06 | Quando o circuito de uma parceira estiver `open`, o sistema não deve disparar requisição HTTP para ela até o término da janela de abertura. | Nova arquitetura |

### Requisitos Não Funcionais
| ID | Métrica | Alvo | Unidade | Método de medição | Hoje (medido antes) | Origem do alvo |
| --- | --- | --- | --- | --- | --- | --- |
| RNF-01 | Taxa de erro `502` em `POST /quotes` | `< 5` | `%` | Relatório `make reproduce` | A medir na sessão local | SLA comercial |
| RNF-02 | p95 de `POST /quotes` (cache quente) | `< 1200` | `ms` | `http_server_request_duration_seconds` | A medir na sessão local | Experiência do corretor |
| RNF-03 | Timeout máximo por chamada a parceira | `<= 800` | `ms` | Configuração `PARTNER_TIMEOUT_MS` | Sem timeout (`0 ms`) | Limite para evitar saturação |
| RNF-04 | Isolamento de tenant no cache | `100` | `%` | Teste determinístico `service_test.go` | N/A (sem cache) | LGPD |
| RNF-05 | Economia de consultas em regime (hit rate P1=35%) | `>= 35` | `%` | `prumo_cache_requests_total` | `0%` (sem cache) | Controle de custo R$ 0,04/consulta |

---

## 4. Detalhamento

### C4 Nível 3 — Componentes (fatia implementada)
```mermaid
flowchart LR
  handler["quotation.Handler<br/><i>valida X-Tenant-Id e body</i>"]
  service["quotation.Service<br/><i>orquestra cache + fallback</i>"]
  cache["cache.RedisStore<br/><i>GET/SETEX com TTL 300s</i>"]
  client["partner.Client<br/><i>timeout 800ms + HTTP</i>"]
  breaker["resilience.Breaker<br/><i>closed / open / half-open</i>"]
  ext["Parceiras externas<br/><i>HTTP/JSON</i>"]

  handler -- "Normalize + Quote()" --> service
  service -- "chave com tenant_id" --> cache
  service -- "consulta se miss" --> client
  client -- "Allow() / Record()" --> breaker
  client -- "GET/POST HTTP/JSON" --> ext
```

### Decisão 1: Circuit Breaker
* **Contexto:** `partner-flaky` apresenta rajada de 9 falhas consecutivas (seqs 49–57) e `partner-degrading` sobe latência até 6000 ms sob concorrência.
* **Opções:** (a) breaker global único; (b) breaker por par `(parceira, corretora)`; (c) breaker por parceira.
* **Escolha:** **breaker por parceira** com `failure_threshold=5`, `open_timeout=15s`, `half_open_max_requests=2`, e timeout HTTP de `800 ms` contabilizado como falha.
* **Consequências:** isola falhas por fornecedor sem derrubar as demais parceiras; como consequência ruim, o estado vive em memória do processo (não é compartilhado entre múltiplas réplicas).

### Decisão 2: Cache no Redis
* **Contexto:** cada consulta custa `R$ 0,04` (360.000/dia útil) e o mock devolve `valid_for_seconds=300`.
* **Opções:** (a) sem cache; (b) cache agregado da cotação inteira; (c) cache por parceira com TTL de `300 s`.
* **Escolha:** **cache por parceira com TTL de `300 s`** (teto técnico do `PARTNER_QUOTE_TTL_SECONDS`, bem abaixo do teto comercial de 24 h).
* **Chave por extenso:**
  ```text
  quote:v1:{tenant_id}:{partner}:{coverage}:{document_normalized}:{birth_year}:{plate_normalized}:{vehicle_year}:{value_cents}
  ```
* **Consequências:** se uma parceira cair, o cache das outras continua servindo; a invalidação depende apenas do TTL (`300 s`), sem invalidação ativa por evento de preço.

### Decisão 3: Fallback
* **Contexto:** hoje qualquer falha de parceira gera `502` total.
* **Opções:** (a) recusa explícita; (b) servir cache vencido; (c) resposta parcial com sinalização de degradação.
* **Escolha:** **resposta parcial** (`degraded: true` + `missing_partners: [...]`), mantendo as propostas válidas ordenadas por `premium_cents` crescente.
* **Consequências:** preserva conversão do corretor sem inventar prêmio; exige que o cliente da API trate `degraded: true`.

### Limites Conhecidos (não resolvidos no PoC)
1. **Ausência de limite de chamadas simultâneas por parceira (bulkhead):** rajada alta ainda pode saturar `partner-degrading` antes do timeout.
2. **Breaker em memória do processo:** em múltiplas réplicas da API, cada pod abre e fecha o circuito independentemente.
3. **TTL como única forma de invalidação do cache:** alteração de tabela comercial na seguradora pode levar até `300 s` para refletir.
4. **Uma corretora consumindo a capacidade das outras:** ausência de rate limiting por `tenant_id` permite que um único inquilino sature o pool de conexões.

---

## 5. Implementação

### Mapeamento mecanismo → arquivo real
* `internal/platform/config.go` — leitura de `REDIS_ADDR`, `CACHE_TTL_SECONDS`, `PARTNER_TIMEOUT_MS`, `BREAKER_FAILURE_THRESHOLD`, `BREAKER_OPEN_TIMEOUT_SECONDS`, `BREAKER_HALF_OPEN_MAX`.
* `internal/resilience/breaker.go` — máquina de estados `closed` → `open` → `half-open` → `closed`.
* `internal/cache/redis_store.go` — cliente Redis com montagem da chave isolada por `tenant_id`.
* `internal/partner/client.go` — `http.Client` com `Timeout` configurado e guarda do breaker antes da chamada de rede.
* `internal/quotation/request.go` — campos `degraded` e `missing_partners` na `Response`.
* `internal/quotation/service.go` — consulta ao cache por parceira, chamada ao client protegido e fallback parcial.
* `cmd/quotation-api/main.go` — inicialização do cache, breakers e injeção no serviço.

### Decisão 4: Hospedagem
* **Contexto:** LGPD (operadora de CPF/placa) e SUSEP (retenção imutável de 5 anos).
* **Opções:** (a) on-premise; (b) cloud pública (região `sa-east-1`); (c) híbrido.
* **Escolha:** **cloud pública em região brasileira (`sa-east-1`)** para serviços stateless e Redis gerenciado com residência no Brasil e object storage com Object Lock (WORM) para auditoria.
* **Consequências:** reduz custo de operação física e atende residência de dados; adiciona dependência de provedor e custo mensal de armazenamento/rede.

---

## 6. Operação e Gestão de Mudanças

### Alertas
| Alerta | Métrica / Expressão PromQL | Limiar | Ação |
| --- | --- | --- | --- |
| Circuito aberto prolongado | `prumo_breaker_state{partner!=""} == 1` | por `> 2m` | Acionar plantão e verificar saúde da seguradora |
| Queda brusca de hit rate | `sum(rate(prumo_cache_requests_total{result="hit"}[5m])) / sum(rate(prumo_cache_requests_total[5m]))` | `< 0.15` por `> 10m` | Verificar Redis (disponibilidade/memória) e TTL |
| Latência alta na borda | `histogram_quantile(0.95, sum(rate(http_client_request_duration_seconds_bucket[5m])) by (le, server_address))` | `> 1.0s` por `> 5m` | Inspecionar concorrência e timeout configurado |

### Runbook: Parceira com circuito aberto
1. **Sintoma:** alerta `prumo_breaker_state == 1` e aumento de `missing_partners` nas respostas.
2. **Verificação:** confirmar no Prometheus `increase(prumo_breaker_transitions_total[5m])` e no Jaeger a presença do atributo `breaker.short_circuit=true`.
3. **Mitigação:** validar se a plataforma está servindo respostas parciais (`degraded: true`) para as demais parceiras sem gerar `502`.
4. **Escalonamento:** se persistir por `> 15 min`, acionar o suporte técnico da seguradora parceira e registrar incidente.

### Gestão de mudança do TTL
Alterações em `CACHE_TTL_SECONDS` exigem aprovação conjunta de Produto/Comercial (teto de 24 h) e Segurança/DPO (minimização LGPD), nunca ultrapassando `valid_for_seconds` contratado sem validação formal.

---

## 7. Recuperação de Desastres

| Classe de dado | RTO | RPO |
| --- | --- | --- |
| Cache de cotações (Redis) | 5 min | Perda aceita (efêmero) |
| Trilha de auditoria (SUSEP, proposta) | 24 h | 15 min |

### Três cenários
1. **Redis perdido:** API continua funcionando consultando as parceiras diretamente; custo sobe temporariamente (hit rate vai a `0%`); volta ocorre ao subir novo Redis vazio.
2. **Parceira fora por 6 horas:** breaker permanece `open` (com sondagens em `half-open` a cada `15 s`), evitando `R$ 0,04` em chamadas falhas; corretoras recebem respostas parciais (`degraded: true`) das outras 2 seguradoras.
3. **Perda do site / região:** failover para região secundária no Brasil (`sa-east-1` multi-AZ) com restore de configuração via IaC; cotações em cache são reaquecidas organicamente.

---

## 8. Tecnologias, Custos e Pessoal

### Conta de parceiro (120.000 cotações/dia útil × 22 dias = 2.640.000 cotações/mês)
| Cenário | Hit rate | Consultas compradas/mês | Custo parceiro/mês (`R$ 0,04`) | Receita bruta (`R$ 0,25`/cotação) | Economia/mês |
| --- | --- | --- | --- | --- | --- |
| **Hoje (sem cache)** | 0% | 7.920.000 | R$ 316.800,00 | R$ 660.000,00 | R$ 0,00 |
| **Com cache (conservador)** | 20% | 6.336.000 | R$ 253.440,00 | R$ 660.000,00 | R$ 63.360,00 |
| **Com cache (pressuposto P1)** | 35% | 5.148.000 | R$ 205.920,00 | R$ 660.000,00 | R$ 110.880,00 |

### Custo de auditoria (SUSEP — por cotação apresentada, não por consulta comprada)
* Volume: `2.640.000` cotações apresentadas/mês ≈ `31.680.000` cotações/ano (~2 KB/cotação JSON comprimido ≈ `~63 GB/ano`).
* **Ano 1:** ~63 GB acumulados em armazenamento imutável (WORM, ~R$ 0,15/GB-mês) → **~R$ 113,40/ano** em storage (+ ~R$ 50/mês de ingestão/indexação).
* **Ano 5:** ~315 GB acumulados → **~R$ 567,00/ano** em storage (+ ~R$ 50/mês de ingestão/indexação).

### Infraestrutura e Pessoal (estimativa mensal)
* **Redis gerenciado (2 GB):** ~R$ 450,00/mês.
* **Observabilidade (Collector/Prometheus/Jaeger):** ~R$ 600,00/mês.
* **Manutenção (fração de SRE/Dev):** ~R$ 4.000,00/mês.
* **Payback:** mesmo no cenário conservador (20% de hit rate = `R$ 63.360/mês`), a economia supera em mais de 12x o custo incremental de Redis + observabilidade + operação (`~R$ 5.050/mês`).
