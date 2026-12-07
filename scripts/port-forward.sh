#!/usr/bin/env bash
set -Eeuo pipefail

NAMESPACE="highload"
PIDS=()
cleanup() {
  if ((${#PIDS[@]})); then
    kill "${PIDS[@]}" 2>/dev/null || true
  fi
}
trap cleanup EXIT INT TERM

kubectl --namespace "$NAMESPACE" port-forward service/highload-service 8080:80 &
PIDS+=("$!")
kubectl --namespace "$NAMESPACE" port-forward service/monitoring-grafana 3000:80 &
PIDS+=("$!")
kubectl --namespace "$NAMESPACE" port-forward service/monitoring-kube-prometheus-prometheus 9090:9090 &
PIDS+=("$!")
kubectl --namespace "$NAMESPACE" port-forward service/monitoring-kube-prometheus-alertmanager 9093:9093 &
PIDS+=("$!")

printf 'Application: http://localhost:8080\n'
printf 'Grafana:     http://localhost:3000 (admin / admin)\n'
printf 'Prometheus:  http://localhost:9090\n'
printf 'Alertmanager: http://localhost:9093\n'
printf 'Press Ctrl+C to stop all forwards.\n'
wait
