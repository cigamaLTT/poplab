# Shared by the multi-PoP experiment scripts (world.yml, made by cmd/gencompose).
# Settings come from environment variables: MODE, TTL, CAPACITY (dns, lb), KEEPALIVE, HOLD, MRAI, BFD, BFD_LOST (routers).
cd "$(dirname "$0")/.."
export MODE=${MODE:-nearest} TTL=${TTL:-30} CAPACITY=${CAPACITY:-250}
export KEEPALIVE=${KEEPALIVE:-60} HOLD=${HOLD:-180} MRAI=${MRAI:-0} BFD=${BFD:-0} BFD_LOST=${BFD_LOST:-3}
dc() { docker compose -f world.yml "$@"; }
users=$(dc config --services | grep '^user-')
rate=40 # requests per second of each user group

# inside COMMAND: runs a shell command in a user container, which can write to /results.
inside() { dc exec -T user-hanoi sh -c "$1"; }

# mark: append the current unix time to results/DIR/events.
mark() { date +%s | inside "cat >> /results/$dir/events"; }

# load SECONDS OFFSET [DIR]: every user group sends its requests at the same time; user group
# number i starts at OFFSET + i*10000 in the list of URLs. With DIR, the results are kept there,
# plus the k6 dashboard of Hanoi's users (report-hanoi.html).
load() {
  i=0
  for u in $users; do
    out="" dash="-e K6_WEB_DASHBOARD=false"
    [ -n "$3" ] && out="--out json=/results/$3/$u.json.gz"
    [ -n "$3" ] && [ $u = user-hanoi ] && dash="-e K6_WEB_DASHBOARD=true -e K6_WEB_DASHBOARD_EXPORT=/results/$3/report-hanoi.html"
    dc exec -T $dash $u k6 run -q -e RATE=$rate -e DURATION=$1s -e TTL=$TTL \
      -e OFFSET=$(($2 + i * 10000)) $out /k6/world.js > /dev/null 2>&1 &
    i=$((i + 1))
  done
  wait
}

# hot SECONDS: Hanoi's users send 9 times more requests on top of their normal ones (10 times in all).
hot() {
  dc exec -T -e K6_WEB_DASHBOARD=false user-hanoi k6 run -q -e RATE=$((rate * 9)) -e DURATION=$1s -e TTL=$TTL \
    -e OFFSET=90000 --out json=/results/$dir/user-hanoi-hot.json.gz /k6/world.js > /dev/null 2>&1
}

# poweroff POP: the whole PoP stops at once (router, lb and cache servers). Its router first stops
# sending anything: like in a real power cut, nobody is told. (A killed program's connections are
# closed by the kernel, which would tell the ISP at once that the BGP session is over.)
poweroff() {
  docker exec world-pop-$1-1 sh -c 'for d in $(ls /sys/class/net | grep eth); do tc qdisc replace dev $d root netem loss 100%; done'
  docker kill world-pop-$1-1 world-lb-$1-1 world-cache-$1-1 world-cache-$1-2 > /dev/null
}

# flaky POP SECONDS: the cable between the PoP router and its ISP loses 30% of the packets.
flaky() {
  for r in pop isp; do docker exec world-$r-$1-1 sh -c "tc qdisc add dev \$(ip -o -4 addr show to $2 | cut -d' ' -f2) root netem loss 30%"; done
  sleep $3
  for r in pop isp; do docker exec world-$r-$1-1 sh -c "tc qdisc del dev \$(ip -o -4 addr show to $2 | cut -d' ' -f2) root"; done
}

# measure DIR SECONDS [EVENT]
# Every container is (re)started with the current settings, every lb and cache server is new
# (empty disks), and the run waits until every ISP routes the anycast address. Then a 60 s warm-up
# (not kept), then SECONDS measured, saved in results/DIR. EVENT (shell commands) starts with the
# measured part. results/DIR/events: start of the measured part, then one line per mark.
measure() {
  dir=$1 seconds=$2 event=$3
  echo "$dir: MODE=$MODE TTL=$TTL CAPACITY=$CAPACITY KEEPALIVE=$KEEPALIVE HOLD=$HOLD MRAI=$MRAI BFD=$BFD BFD_LOST=$BFD_LOST"
  dc rm -fs $(dc config --services | grep '^lb-\|^cache-') 2> /dev/null
  dc up -d 2> /dev/null
  until [ $(for r in $(dc config --services | grep '^isp-'); do docker exec world-$r-1 ip route show 10.255.0.1; done | grep -c .) = 12 ]; do sleep 2; done
  sleep 5 # the DNS server's health checks

  load 60 0
  inside "rm -rf /results/$dir; mkdir -p /results/$dir"
  mark
  if [ -n "$event" ]; then (eval "$event") & fi
  load $seconds 50000 $dir
  wait
  uptime | inside "cat > /results/$dir/load"
}

# at N: line N of the events file of the current run.
at() { inside "sed -n ${1}p /results/$dir/events"; }

# result FLAGS: the numbers of the current run (cmd/worldreport).
result() { dc exec -T user-hanoi worldreport "$@" /results/$dir; }

# save: add a line to the summary.txt of the experiment.
save() { inside "cat >> /results/${dir%%/*}/summary.txt"; }
