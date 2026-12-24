#!/bin/sh
# The Hanoi PoP's router is overloaded for 30 s: its BGP and BFD programs get 1% of a CPU, shared with
# 100 other busy programs. The kernel still forwards the users' packets, so the PoP works all the time.
# Do its users move to another PoP? Hold time 180 s and 9 s, without and with BFD (3 or 10 lost packets).
. "$(dirname "$0")/world-lib.sh"
export MODE=anycast
users="user-hanoi user-bangkok" # the only users of the Hanoi PoP

# overload POP SECONDS
overload() {
  docker exec world-pop-$1-1 sh -c '
    cd /sys/fs/cgroup; mkdir -p rest frr
    for p in $(cat cgroup.procs); do echo $p > rest/cgroup.procs; done 2> /dev/null
    echo +cpu > cgroup.subtree_control
    for p in $(pidof watchfrr zebra mgmtd bgpd staticd bfdd); do echo $p > frr/cgroup.procs; done
    echo "1000 100000" > frr/cpu.max # 1 ms of CPU every 100 ms
    for i in $(seq 100); do sh -c "echo \$\$ > frr/cgroup.procs; while :; do :; done" & done
    sleep '$2'
    echo max > frr/cpu.max
    kill $(jobs -p)'
}

for config in ${CONFIGS:-hold180 hold9 bfd bfd-hold9 bfd-lost10}; do
  export BFD_LOST=3
  case $config in
    hold180) export KEEPALIVE=60 HOLD=180 BFD=0 ;;
    hold9) export KEEPALIVE=3 HOLD=9 BFD=0 ;;
    bfd) export KEEPALIVE=60 HOLD=180 BFD=1 ;;
    bfd-hold9) export KEEPALIVE=3 HOLD=9 BFD=1 ;;
    bfd-lost*) export KEEPALIVE=60 HOLD=180 BFD=1 BFD_LOST=${config#bfd-lost} ;;
  esac
  for run in ${RUNS:-1 2 3 4 5}; do
    grep -qs "^$config run-$run " results/busy/summary.txt && continue # already measured
    measure "busy/$config/run-$run" 90 "sleep 15; mark; overload hanoi 30; mark"
    echo "$config run-$run $(result -from $(at 2) -users hanoi,bangkok)" | save
    # Why the ISP's router last ended the BGP session: "Hold Timer Expired", "BFD Down" or never.
    docker exec world-isp-hanoi-1 vtysh -c 'show bgp neighbors 10.13.1.3' 2> /dev/null |
      grep -E 'Connections established|Last reset|Hold Timer|BFD' | inside "cat > /results/$dir/isp.log"
  done
done
