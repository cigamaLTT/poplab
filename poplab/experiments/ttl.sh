#!/bin/sh
# TTL of the DNS answers: 5, 20 (Akamai), 30, 60 (CloudFront) and 300 s. The Hanoi PoP loses power 60 s into the run;
# its users (Hanoi, Bangkok) can only move once their DNS answer expires.
. "$(dirname "$0")/world-lib.sh"
export MODE=nearest
for TTL in 20 60 5 30 300; do
  export TTL
  for run in 1 2 3 4 5; do
    grep -qs "^$TTL run-$run " results/ttl/summary.txt && continue # already measured
    measure "ttl/$TTL/run-$run" 390 "sleep 60; mark; poweroff hanoi"
    start=$(at 1) off=$(at 2)
    queries=$(docker logs --since $start --until $((start + 390)) world-dns-1 2>&1 | grep -c QUERY)
    echo "$TTL run-$run dns_queries=$queries" \
      "before: $(result -from $start -to $off -users hanoi,bangkok)" \
      "after: $(result -from $off -dead hanoi -users hanoi,bangkok)" | save
  done
done
