# Entry point of the FRR routers of the multi-PoP lab (world.yml).
#   AS, ID          BGP AS number and router id
#   NEIGHBORS       "address:AS ..." of the BGP neighbors
#   DELAYS          "network=delay ...": delay of the packets sent on each network (half of the cable's RTT)
#   LB, ANYCAST     PoP routers only: the anycast address is announced while the lb answers /health
#   KEEPALIVE, HOLD, MRAI, BFD   BGP timers of the experiments
set -e
ip route del default || true

for d in $DELAYS; do
  dev=$(ip -o -4 addr show to "${d%=*}" | cut -d' ' -f2)
  tc qdisc add dev "$dev" root netem delay "${d#*=}"
done

sed -i 's/^bgpd=no/bgpd=yes/; s/^bfdd=no/bfdd=yes/' /etc/frr/daemons
{
  echo "frr defaults traditional"
  echo "hostname $(hostname)"
  echo "router bgp $AS"
  echo " bgp router-id $ID"
  echo " no bgp ebgp-requires-policy"
  echo " timers bgp $KEEPALIVE $HOLD"
  for n in $NEIGHBORS; do
    echo " neighbor ${n%:*} remote-as ${n#*:}"
    echo " neighbor ${n%:*} timers connect 5"
    echo " neighbor ${n%:*} advertisement-interval $MRAI"
    if [ "$BFD" = 1 ]; then echo " neighbor ${n%:*} bfd"; fi
  done
  echo " address-family ipv4 unicast"
  echo "  redistribute connected"
  echo "  redistribute static"
  echo " exit-address-family"
} > /etc/frr/frr.conf

# Health check of the PoP's lb: the anycast route exists only while the lb answers.
if [ -n "$LB" ]; then
  (
    up=0 failed=0
    while sleep 1; do
      if wget -q -T 1 -O /dev/null "http://$LB/health"; then
        failed=0
        if [ $up = 0 ]; then vtysh -c 'conf t' -c "ip route $ANYCAST/32 $LB" && up=1 && echo "lb up: announce $ANYCAST"; fi
      else
        failed=$((failed + 1))
        if [ $up = 1 ] && [ $failed -ge 2 ]; then vtysh -c 'conf t' -c "no ip route $ANYCAST/32 $LB" && up=0 && echo "lb down: withdraw $ANYCAST"; fi
      fi
    done
  ) &
fi

exec /usr/lib/frr/docker-start
