// Sends the URLs of /results/urls.txt (made by cmd/targets) in order, at a fixed rate,
// and records for each answer whether it came from the cache.
//
//   k6 run -e RATE=300 -e DURATION=120s -e OFFSET=0 --system-tags=status --out json=/results/run.json.gz /k6/avatars.js
//
// OFFSET skips the first URLs of the list, so a measured run can continue where a warm-up run stopped.
//
// RATE requests are started every second even when the PoP gets slow (constant-arrival-rate),
// so a slow moment shows up as higher latency instead of fewer requests.
import http from 'k6/http';
import exec from 'k6/execution';
import { Rate } from 'k6/metrics';
import { SharedArray } from 'k6/data';

// One copy of the list for all virtual users (a plain array is copied into every VU).
const urls = new SharedArray('urls', () => open('/results/urls.txt').split('\n').filter((line) => line !== ''));
const offset = Number(__ENV.OFFSET || 0);

// Share of answers with X-Cache: HIT. Every answer is one 0/1 sample with a timestamp.
const cacheHit = new Rate('cache_hit');

export const options = {
  scenarios: {
    avatars: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RATE || 500), // requests per second
      timeUnit: '1s',
      duration: __ENV.DURATION || '60s',
      preAllocatedVUs: 200, // virtual users ready to send; a request waiting for the origin keeps one busy
      maxVUs: 2000,
    },
  },
};

export default function () {
  // The n-th request of the test always uses the (offset + n)-th URL of the list.
  const url = urls[(offset + exec.scenario.iterationInTest) % urls.length];
  const res = http.get(url);
  cacheHit.add(res.headers['X-Cache'] === 'HIT', { server: res.headers['X-Cache-Server'] });
}
