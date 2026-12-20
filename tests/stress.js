// 50 users for 30 seconds. Fails if the SLO is broken.
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  vus: 50,
  duration: '30s',
  thresholds: {
    http_req_duration: ['p(95)<300'],
    http_req_failed: ['rate<0.01'],
  },
};

export default function () {
  const res = http.get(`https://${__ENV.APP_HOST}/notices`);
  check(res, { 'status is 200': (r) => r.status === 200 });
}