#!/usr/bin/env bash
# Chaos: kill a random API pod and assert the service self-heals (H5.6).
#
# Preconditions: kubectl context points at the target cluster; the API is
# deployed as a Deployment with >=2 replicas (see infra/k8s) so killing one
# pod must not drop availability. Bounded worker pools (H2.2) and the
# transactional outbox (H2.1) make a single-pod loss non-destructive.
#
#   NAMESPACE=brainers-prod DEPLOY=brainers-api HEALTH_URL=https://api.example.com/healthz \
#     tests/chaos/pod-kill.sh
set -euo pipefail

NAMESPACE="${NAMESPACE:-brainers-prod}"
DEPLOY="${DEPLOY:-brainers-api}"
HEALTH_URL="${HEALTH_URL:?set HEALTH_URL to the public health endpoint}"
TIMEOUT="${TIMEOUT:-120}"

echo "== Baseline: replicas ready before chaos =="
kubectl -n "$NAMESPACE" get deploy "$DEPLOY" -o jsonpath='{.status.readyReplicas}/{.status.replicas}'; echo

victim=$(kubectl -n "$NAMESPACE" get pods -l app="$DEPLOY" -o jsonpath='{.items[0].metadata.name}')
echo "== Killing pod: $victim =="
kubectl -n "$NAMESPACE" delete pod "$victim" --grace-period=0 --force

echo "== Asserting health stays green through the kill =="
deadline=$((SECONDS + TIMEOUT))
fail=0
while [ $SECONDS -lt $deadline ]; do
  code=$(curl -s -o /dev/null -w '%{http_code}' "$HEALTH_URL" || echo 000)
  if [ "$code" != "200" ]; then
    fail=$((fail + 1))
    echo "  health check returned $code (consecutive failures: $fail)"
    if [ $fail -ge 5 ]; then
      echo "FAIL: health degraded for 5 consecutive checks after pod kill"
      exit 1
    fi
  else
    fail=0
  fi
  # Stop once the deployment reports all replicas ready again.
  ready=$(kubectl -n "$NAMESPACE" get deploy "$DEPLOY" -o jsonpath='{.status.readyReplicas}')
  want=$(kubectl -n "$NAMESPACE" get deploy "$DEPLOY" -o jsonpath='{.spec.replicas}')
  if [ "${ready:-0}" = "${want:-1}" ]; then
    echo "PASS: deployment recovered to $ready/$want ready replicas"
    exit 0
  fi
  sleep 2
done

echo "FAIL: deployment did not return to full readiness within ${TIMEOUT}s"
exit 1
