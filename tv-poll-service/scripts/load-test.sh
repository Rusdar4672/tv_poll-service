#!/bin/bash
set -e

CODE=$1
OPTION_ID=$2
BASE_URL=${3:-"http://localhost:8080"}

if [ -z "$CODE" ] || [ -z "$OPTION_ID" ]; then
    echo "Usage: ./scripts/load-test.sh <POLL_CODE> <OPTION_ID> [BASE_URL]"
    echo "Example: ./scripts/load-test.sh K7M2PX 8d49a0a0-6c9b-4b15-b280-9283fbbecb55"
    exit 1
fi

echo "==> Starting benchmark for poll CODE: $CODE on $BASE_URL"

hey -n 10000 -c 50 -m POST \
  -H "Content-Type: application/json" \
  -d "{\"option_id\":\"$OPTION_ID\"}" \
  "$BASE_URL/api/polls/$CODE/vote"