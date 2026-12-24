#!/bin/sh
# Normal load with 1, 10, 100 and 1000 points per server on the ring.
# No load limit (LOAD=0), so requests per server show only how evenly the points share the URLs.
. "$(dirname "$0")/lib.sh"
export LOAD=0
for POINTS in 1 10 100 1000; do
  export POINTS
  for run in 1 2 3 4 5; do
    measure "points/$POINTS/run-$run" 120
    echo "$POINTS run-$run $(result)" | save
  done
done
