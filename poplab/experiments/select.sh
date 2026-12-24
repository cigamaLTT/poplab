#!/bin/sh
# How users are sent to a PoP: anycast (BGP), DNS nearest PoP, DNS nearest PoP with load.
# 90 s of normal traffic, then 90 s where Hanoi's users send 10 times more (PoP capacity 250 requests/s).
. "$(dirname "$0")/world-lib.sh"
for MODE in anycast nearest load; do
  export MODE
  for run in 1 2 3 4 5; do
    measure "select/$MODE/run-$run" 180 "sleep 90; mark; hot 90"
    start=$(at 1) hot=$(at 2)
    echo "$MODE run-$run" \
      "normal: $(result -from $((start + 30)) -to $hot)" \
      "hot: $(result -from $hot)" \
      "hot-hanoi: $(result -from $hot -users hanoi,hanoi-hot,bangkok)" | save
  done
done
