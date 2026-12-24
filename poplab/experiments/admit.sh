#!/bin/sh
# Normal load with files stored on their 1st or 2nd request; the cache size stays 20% of the avatars.
. "$(dirname "$0")/lib.sh"
for ADMIT in 1 2; do
  export ADMIT
  for run in 1 2 3 4 5; do
    measure "admit/$ADMIT/run-$run" 120
    echo "$ADMIT run-$run $(result)" | save
  done
done
