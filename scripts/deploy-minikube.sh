#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NAMESPACE="highload"
MINIKUBE_CPUS="${MINIKUBE_CPUS:-4}"
MINIKUBE_MEMORY="${MINIKUBE_MEMORY:-6g}"

for command in docker minikube kubectl helm; do
  command -v "$command" >/dev/null || {
    echo "Required command not found: $command" >&2
    exit 1
  }
done

if ! minikube status --format='{{.Host}}' 2>/dev/null | grep -q Running; then
  minikube start --driver=docker --cpus="$MINIKUBE_CPUS" --memory="$MINIKUBE_MEMORY"
fi
minikube addons enable ingress
minikube addons enable metrics-server

helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update

docker build -t highload-service:local "$ROOT_DIR"
minikube image load highload-service:local

kubectl apply -f "$ROOT_DIR/deploy/kubernetes/namespace.yaml"
kubectl apply -f "$ROOT_DIR/deploy/kubernetes/configmap.yaml"
helm upgrade --install redis oci://registry-1.docker.io/bitnamicharts/redis \
  --namespace "$NAMESPACE" \
  --values "$ROOT_DIR/deploy/helm/redis-values.yaml" \
  --wait --timeout 5m

kubectl apply -f "$ROOT_DIR/deploy/kubernetes/app.yaml"
kubectl apply -f "$ROOT_DIR/deploy/kubernetes/hpa.yaml"
kubectl apply -f "$ROOT_DIR/deploy/kubernetes/ingress.yaml"

helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
  --namespace "$NAMESPACE" \
  --values "$ROOT_DIR/deploy/helm/monitoring-values.yaml" \
  --wait --timeout 8m

kubectl apply -f "$ROOT_DIR/deploy/kubernetes/service-monitor.yaml"
kubectl apply -f "$ROOT_DIR/deploy/monitoring/prometheus-rules.yaml"
kubectl apply -f "$ROOT_DIR/deploy/monitoring/grafana-dashboards.yaml"

kubectl wait --namespace "$NAMESPACE" \
  --for=condition=Available deployment/highload-service --timeout=3m

printf '\nApplication resources:\n'
kubectl get pods,svc,hpa,ingress --namespace "$NAMESPACE" --output wide
printf '\nMinikube IP: '
minikube ip
printf 'Add this mapping to /etc/hosts: <Minikube IP> highload.local\n'
printf 'Grafana credentials for the local lab: admin / admin\n'
