# Observability Runbook

## Stack

- Victoria Metrics k8s stack
- Alertmanager
- Grafana
- Loki
- Alloy

## Minimum production posture

- retention policies explicitly set
- persistent volumes for TSDB and log storage
- alert routing with tested receivers

## Operational checks

- scrape target health
- alertmanager config validity
- dashboard datasource availability
