#!/bin/sh
# One of 4 cache servers is killed 60 s into the run and comes back at 120 s, either as the
# same container (same name, same disk: "keep") or as a new container (empty disk: "new").
. "$(dirname "$0")/lib.sh"
for mode in keep new; do
  if [ $mode = keep ]; then back="docker start poplab-cache-hanoi-2"
  else back="docker rm -f poplab-cache-hanoi-2 && docker compose up -d --no-recreate --scale cache-hanoi=4 cache-hanoi 2> /dev/null"; fi
  for run in 1 2 3 4 5; do
    measure "restart/$mode/run-$run" 240 "docker kill poplab-cache-hanoi-2; mark; sleep 60; $back; mark"
    echo "$mode run-$run kill: $(result -event $(at 1)) back: $(result -event $(at 2))" | save
  done
done
