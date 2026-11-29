# PoPLab

An emulated content delivery network (CDN). Servers and software are real;
only network delay is simulated, with Linux `tc netem` inside each container.
Everything runs with Docker Compose on one machine.

## Containers

```
client (10.10.0.100) --> cdn (10.10.0.20) --> origin (10.10.0.10)
```

| Container | What it runs | City |
|---|---|---|
| `origin` | `cmd/origin`: serves the `site/` folder with `http.FileServer` | Ashburn, US |
| `cdn` | `cmd/cdn`: fetches files from the origin once, then serves them from memory; `POST /reset` empties the cache | Hanoi |
| `client` | Alpine with `curl`, for manual testing | Hanoi |

Names are fixed in `/etc/hosts` of every container (`extra_hosts` in `docker-compose.yml`):
`shoppie.pie` → origin, `cdn.shoppie.pie` → cdn.

## Network delay

`netem` (`cmd/netem/main.go`) is the entrypoint of every container. It runs the
`tc` commands written out for that container, which delay the packets sent to
each other host by half of their round-trip time (same city 5 ms,
Hanoi - Ashburn 205 ms), then starts the real program.
After changing it: `docker compose up -d --build --force-recreate`.

## Run

```sh
docker compose up -d --build
docker compose exec client sh
```

Inside the client:

```sh
curl -sI http://cdn.shoppie.pie/css/style.css    # X-Cache: MISS
curl -sI http://cdn.shoppie.pie/css/style.css    # X-Cache: HIT
curl -X POST http://cdn.shoppie.pie/reset        # empty the cache
curl -so /dev/null -w '%{time_total}\n' http://shoppie.pie/css/style.css   # straight to the origin
```

Watch which requests reach the origin: `docker compose logs -f origin cdn`.
Stop everything: `docker compose down`.

## Files

```
cmd/origin/   origin server
cmd/cdn/      CDN node with an in-memory cache
cmd/netem/    container entrypoint: sets up the network delay, then runs the program
site/         static website, from github.com/nitishrajuprety/ecommerce-template (MIT, see site/LICENSE.md)
```
