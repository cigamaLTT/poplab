#!/bin/sh
# Normal load with the lb's limit on requests per server each second: off (0), 1.25 and 2 times the average.
. "$(dirname "$0")/lib.sh"
for LOAD in 0 1.25 2; do
  export LOAD
  for run in 1 2 3 4 5; do
    measure "hotload/$LOAD/run-$run" 120
    echo "$LOAD run-$run $(result)" | save
  done
done
