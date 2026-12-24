# Shared by the experiment scripts. Settings come from environment variables:
#   CACHES (servers in the PoP), CACHE_KB (cache size per server), ADMIT (edge flag), HASH, LOAD, POINTS (lb flags).
cd "$(dirname "$0")/.."
export CACHES=${CACHES:-4} CACHE_KB=${CACHE_KB:-1290} ADMIT=${ADMIT:-1} HASH=${HASH:-ring} LOAD=${LOAD:-1.25} POINTS=${POINTS:-100}

# The same 100 000 requests for every run.
docker compose up -d
docker compose exec -T bench sh -c '[ -f /results/urls.txt ] && [ $(wc -l < /results/urls.txt) -ge 100000 ] || targets -n 100000 > /results/urls.txt'

# mark: append the current unix time to results/DIR/events; EVENT commands call it right after
# the change, so cmd/report knows exactly when it happened.
mark() { date +%s | docker compose exec -T bench sh -c "cat >> /results/$dir/events"; }

# measure DIR SECONDS [EVENT]
# New lb and cache containers (empty disks), 60 s warm-up (not kept), then SECONDS measured at
# 300 requests/s and saved in results/DIR. EVENT (shell commands) starts 60 s into the measured part.
measure() {
  dir=$1 seconds=$2 event=$3
  echo "$dir: CACHES=$CACHES CACHE_KB=$CACHE_KB ADMIT=$ADMIT HASH=$HASH LOAD=$LOAD POINTS=$POINTS"
  docker compose rm -fs lb-hanoi cache-hanoi 2> /dev/null # removed, so names start again at cache-hanoi-1
  docker compose up -d --scale cache-hanoi="$CACHES" lb-hanoi cache-hanoi 2> /dev/null
  sleep 5 # let lb see the servers

  docker compose exec -T -e K6_WEB_DASHBOARD=false bench \
    k6 run -q -e RATE=300 -e DURATION=60s -e OFFSET=0 /k6/avatars.js > /dev/null

  if [ -n "$event" ]; then (sleep 60; eval "$event") & fi
  out=/results/$dir
  docker compose exec -T -e K6_WEB_DASHBOARD_EXPORT="$out/report.html" bench sh -c "mkdir -p $out && \
    k6 run -q -e RATE=300 -e DURATION=${seconds}s -e OFFSET=18000 --system-tags=status \
      --summary-trend-stats=avg,min,med,max,p\(90\),p\(95\),p\(99\) \
      --summary-export=$out/summary.json --out json=$out/run.json.gz /k6/avatars.js > /dev/null"
  wait
}

# at N: line N of the events file of the current run.
at() { docker compose exec -T bench sed -n ${1}p /results/$dir/events; }

# result FLAGS: the numbers of the current run (cmd/report).
result() { docker compose exec -T bench report "$@" /results/$dir/run.json.gz; }

# save: add a line to the summary.txt of the experiment.
save() { docker compose exec -T bench sh -c "cat >> /results/${dir%%/*}/summary.txt"; }
