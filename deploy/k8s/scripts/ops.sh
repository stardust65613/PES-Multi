#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  ops.sh <up|down> <dev|staging|prod|monitoring>
  ops.sh status

Examples:
  ops.sh down staging
  ops.sh up dev
  ops.sh down monitoring
  ops.sh status

Note:
  Only safe when Argo CD Applications do NOT have automated selfHeal enabled;
  otherwise Argo CD may scale workloads back to their desired state.
EOF
}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "[ERROR] Missing required command: $1" >&2
    exit 1
  fi
}

resolve_namespace() {
  case "$1" in
    dev)        echo "pes-dev" ;;
    staging)    echo "pes-staging" ;;
    prod)       echo "pes-prod" ;;
    monitoring) echo "monitoring" ;;
    *)
      echo "[ERROR] Invalid target: $1 (expected: dev|staging|prod|monitoring)" >&2
      usage
      exit 1
      ;;
  esac
}

print_status() {
  echo "[INFO] Pods across pes-* and monitoring:"
  kubectl get pods -n pes-dev -n pes-staging -n pes-prod -n monitoring 2>/dev/null || true

  echo ""
  echo "[INFO] Node resource usage:"
  kubectl top nodes 2>/dev/null || echo "[WARN] metrics-server unavailable for kubectl top nodes"
}

require_cmd kubectl

if [[ $# -lt 1 ]]; then
  usage
  exit 1
fi

ACTION="$1"

if [[ "${ACTION}" == "status" ]]; then
  print_status
  exit 0
fi

if [[ $# -ne 2 ]]; then
  usage
  exit 1
fi

TARGET="$2"
NS="$(resolve_namespace "${TARGET}")"

case "${ACTION}" in
  up)   REPLICAS=1 ;;
  down) REPLICAS=0 ;;
  *)
    echo "[ERROR] Invalid action: ${ACTION} (expected: up|down|status)" >&2
    usage
    exit 1
    ;;
esac

if ! kubectl get namespace "${NS}" >/dev/null 2>&1; then
  echo "[ERROR] Namespace '${NS}' does not exist. Run bootstrap.sh first." >&2
  exit 1
fi

echo "[INFO] Scaling deployments and statefulsets in '${NS}' to replicas=${REPLICAS}..."
WORKLOADS="$(kubectl get deploy,statefulset -n "${NS}" -o name 2>/dev/null || true)"

if [[ -z "${WORKLOADS}" ]]; then
  echo "[WARN] No Deployments or StatefulSets found in namespace '${NS}'."
else
  # shellcheck disable=SC2086
  kubectl scale ${WORKLOADS} -n "${NS}" --replicas="${REPLICAS}"
  kubectl rollout status deploy -n "${NS}" --timeout=120s 2>/dev/null || true
fi

echo ""
echo "[INFO] Node resource usage after '${ACTION} ${TARGET}':"
kubectl top nodes 2>/dev/null || echo "[WARN] metrics-server unavailable for kubectl top nodes"
