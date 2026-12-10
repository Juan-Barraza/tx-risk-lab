import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

const serverErrors = new Rate('server_errors');
const rateLimitedCount = new Counter('rate_limited_requests');
const idempotentStormOK = new Counter('idempotency_storm_handled');

export const options = {
    scenarios: {
        normal_traffic: {
            executor: 'constant-vus',
            vus: 10,
            duration: '20s',
            exec: 'normalTraffic',
            tags: { scenario: 'normal' },
        },
        idempotency_storm: {
            executor: 'per-vu-iterations',
            vus: 10,
            iterations: 3,
            startTime: '2s',
            exec: 'idempotencyStorm',
            tags: { scenario: 'idempotency' },
        },
        rate_limit_burst: {
            executor: 'shared-iterations',
            vus: 5,
            iterations: 80,
            maxDuration: '20s',
            startTime: '3s',
            exec: 'rateLimitBurst',
            tags: { scenario: 'burst' },
        },
    },
    thresholds: {
        'server_errors': ['rate==0'],
        'http_req_failed{scenario:normal}': ['rate<0.01'],
        'http_req_duration{scenario:normal}': ['p(95)<200', 'p(99)<500'],
        'rate_limited_requests': ['count>0'],
    },
};

function postEvaluate(tenantID, idemKey, payload, tag) {
    const res = http.post(
        `${BASE_URL}/api/v1/decisions/evaluate`,
        JSON.stringify(payload),
        {
            headers: {
                'Content-Type': 'application/json',
                'Idempotency-Key': idemKey,
                'X-Tenant-ID': tenantID,
            },
            tags: { scenario: tag },
        }
    );
    serverErrors.add(res.status >= 500);
    return res;
}

export function normalTraffic(data) {
    const tenantID = `tenant-load-${__VU}`;
    const eventID = `evt-norm-${data.runID}-${__VU}-${__ITER}`;
    const idemKey = `idem-norm-${data.runID}-${__VU}-${__ITER}`;

    const res = postEvaluate(
        tenantID,
        idemKey,
        {
            event_id: eventID,
            tenant_id: tenantID,
            account_id: `acc-${__VU}-${__ITER % 5}`,
            amount: 120.5,
            device_id: `dev-${__VU}`,
        },
        'normal'
    );

    check(res, {
        'normal: status is 200': (r) => r.status === 200,
        'normal: has X-Request-ID': (r) => Boolean(r.headers['X-Request-Id']),
        'normal: has rate limit headers': (r) => Boolean(r.headers['X-Ratelimit-Limit']),
    });

    sleep(0.5);
}

export function idempotencyStorm(data) {
    const tenantID = 'tenant-idem-storm';
    const sharedKey = `idem-storm-${data.runID}-${__ITER}`;
    const sharedEvent = `evt-storm-${data.runID}-${__ITER}`;

    const res = postEvaluate(
        tenantID,
        sharedKey,
        {
            event_id: sharedEvent,
            tenant_id: tenantID,
            account_id: 'acc-storm-1',
            amount: 500.0,
            device_id: 'dev-storm',
        },
        'idempotency'
    );

    const ok = check(res, {
        'storm: status is 200 or 409 (no 5xx)': (r) => r.status === 200 || r.status === 409,
    });
    if (ok) {
        idempotentStormOK.add(1);
    }
}

export function rateLimitBurst(data) {
    const tenantID = 'tenant-burst';
    const eventID = `evt-burst-${data.runID}-${__VU}-${__ITER}`;
    const idemKey = `idem-burst-${data.runID}-${__VU}-${__ITER}`;

    const res = postEvaluate(
        tenantID,
        idemKey,
        {
            event_id: eventID,
            tenant_id: tenantID,
            account_id: 'acc-burst-1',
            amount: 10.0,
            device_id: 'dev-burst',
        },
        'burst'
    );

    if (res.status === 429) {
        rateLimitedCount.add(1);
        check(res, {
            'burst: 429 includes Retry-After': (r) => Boolean(r.headers['Retry-After']),
        });
    } else {
        check(res, {
            'burst: allowed request is 200': (r) => r.status === 200,
        });
    }
}

export function setup() {
    return { runID: `${Date.now()}` };
}