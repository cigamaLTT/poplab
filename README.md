# PoPLab

A content delivery network (CDN) with many points of presence (PoPs), emulated on one machine with Docker.

The software is real: Go servers, disk caches, a DNS server, and BGP routers running [FRRouting](https://frrouting.org).
Only geography is emulated: `tc netem` delays packets according to the distance between cities.
A test shop, `shoppie.pie`, has its origin server in Ashburn (US) and is served from PoPs around the world.

Course project, School of Information and Communications Technology, Hanoi University of Science and Technology.

## How it works

```
                 DNS server: which PoP?
                   |
user --> ISP router (BGP) --> PoP router --> load balancer --> cache server --> origin
         its own AS           AS 65000       hash ring         LRU on disk      Ashburn, US
```

- **Two ways to reach a PoP.** *Anycast*: every PoP announces the same address `10.255.0.1` over BGP and the ISPs' routers choose.
  *DNS*: a server answers with the nearest healthy PoP, and in `load` mode also the next one while that PoP is busy.
- **Inside a PoP.** A load balancer sends each URL to one cache server with consistent hashing, limits the requests
  per server so that one hot URL cannot overload it, and skips servers that died.
- **Cache server.** Files are kept on disk with a size limit, LRU, a TTL, and storing on the 1st or 2nd request.
  The cache survives a restart.
- **Failures.** Routers notice a dead PoP with BFD or the BGP hold time, the DNS server with a health check every second.
- **Delay.** `RTT = 2 x km / 200 x 1.5`, plus 5 ms for the user's last mile.

Every answer says where it came from: `X-Pop`, `X-Cache-Server`, and `X-Cache` (`HIT`, `MISS` or `BYPASS`).

## Run

Needs Linux, Docker with Compose, Go 1.27 and `make`. All commands run in `poplab/`.

```sh
cd poplab
mkdir -p results
go run ./cmd/targets > results/urls.txt   # the list of requests used by every load test
```

### Live demo: 3 PoPs

```sh
make demo-up      # Hanoi, Hong Kong, Ashburn
make demo-load    # fill the caches, then keep sending requests in the background
```

| Open | What |
|---|---|
| http://10.14.1.3:5800 | Firefox of a user in Hanoi |
| http://10.14.1.3:5665 | charts of the users who go through DNS |
| http://10.14.1.3:5666 | charts of the users who go through anycast |

Then break something and reload the page in that Firefox:

| Command | What happens | Undo |
|---|---|---|
| `docker kill world-cache-hanoi-2` | another cache server answers | `docker start world-cache-hanoi-2` |
| `make crowd-dns` | Hanoi is overloaded, DNS sends some users to Hong Kong | Ctrl+C |
| `make crowd-any` | Hanoi is overloaded, anycast keeps sending everyone there | Ctrl+C |
| `make unplug` | the Hanoi PoP loses its cable, users move to Hong Kong | `make plug` |

`make dns-log` shows the DNS answers live. `make demo-down` stops everything.

### Full lab: 12 PoPs, 70 containers

```sh
make world-up     # cities and cables are in world.txt
make hit          # the same picture twice: MISS, then HIT
make dns          # the PoP that DNS gives to Hanoi and to Seoul
make bgp          # the routes that Hanoi's ISP knows
make world-down
```

The two labs use the same names and addresses: stop one before starting the other. `make help` lists every scenario.

### One PoP

```sh
make up           # 4 cache servers in Hanoi
make add-ring     # add and remove a server under load, consistent hashing
make add-mod      # the same with hash mod n
make down
```

Charts while it runs: http://localhost:5665

## Experiments

Each script in `poplab/experiments/` changes one parameter, repeats the run and writes to `results/`.
Some take hours.

| Parameter | Values | Script |
|---|---|---|
| Points per server on the hash ring | 1, 10, 100, 1000 | `points.sh` |
| Adding a server: ring or hash mod n | 4, 8, 16 servers | `addserver.sh` |
| Choosing the PoP | anycast, nearest by DNS, DNS with load | `select.sh` |
| DNS TTL | 5, 20, 30, 60, 300 s | `ttl.sh` |
| BGP timers | hold time, BFD, MRAI | `bgptimers.sh`, `flaky.sh`, `busy.sh` |
| Store on which request | 1st, 2nd | `admit.sh` |
| Limit of requests per server | off, 1.25, 2 times the average | `hotload.sh` |

Everything shares one machine and delays are emulated, so results compare settings with each other;
they do not predict the speed of a real CDN.

## Files

```
poplab/
  cmd/origin       the shop's own server
  cmd/edge         one cache server
  cmd/lb           load balancer of a PoP
  cmd/dns          DNS server of the CDN
  cmd/gencompose   world.txt -> Docker Compose file
  cmd/targets      list of requests (Zipf distribution)
  cmd/report, cmd/worldreport, cmd/placement   numbers from the results
  ring/            consistent hashing
  cache/           disk cache
  world/           cities, distances, addresses
  netem/           delays and router configuration
  k6/              load tests
  experiments/     measurement scripts
  site/            static shop pages
docs/              proposal and results (in Vietnamese)
```

Tests: `go test ./...` in `poplab/`, after `results/urls.txt` was made.

## Credits

Shop pages: [ecommerce-template](https://github.com/nitishrajuprety/ecommerce-template) (MIT, see `poplab/site/LICENSE.md`).
Load limit: Mirrokni et al., *Consistent Hashing with Bounded Loads*, 2018.
Inspired by [cdn-up-and-running](https://github.com/leandromoreira/cdn-up-and-running).
