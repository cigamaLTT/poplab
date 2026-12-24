#!/bin/sh
# BGP timers with anycast: hold time 180 s (FRR default), 90 s (RFC 4271) and 9 s, BFD, BFD with MRAI 30 s,
# BFD with hold time 9 s, BFD that waits for 4 to 10 lost packets instead of 3.
# 30-90 s: the cable between the Hanoi PoP and its ISP loses 30% of the packets (wrong moves?);
# 120 s: the Hanoi PoP loses power (how long until its users reach another PoP?).
. "$(dirname "$0")/world-lib.sh"
export MODE=anycast
for config in ${CONFIGS:-hold180 hold90 hold9 bfd bfd-mrai30 bfd-hold9 bfd-lost4 bfd-lost5 bfd-lost6 bfd-lost8 bfd-lost10}; do
  export BFD_LOST=3
  case $config in
    hold180) export KEEPALIVE=60 HOLD=180 BFD=0 MRAI=0 ;;
    hold90) export KEEPALIVE=30 HOLD=90 BFD=0 MRAI=0 ;;
    hold9) export KEEPALIVE=3 HOLD=9 BFD=0 MRAI=0 ;;
    bfd) export KEEPALIVE=60 HOLD=180 BFD=1 MRAI=0 ;;
    bfd-mrai30) export KEEPALIVE=60 HOLD=180 BFD=1 MRAI=30 ;;
    bfd-hold9) export KEEPALIVE=3 HOLD=9 BFD=1 MRAI=0 ;;
    bfd-lost*) export KEEPALIVE=60 HOLD=180 BFD=1 BFD_LOST=${config#bfd-lost} MRAI=0 ;;
  esac
  for run in ${RUNS:-1 2 3 4 5}; do
    grep -qs "^$config run-$run " results/bgptimers/summary.txt && continue # already measured
    measure "bgptimers/$config/run-$run" 360 "sleep 30; mark; flaky hanoi 10.13.1.0/24 60; mark; sleep 30; mark; poweroff hanoi"
    bad=$(at 2) good=$(at 3) off=$(at 4)
    echo "$config run-$run" \
      "flaky: $(result -from $bad -to $good -users hanoi,bangkok)" \
      "poweroff: $(result -from $off -dead hanoi -users hanoi,bangkok)" | save
  done
done
