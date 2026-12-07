#!/usr/bin/env python3
"""Exit nonzero for dependency loss or growing server errors; no secrets in output."""
import json, os, sys, urllib.request, urllib.parse
base = os.environ.get('GATEWAY_URL', 'https://localhost').rstrip('/')
parsed = urllib.parse.urlsplit(base)
if parsed.scheme != 'https' and not (parsed.scheme == 'http' and parsed.hostname in ('localhost', '127.0.0.1', '::1')):
    sys.exit('Verified HTTPS is required outside loopback')
try:
    with urllib.request.urlopen(base + '/readyz', timeout=10) as response:
        assert response.status == 200
    token = os.environ.get('ADMIN_ACCESS_TOKEN')
    if token:
        request = urllib.request.Request(base + '/api/v1/admin/metrics', headers={'Authorization': 'Bearer ' + token})
        with urllib.request.urlopen(request, timeout=10) as response: metrics = json.load(response)
        previous = int(os.environ.get('PREVIOUS_SERVER_ERRORS', '0'))
        if metrics['serverErrors'] > previous: sys.exit('ALERT: server-error counter increased; inspect redacted request logs')
        print(json.dumps(metrics))
    print('Readiness check passed')
except Exception:
    sys.exit('ALERT: gateway readiness/metrics unavailable')
