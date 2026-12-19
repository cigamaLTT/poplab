// One user group of the multi-PoP lab (world.yml). Same list of URLs as avatars.js, but every
// request is a new user: it opens its own connection to the PoP that shoppie.pie resolves to.
// k6 keeps DNS answers for TTL seconds, like the users' resolver.
//
//   k6 run -e RATE=40 -e DURATION=120s -e OFFSET=0 -e TTL=30 --out json=/results/x.json.gz /k6/world.js
import http from 'k6/http';
import exec from 'k6/execution';
import { Rate } from 'k6/metrics';
import { SharedArray } from 'k6/data';

const urls = new SharedArray('urls', () => open('/results/urls.txt').split('\n').filter((line) => line !== ''));
const offset = Number(__ENV.OFFSET || 0);

const cacheHit = new Rate('cache_hit');

export const options = {
  dns: { ttl: `${__ENV.TTL || 30}s`, select: 'random', policy: 'onlyIPv4' },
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
  const res = http.get(url, { timeout: '5s' });
  const tags = { pop: res.headers['X-Pop'] || 'none', server: res.headers['X-Cache-Server'] || 'none' };
  cacheHit.add(res.headers['X-Cache'] === 'HIT', tags);
}
