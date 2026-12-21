# Delays every packet this container sends on the network $NET by $DELAY.
# One PoP (docker-compose.yml): both ends delay, so DELAY is half of the round-trip time
# (same city 5 ms -> 2.5ms, Hanoi - Ashburn 205 ms -> 102.5ms).
# Multi-PoP (world.yml): only this end delays, so DELAY is the whole round-trip time.
# Then runs the program given in docker-compose.yml.
# Multi-PoP lab only (world.yml): GW = router to send everything else to,
# ANYCAST = extra address of an lb, RESOLVER = DNS server of the users.
set -e

# No way out to the internet: only the lab networks are reachable.
ip route del default
[ -n "$GW" ] && ip route add default via "$GW"
[ -n "$ANYCAST" ] && ip addr add "$ANYCAST/32" dev lo
[ -n "$RESOLVER" ] && echo "nameserver $RESOLVER" > /etc/resolv.conf

if [ -n "$NET" ]; then
  dev=$(ip -o -4 addr show to "$NET" | cut -d' ' -f2)
  tc qdisc add dev "$dev" root netem delay "$DELAY"
fi

exec "$@"
