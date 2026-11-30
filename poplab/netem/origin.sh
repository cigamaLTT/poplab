# Origin, Ashburn, US. Packets this container sends are delayed by half of the RTT
# (same city 5 ms, Hanoi - Ashburn 205 ms).
set -e

# No way out to the internet: only the lab network is reachable.
ip route del default

# Lanes for outgoing packets. Lane 1 (the default) has no delay.
tc qdisc add dev eth0 root handle 1: prio bands 3 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0

# to client
tc qdisc add dev eth0 parent 1:2 handle 20: netem delay 102.5ms
tc filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.100/32 flowid 1:2

# to cdn
tc qdisc add dev eth0 parent 1:3 handle 30: netem delay 102.5ms
tc filter add dev eth0 parent 1: protocol ip u32 match ip dst 10.10.0.20/32 flowid 1:3

# Run the program given in docker-compose.yml in place of this script.
exec "$@"
