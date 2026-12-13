# Delays every packet this container sends on the backbone network (10.0.0.0/24)
# by $DELAY, half of the round-trip time (same city 5 ms -> 2.5ms, Hanoi - Ashburn 205 ms -> 102.5ms).
# Then runs the program given in docker-compose.yml.
set -e

# No way out to the internet: only the lab networks are reachable.
ip route del default

dev=$(ip -o -4 addr show to 10.0.0.0/24 | cut -d' ' -f2)
tc qdisc add dev "$dev" root netem delay "$DELAY"

exec "$@"
