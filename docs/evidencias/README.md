# Evidências — Prumo Cota

| Evidência | Comando / Consulta | Artefato | Legenda |
| --- | --- | --- | --- |
| Relatório antes/depois | `make down && make reproduce` | `reproduce-antes.txt`, `reproduce-depois.txt` | Substitua pela saída real da sua máquina |
| Saída do `make test` | `make test` | `make-test.txt` | Todos os testes determinísticos passando |
| Trace com breaker aberto | Jaeger (`Last Hour`) | `trace-breaker-open.json` | Requisição sem span de saída para a parceira |
| Trace servido de cache | Jaeger (`Last Hour`) | `trace-cache-hit.json` | Cotação respondida sem spans externos |
| Estado do breaker no tempo | `prumo_breaker_state[5m]` | `breaker-state.png` | Degrau `closed -> open -> half-open -> closed` |
| Hit rate do cache | `sum(rate(prumo_cache_requests_total{result="hit"}[5m])) / sum(rate(prumo_cache_requests_total[5m]))` | `cache-hit-rate.png` | Curva subindo com o aquecimento do cache |
| p95 do `POST /quotes` | `histogram_quantile(0.95, sum(rate(http_server_request_duration_seconds_bucket[5m])) by (le))` | `p95-antes.png`, `p95-depois.png` | Comparação na mesma escala |
