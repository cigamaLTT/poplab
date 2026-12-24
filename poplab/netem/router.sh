# Entry point of the FRR routers of the multi-PoP lab (world.yml).
#   AS, ID          BGP AS number and router id
#   NEIGHBORS       "address:AS ..." of the BGP neighbors
#   DELAYS          "network=delay ...": delay of the packets sent on each network (half of the cable's RTT)
#   LB, ANYCAST     PoP routers only: the anycast address is announced while the lb answers /health
#   KEEPALIVE, HOLD, MRAI, BFD   BGP timers of the experiments
#   BFD_LOST        BFD packets lost in a row before a neighbor is dead
set -e
ip route del default || true
# Paths can differ in each direction (like on the internet): do not drop packets that come back another way.
for f in /proc/sys/net/ipv4/conf/*/rp_filter; do echo 0 > "$f"; done

for d in $DELAYS; do
  dev=$(ip -o -4 addr show to "${d%=*}" | cut -d' ' -f2)
  tc qdisc add dev "$dev" root netem delay "${d#*=}"
done

sed -i 's/^bgpd=no/bgpd=yes/; s/^bfdd=no/bfdd=yes/' /etc/frr/daemons
cat > /etc/frr/frr.conf <<EOF
frr defaults traditional
hostname $(hostname)
bfd
 profile lab
  detect-multiplier $BFD_LOST
router bgp $AS
 bgp router-id $ID
 no bgp ebgp-requires-policy
 timers bgp $KEEPALIVE $HOLD
 address-family ipv4 unicast
  redistribute connected
  redistribute static
 exit-address-family
EOF
for n in $NEIGHBORS; do # 10.13.1.2:64601
  ip=${n%:*}            # 10.13.1.2
  as=${n#*:}            # 64601
  cat >> /etc/frr/frr.conf <<EOF
 neighbor $ip remote-as $as
 neighbor $ip timers connect 5
 neighbor $ip advertisement-interval $MRAI
EOF
  if [ "$BFD" = 1 ]; then printf " neighbor $ip bfd\n neighbor $ip bfd profile lab\n" >> /etc/frr/frr.conf; fi
done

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
