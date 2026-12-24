#!/bin/sh
# Normal load on one PoP (4 cache servers), repeated 5 times with the same requests.
. "$(dirname "$0")/lib.sh"
for run in 1 2 3 4 5; do
  measure "baseline/run-$run" 120
done
