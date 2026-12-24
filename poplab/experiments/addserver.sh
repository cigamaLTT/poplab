#!/bin/sh
# One cache server is added 60 s into the run (4->5, 8->9, 16->17 servers) and removed again
# at 150 s, consistent hashing vs hash mod n.
# The whole PoP always caches 20% of the avatars (5160 KB), shared by the first n servers.
# No load limit (LOAD=0): hash mod n has none, so both share URLs only by hash.
. "$(dirname "$0")/lib.sh"
for HASH in ring mod; do
  for CACHES in 4 8 16; do
    export HASH CACHES CACHE_KB=$((5160 / CACHES)) LOAD=0
    scale() { docker compose up -d --no-recreate --scale cache-hanoi=$1 cache-hanoi 2> /dev/null; }
    for run in 1 2 3 4 5; do
      measure "addserver/$HASH-$CACHES/run-$run" 210 "scale $((CACHES + 1)); mark; sleep 90; scale $CACHES; mark"
      add=$(at 1) remove=$(at 2)
      echo "$HASH $CACHES run-$run add: $(result -event $add) remove: $(result -event $remove -base $add)" | save
    done
  done
done
