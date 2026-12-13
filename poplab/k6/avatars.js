// Sends the URLs of /results/urls.txt (made by cmd/targets) in order, at a fixed rate,
// and records for each answer whether it came from the cache.
//
//   k6 run -e RATE=500 -e DURATION=60s --out json=/results/run.json /k6/avatars.js
//
// RATE requests are started every second even when the PoP gets slow (constant-arrival-rate),
// so a slow moment shows up as higher latency instead of fewer requests.
import http from 'k6/http';
import exec from 'k6/execution';
import { Rate } from 'k6/metrics';

const urls = open('/results/urls.txt').split('\n').filter((line) => line !== '');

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
  // The n-th request of the test always uses the n-th URL of the list.
  const url = urls[exec.scenario.iterationInTest % urls.length];
  const res = http.get(url);
  cacheHit.add(res.headers['X-Cache'] === 'HIT', { server: res.headers['X-Cache-Server'] });
}
