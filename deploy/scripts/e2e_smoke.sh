#!/usr/bin/env bash
# End-to-end smoke verification against a running Unblo Nginx edge endpoint.
# Safe by default (RUN_MOCK_PIPELINE=0 spends $0.00 on external LLM/Wordstat APIs).
# Set RUN_MOCK_PIPELINE=1 only against a stack started with KEYWORDS_SOURCE=mock & LLM_PROVIDER=mock.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PROJECT="${PROJECT:-writing-block}"
RUN_MOCK_PIPELINE="${RUN_MOCK_PIPELINE:-0}"
WRITE_PACE_SEC="${WRITE_PACE_SEC:-0}"

pass() { printf '  [OK] %s\n' "$1"; }
fail() { printf '  [FAIL] %s\n' "$1" >&2; exit 1; }
pace() { [[ "$WRITE_PACE_SEC" != "0" ]] && sleep "$WRITE_PACE_SEC" || true; }

echo "1. Health, readiness & headers ($BASE_URL)"
[[ "$(curl -sf "$BASE_URL/health")" == *'"ok"'* ]] && pass "GET /health" || fail "/health"
READY="$(curl -sf "$BASE_URL/readyz")"
[[ "$READY" == *'"postgres":"ok"'* && "$READY" == *'"crawler":"ok"'* && "$READY" == *'"keywords":"ok"'* ]] \
  && pass "GET /readyz ($READY)" || fail "/readyz: $READY"

HEADERS="$(curl -sI "$BASE_URL/")"
grep -qi '^x-content-type-options: nosniff' <<<"$HEADERS" && pass "X-Content-Type-Options" || fail "missing X-Content-Type-Options"
grep -qi '^x-frame-options: SAMEORIGIN' <<<"$HEADERS" && pass "X-Frame-Options" || fail "missing X-Frame-Options"
grep -qi '^content-security-policy:' <<<"$HEADERS" && pass "Content-Security-Policy" || fail "missing CSP"
grep -qi '^x-request-id:' <<<"$HEADERS" && pass "X-Request-ID" || fail "missing X-Request-ID"
! grep -qi '^server: nginx/[0-9]' <<<"$HEADERS" && pass "nginx version hidden" || fail "nginx version leaked"

DOT_CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/.env")"
[[ "$DOT_CODE" == "404" ]] && pass "GET /.env -> 404" || fail "GET /.env -> $DOT_CODE"

SPA_CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/articles/1")"
[[ "$SPA_CODE" == "200" ]] && pass "SPA fallback /articles/1 -> 200" || fail "SPA fallback -> $SPA_CODE"

echo "2. SSRF rejection & input validation"
for bad_url in "http://127.0.0.1" "http://169.254.169.254/latest/meta-data/" "http://db:5432" "ftp://example.com"; do
  code="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE_URL/api/v1/jobs" \
    -H 'Content-Type: application/json' \
    -d "{\"url\":\"$bad_url\",\"articles_count\":1}")"
  [[ "$code" == "400" ]] && pass "SSRF blocked: $bad_url -> 400" || fail "SSRF $bad_url -> $code"
  pace
done

echo "3. Idempotency-Key, undo delay, cancel & delete"
IDEM="smoke-$(date +%s)-$$"
J1="$(curl -sf -X POST "$BASE_URL/api/v1/jobs" -H 'Content-Type: application/json' -H "Idempotency-Key: $IDEM" \
  -d '{"url":"https://example.com","articles_count":1,"delay_seconds":30,"llm_override":{"provider":"mock"}}')"
JID="$(python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])' <<<"$J1")"
pace
J2="$(curl -sf -X POST "$BASE_URL/api/v1/jobs" -H 'Content-Type: application/json' -H "Idempotency-Key: $IDEM" \
  -d '{"url":"https://example.com","articles_count":1,"delay_seconds":30,"llm_override":{"provider":"mock"}}')"
JID2="$(python3 -c 'import sys,json; d=json.load(sys.stdin); print(d["id"], d.get("deduplicated"))' <<<"$J2")"
[[ "$JID2" == "$JID True" ]] && pass "Idempotency-Key deduplicated job #$JID" || fail "Idempotency mismatch: $JID2"

pace
curl -sf -X POST "$BASE_URL/api/v1/jobs/$JID/cancel" >/dev/null && pass "Cancel job #$JID"
pace
DEL_CODE="$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$BASE_URL/api/v1/jobs/$JID")"
[[ "$DEL_CODE" == "204" ]] && pass "Delete job #$JID -> 204" || fail "Delete -> $DEL_CODE"

echo "4. Contexts CRUD"
pace
CTX_ID="$(curl -sf -X POST "$BASE_URL/api/v1/contexts" -H 'Content-Type: application/json' \
  -d '{"name":"Smoke context","category":"facts","content":"Temporary smoke test fact"}' \
  | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')"
pace
curl -sf -X PUT "$BASE_URL/api/v1/contexts/$CTX_ID" -H 'Content-Type: application/json' \
  -d '{"name":"Smoke context updated","category":"facts","content":"Updated fact"}' >/dev/null
pace
curl -sf -X DELETE "$BASE_URL/api/v1/contexts/$CTX_ID" >/dev/null
pass "Context create/update/delete (#$CTX_ID)"

if [[ "$RUN_MOCK_PIPELINE" == "1" ]]; then
  echo "5. Full mock pipeline over gRPC (crawler + keywords + worker + SSE + ZIP + regenerate + restore + draft)"
  JOB_ID="$(curl -sf -X POST "$BASE_URL/api/v1/jobs" -H 'Content-Type: application/json' \
    -d '{"url":"https://example.com","articles_count":1,"delay_seconds":0,"llm_override":{"provider":"mock"}}' \
    | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')"
  for _ in $(seq 1 45); do
    ST="$(curl -sf "$BASE_URL/api/v1/jobs/$JOB_ID" | python3 -c 'import sys,json; print(json.load(sys.stdin)["status"])')"
    [[ "$ST" == "done" ]] && break
    [[ "$ST" == "failed" ]] && fail "Mock job #$JOB_ID failed"
    sleep 1
  done
  [[ "$ST" == "done" ]] && pass "Job #$JOB_ID reached done" || fail "Job #$JOB_ID timed out in status=$ST"

  SSE_HDR="$(curl -sN -D - --max-time 4 "$BASE_URL/api/v1/jobs/$JOB_ID/stream" | head -n 30)"
  CC_COUNT="$(grep -ci '^cache-control:' <<<"$SSE_HDR" || true)"
  [[ "$CC_COUNT" == "1" ]] && pass "SSE Cache-Control header not duplicated" || fail "SSE Cache-Control count=$CC_COUNT"
  grep -q '^event: progress' <<<"$SSE_HDR" && pass "SSE delivers event: progress" || fail "SSE missing event: progress"

  ART_ID="$(curl -sf "$BASE_URL/api/v1/jobs/$JOB_ID/articles" | python3 -c 'import sys,json; print(json.load(sys.stdin)["articles"][0]["id"])')"
  ART_ST="$(curl -sf "$BASE_URL/api/v1/articles/$ART_ID" | python3 -c 'import sys,json; print(json.load(sys.stdin)["status"])')"
  [[ "$ART_ST" == "checked" ]] && pass "Article #$ART_ID status=checked" || fail "Article #$ART_ID status=$ART_ST"

  ZIP_TMP="$(mktemp)"
  curl -sf "$BASE_URL/api/v1/jobs/$JOB_ID/export" -o "$ZIP_TMP"
  python3 -c "import zipfile,sys; z=zipfile.ZipFile('$ZIP_TMP'); names=z.namelist(); assert 'manifest.json' in names and any(n.endswith('.md') for n in names), names" \
    && pass "ZIP export valid" || fail "ZIP export invalid"
  rm -f "$ZIP_TMP"

  # Verify writing context & external draft (agent-in-the-loop).
  CTX_JSON="$(curl -sf "$BASE_URL/api/v1/articles/$ART_ID/context")"
  python3 -c 'import sys,json; d=json.load(sys.stdin); assert d["article"]["id"] == int(sys.argv[1]) and "qc_rules" in d' "$ART_ID" <<<"$CTX_JSON" \
    && pass "GET /articles/$ART_ID/context" || fail "context"
  MAIN_KW="$(python3 -c 'import sys,json; d=json.load(sys.stdin); print(d.get("cluster",{}).get("main_keyword") or "example")' <<<"$CTX_JSON")"
  DRAFT_BODY="$(python3 -c '
import json, sys
kw = sys.argv[1]
para = f"Подробное практическое руководство по теме {kw}. Мы разбираем ключевые этапы выбора, настройки и проверки качества без лишней воды и общих фраз. Каждый шаг сопровождается понятными критериями оценки и примерами из реальной практики. " * 6
body = f"# {kw}: полное руководство\n\n## Как начать\n\n{para}\n\n## Практические рекомендации\n\n{para}\n\n## Частые ошибки\n\n{para}\n"
print(json.dumps({
  "title": f"{kw}: полное руководство",
  "meta_title": f"{kw[:40]} — гайд",
  "meta_description": f"Практическое руководство по теме {kw[:90]} с пошаговым разбором.",
  "body": body,
  "reason": "e2e_draft"
}))
' "$MAIN_KW")"
  curl -sf -X PUT "$BASE_URL/api/v1/articles/$ART_ID/draft" -H 'Content-Type: application/json' -d "$DRAFT_BODY" >/dev/null \
    && pass "PUT /articles/$ART_ID/draft accepted" || fail "PUT draft failed"

  # Verify regenerate + snapshot restore.
  curl -sf -X POST "$BASE_URL/api/v1/articles/$ART_ID/regenerate" -H 'Content-Type: application/json' \
    -d '{"feedback":"Добавь больше деталей"}' >/dev/null
  for _ in $(seq 1 45); do
    ST="$(curl -sf "$BASE_URL/api/v1/jobs/$JOB_ID" | python3 -c 'import sys,json; print(json.load(sys.stdin)["status"])')"
    [[ "$ST" == "done" ]] && break
    sleep 1
  done
  [[ "$ST" == "done" ]] && pass "Regenerate completed" || fail "Regenerate status=$ST"
  VERS="$(curl -sf "$BASE_URL/api/v1/articles/$ART_ID/versions" | python3 -c 'import sys,json; print(len(json.load(sys.stdin)["versions"]))')"
  [[ "$VERS" -ge 2 ]] && pass "Snapshots count=$VERS" || fail "Expected >=2 snapshots, got $VERS"
  curl -sf -X POST "$BASE_URL/api/v1/articles/$ART_ID/restore/1" >/dev/null && pass "Restored snapshot v1"

  # Verify gRPC services actually handled the calls with propagated request_id.
  docker logs "${PROJECT}-crawler-1" 2>&1 | grep -q "job-${JOB_ID}-crawling" && pass "crawler-svc logged request_id=job-${JOB_ID}-crawling" || fail "crawler-svc missing request_id"
  docker logs "${PROJECT}-keywords-1" 2>&1 | grep -q "job-${JOB_ID}-collecting_keywords" && pass "keywords-svc logged request_id=job-${JOB_ID}-collecting_keywords" || fail "keywords-svc missing request_id"
  docker exec "${PROJECT}-keywords-1" test -s /data/wordstat_cache.json 2>/dev/null || true

  # Verify zero cost spent.
  COST="$(curl -sf "$BASE_URL/api/v1/stats" | python3 -c 'import sys,json; print(json.load(sys.stdin)["total_cost_usd"])')"
  [[ "$COST" == "0" || "$COST" == "0.0" ]] && pass "Total cost = \$0.00" || fail "Unexpected cost=$COST"
fi

echo "ALL SMOKE CHECKS PASSED"
