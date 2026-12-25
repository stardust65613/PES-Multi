#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
K8S_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ARGOCD_DIR="${K8S_DIR}/argocd"

NAMESPACES=(
  "argocd"
  "pes-dev"
  "pes-staging"
  "pes-prod"
  "monitoring"
)

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "[ERROR] Missing required command: $1" >&2
    exit 1
  fi
}

require_cmd kubectl

echo "[INFO] Verifying Kubernetes cluster connectivity..."
kubectl cluster-info >/dev/null

echo "[INFO] Ensuring required namespaces exist..."
for ns in "${NAMESPACES[@]}"; do
  kubectl create namespace "${ns}" --dry-run=client -o yaml | kubectl apply -f -
done

if [[ ! -d "${ARGOCD_DIR}/projects" ]]; then
  echo "[ERROR] Directory not found: ${ARGOCD_DIR}/projects" >&2
  exit 1
fi

if [[ ! -d "${ARGOCD_DIR}/apps" ]]; then
  echo "[ERROR] Directory not found: ${ARGOCD_DIR}/apps" >&2
  exit 1
fi

echo "[INFO] Applying Argo CD AppProjects..."
kubectl apply -f "${ARGOCD_DIR}/projects/"

echo "[INFO] Applying Argo CD Applications..."
kubectl apply -f "${ARGOCD_DIR}/apps/"

echo "[INFO] Current Argo CD Applications:"
kubectl get applications -n argocd 2>/dev/null || true

echo "[INFO] Bootstrap completed."
