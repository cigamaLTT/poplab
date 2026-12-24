#!/bin/sh
# Does MRAI 30 s (RFC 4271) change anything when the cable is bad? BFD with and without it, 10 runs each,
# in turns. 30-90 s: the cable between the Hanoi PoP and its ISP loses 30% of the packets.
. "$(dirname "$0")/world-lib.sh"
export MODE=anycast BFD=1
for run in 1 2 3 4 5 6 7 8 9 10; do
  for MRAI in 0 30; do
    export MRAI
    grep -qs "^mrai$MRAI run-$run " results/flaky/summary.txt && continue # already measured
    measure "flaky/mrai$MRAI/run-$run" 95 "sleep 30; mark; flaky hanoi 10.13.1.0/24 60; mark"
    echo "mrai$MRAI run-$run $(result -from $(at 2) -to $(at 3) -users hanoi,bangkok)" | save
  done
done
