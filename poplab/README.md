# PoPLab

An emulated content delivery network (CDN). Servers and software are real;
only network delay is simulated, with Linux `tc netem` inside each container.
Everything runs with Docker Compose on one machine.

## Containers

```
client (10.10.0.100) --> cdn (10.10.0.20) --> origin (10.10.0.10)
```

Users only know `shoppie.pie`, which points at the cdn. The cdn fetches files from
the origin and keeps the ones it is allowed to cache.

| Container | What it runs | City |
|---|---|---|
| `origin` | `cmd/origin`: serves the `site/` folder with `http.FileServer`; HTML is `Cache-Control: no-store`, other files `max-age=3600` | Ashburn, US |
| `cdn` | `cmd/cdn`: fetches files from the origin, keeps the cacheable ones in memory; `POST /admin/reset` empties the cache | Hanoi |
| `client` | Alpine with `curl` and `measure` | Hanoi |
| `browser` | Firefox (`jlesage/firefox`), shares the client's network, so it sees the same delay | Hanoi |

Names are fixed in `/etc/hosts` of every container (`extra_hosts` in `docker-compose.yml`):
`shoppie.pie` → cdn, `origin.shoppie.pie` → origin.

`X-Cache` in every cdn response: `HIT` (from memory), `MISS` (fetched and stored),
`BYPASS` (fetched, not allowed to be stored).

## Network delay

Every container starts with its own script in `netem/` (the `entrypoint` in
`docker-compose.yml`). The script removes the route to the internet, runs the
`tc` commands that delay the packets sent to each other host by half of their
round-trip time (same city 5 ms, Hanoi - Ashburn 205 ms), then starts the program.
After changing it: `docker compose up -d --build --force-recreate`.

## Run

```sh
docker compose up -d --build
docker compose exec client sh
```

Inside the client:

```sh
curl -sI http://shoppie.pie/css/style.css    # X-Cache: MISS
curl -sI http://shoppie.pie/css/style.css    # X-Cache: HIT
curl -sI http://shoppie.pie/                 # X-Cache: BYPASS
curl -X POST http://shoppie.pie/admin/reset  # empty the cache
curl -so /dev/null -w '%{time_total}\n' http://origin.shoppie.pie/css/style.css   # straight to the origin
```

Measure: each round empties the cache, then downloads every path straight from
the origin, through the cdn, and through the cdn again (new connection each time).
Prints the median of 10 rounds.

```sh
docker compose exec client measure
docker compose exec client measure -n 20 /images/image-2.jpg
```

Browser: open http://localhost:5800 on the host. In Firefox, open DevTools (F12),
Network tab, tick "Disable cache", then load `http://shoppie.pie` (with the cdn)
or `http://origin.shoppie.pie` (without).

Watch which requests reach the origin: `docker compose logs -f origin cdn`.
Stop everything: `docker compose down`.

## Files

```
cmd/origin/   origin server
cmd/cdn/      CDN node with an in-memory cache
cmd/measure/  timing tool run inside the client
netem/        one start script per container: network delay, then the program
site/         static website, from github.com/nitishrajuprety/ecommerce-template (MIT, see site/LICENSE.md)
```
