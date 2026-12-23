# Live demo scenarios: "make NAME" sets the lab up, starts k6 and makes the event happen by itself.
# make prints every docker command it runs. Watch the charts while it runs:
#   one PoP    http://localhost:5665
#   many PoPs  http://10.14.1.3:5665  (users in Hanoi)
# k6 keeps running while the page is open: Ctrl+C ends it.
#
#   AT  seconds before the event        T  length of the run in seconds

.NOTPARALLEL:
AT = 60
T = 180
DASH = true

help:
	@echo "one PoP:   normal add-ring add-mod kill-keep kill-new origin-down"
	@echo "           points-1 points-10 points-100 points-1000  admit-1 admit-2  load-0 load-1.25 load-2"
	@echo "many PoPs: world hot-anycast hot-nearest hot-load"
	@echo "           off-hold180 off-hold9 off-bfd off-dns5 off-dns30 off-dns300"
	@echo "           flaky-hold9 flaky-bfd lb-dead"
	@echo "other:     up world-up status log world-log down world-down"

# ---- one PoP: 4 cache servers, 300 requests/s ----

# New lb and cache servers with empty disks. docker-compose.yml reads HASH, LOAD, POINTS and ADMIT.
RESET = docker compose up -d --no-recreate origin bench browser && \
	docker compose rm -fs lb-hanoi cache-hanoi && docker compose up -d --scale cache-hanoi=4 lb-hanoi cache-hanoi && sleep 5
SCALE = docker compose up -d --no-recreate --scale cache-hanoi=
K6 = docker compose exec -e K6_WEB_DASHBOARD=$(DASH) bench k6 run -e RATE=300 -e DURATION=$(T)s

up:
	docker compose up -d --build

normal:
	$(RESET)
	$(K6) /k6/avatars.js

# One server is added at AT and removed at 2 x AT.
add-ring: export HASH = ring
add-mod: export HASH = mod
add-ring add-mod: export LOAD = 0
add-ring add-mod:
	$(RESET)
	(sleep $(AT); $(SCALE)5 cache-hanoi 2> /dev/null; echo "`date +%T` server 5 ADDED"; \
	 sleep $(AT); $(SCALE)4 cache-hanoi 2> /dev/null; echo "`date +%T` server 5 REMOVED") & \
	trap "kill $$! 2> /dev/null" EXIT; $(K6) /k6/avatars.js

# One server dies at AT and comes back at 2 x AT: the same container (disk kept) or a new one (empty disk).
kill-keep: BACK = docker start poplab-cache-hanoi-2
kill-new: BACK = docker rm -f poplab-cache-hanoi-2 && $(SCALE)4 cache-hanoi 2> /dev/null
kill-keep kill-new:
	$(RESET)
	(sleep $(AT); docker kill poplab-cache-hanoi-2; echo "`date +%T` server 2 KILLED"; \
	 sleep $(AT); $(BACK); echo "`date +%T` server 2 BACK") & \
	trap "kill $$! 2> /dev/null" EXIT; $(K6) /k6/avatars.js

# The origin dies at AT and comes back at 2 x AT.
origin-down:
	$(RESET)
	(sleep $(AT); docker kill poplab-origin-1; echo "`date +%T` origin KILLED"; \
	 sleep $(AT); docker start poplab-origin-1; echo "`date +%T` origin BACK") & \
	trap "kill $$! 2> /dev/null; docker start poplab-origin-1" EXIT; $(K6) /k6/avatars.js

# No event, one setting changed. At the end, report prints the hit ratio and the busiest server's share.
points-%: export POINTS = $*
points-%: export LOAD = 0
admit-%: export ADMIT = $*
load-%: export LOAD = $*
points-% admit-% load-%:
	$(RESET)
	-$(K6) --system-tags=status --out json=/results/demo.json.gz /k6/avatars.js
	docker compose exec bench report /results/demo.json.gz

# ---- many PoPs: users in Hanoi send 80 requests/s, one PoP takes 250 ----

export MODE = nearest
export TTL = 30
W = docker compose -f world.yml
# Start what died or has new settings, with a new Hanoi PoP; then wait for BGP and the health checks.
WRESET = $(W) up -d && $(W) up -d --force-recreate isp-hanoi pop-hanoi lb-hanoi cache-hanoi && \
	until docker exec world-isp-hanoi-1 ip route show 10.255.0.1 | grep 10.13.1.3; do sleep 1; done && sleep 10
WK6 = $(W) exec -e K6_WEB_DASHBOARD=$(DASH) user-hanoi k6 run -e RATE=80 -e DURATION=$(T)s -e TTL=$(TTL) /k6/world.js

world-up:
	go run ./cmd/gencompose > world.yml
	$(W) build origin
	$(W) up -d

world:
	$(WRESET)
	$(WK6)

# From AT to the end, Hanoi sends 400 requests/s instead of 80.
hot-%: export MODE = $*
hot-%:
	$(WRESET)
	(sleep $(AT); echo "`date +%T` Hanoi sends 5 times more"; \
	 $(W) exec -T user-hanoi k6 run -q -e RATE=320 -e DURATION=$$(($(T) - $(AT)))s -e TTL=$(TTL) -e OFFSET=50000 /k6/world.js > /dev/null 2>&1) & \
	trap "kill $$! 2> /dev/null" EXIT; $(WK6)

# The Hanoi PoP loses power at AT. Its router is silenced first: a killed program would say goodbye to the ISP.
off-hold180 off-hold9 off-bfd flaky-hold9 flaky-bfd lb-dead: export MODE = anycast
off-hold9 flaky-hold9: export KEEPALIVE = 3
off-hold9 flaky-hold9: export HOLD = 9
off-bfd flaky-bfd: export BFD = 1
off-hold180: T = 300
off-dns5: export TTL = 5
off-dns300: export TTL = 300
off-dns300: T = 360
off-hold180 off-hold9 off-bfd off-dns5 off-dns30 off-dns300:
	$(WRESET)
	(sleep $(AT); \
	 docker exec world-pop-hanoi-1 sh -c 'for d in $$(ls /sys/class/net | grep eth); do tc qdisc replace dev $$d root netem loss 100%; done'; \
	 docker kill world-pop-hanoi-1 world-lb-hanoi-1 world-cache-hanoi-1 world-cache-hanoi-2; echo "`date +%T` Hanoi PoP OFF") & \
	trap "kill $$! 2> /dev/null" EXIT; $(WK6)

# The cable between the Hanoi PoP and its ISP loses 30% of the packets from AT to 2 x AT.
flaky-hold9 flaky-bfd:
	$(WRESET)
	(sleep $(AT); for r in pop isp; do docker exec world-$$r-hanoi-1 sh -c 'tc qdisc add dev $$(ip -o -4 addr show to 10.13.1.0/24 | cut -d" " -f2) root netem loss 30%'; done; \
	 echo "`date +%T` cable loses 30%"; sleep $(AT); \
	 for r in pop isp; do docker exec world-$$r-hanoi-1 sh -c 'tc qdisc del dev $$(ip -o -4 addr show to 10.13.1.0/24 | cut -d" " -f2) root'; done; \
	 echo "`date +%T` cable OK") & \
	trap "kill $$! 2> /dev/null" EXIT; $(WK6)

# Only the lb program of the Hanoi PoP dies at AT, its router stays up.
lb-dead:
	$(WRESET)
	(sleep $(AT); docker kill world-lb-hanoi-1; echo "`date +%T` Hanoi lb KILLED") & \
	trap "kill $$! 2> /dev/null" EXIT; $(WK6)

# ---- other ----

status:
	docker compose ps
	$(W) ps --status exited

# lb: servers added and removed. dns: which PoP each user gets, PoPs up, down and busy.
log:
	docker compose logs -f lb-hanoi
world-log:
	$(W) logs -f dns

down:
	docker compose down
world-down:
	$(W) down
