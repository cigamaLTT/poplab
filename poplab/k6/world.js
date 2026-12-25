// One user group of the multi-PoP lab (world.yml). Same list of URLs as avatars.js, but every
// request is a new user: it opens its own connection to the PoP that shoppie.pie resolves to.
// k6 keeps DNS answers for TTL seconds, like the users' resolver.
//
// FIRST uses only the first requests of the list, HOST sends them to this address without asking DNS.
//
//   k6 run -e RATE=40 -e DURATION=120s -e OFFSET=0 -e TTL=30 --out json=/results/x.json.gz /k6/world.js
import http from 'k6/http';
import exec from 'k6/execution';
import { Rate, Trend } from 'k6/metrics';
import { SharedArray } from 'k6/data';

const urls = new SharedArray('urls', () => open('/results/urls.txt').split('\n').filter((line) => line !== '').slice(0, Number(__ENV.FIRST || 100000)));
const offset = Number(__ENV.OFFSET || 0);

const cacheHit = new Rate('cache_hit');
// One sample per request for cmd/worldreport: time the user waited (DNS, connecting, answer), with the PoP, status and HIT/MISS as tags.
const request = new Trend('request', true);

export const options = {
  dns: { ttl: `${__ENV.TTL || 30}s`, select: 'random', policy: 'onlyIPv4' },
  hosts: __ENV.HOST ? { 'shoppie.pie': __ENV.HOST } : {},
  noConnectionReuse: true,
  scenarios: {
    avatars: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RATE || 40),
      timeUnit: '1s',
      duration: __ENV.DURATION || '60s',
      preAllocatedVUs: 100,
      maxVUs: 2000,
    },
  },
};

export default function () {
  const url = urls[(offset + exec.scenario.iterationInTest) % urls.length];
  // A dead PoP that nobody has noticed yet does not answer at all: give up after 5 s.
  const start = Date.now();
  const res = http.get(url, { timeout: '5s' });
  // k6's own res.timings.duration leaves out DNS and connecting, and is 0 for a failed request.
  const waited = Date.now() - start;
  const tags = { pop: res.headers['X-Pop'] || 'none', server: res.headers['X-Cache-Server'] || 'none' };
  cacheHit.add(res.headers['X-Cache'] === 'HIT', tags);
  request.add(waited, { pop: tags.pop, status: String(res.status), cache: res.headers['X-Cache'] || 'none' });
}
