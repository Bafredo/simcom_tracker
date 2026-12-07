#!/usr/bin/env bash
# Local isolated HTTPS deployment smoke test. Requires a built admin_web/dist.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
[[ -f "$root/admin_web/dist/index.html" ]] || { echo 'Build admin_web first' >&2; exit 1; }
work=$(mktemp -d)
network="simcomtrack-smoke-$$"
backend=''
web=''
cleanup() {
  if [[ -n "$web" ]]; then docker rm -f "$web" >/dev/null; fi
  if [[ -n "$backend" ]]; then docker rm -f "$backend" >/dev/null; fi
  docker network rm "$network" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
docker build -t simcomtrack-local-smoke "$root/backend"
[[ $(docker image inspect --format '{{.Config.User}}' simcomtrack-local-smoke) != root ]]
docker network create "$network" >/dev/null
backend=$(docker run -d --network "$network" --network-alias backend -e USE_IN_MEMORY=true -e MQTT_PASSWORD="$(openssl rand -hex 32)" simcomtrack-local-smoke)
web=$(docker run -d --network "$network" -p 127.0.0.1::443 -e APP_DOMAIN=localhost -v "$root/deployments/Caddyfile:/etc/caddy/Caddyfile:ro" -v "$root/admin_web/dist:/srv:ro" caddy:2-alpine)
port=$(docker port "$web" 443/tcp | sed 's/.*://')
for attempt in $(seq 1 30); do
  if docker cp "$web:/data/caddy/pki/authorities/local/root.crt" "$work/ca.crt" 2>/dev/null; then break; fi
  sleep 1
done
python3 - "$port" "$work/ca.crt" <<'PY'
import sys,ssl,time,urllib.request,urllib.error,re
base='https://localhost:'+sys.argv[1]
context=ssl.create_default_context(cafile=sys.argv[2])
def get(path):
    return urllib.request.urlopen(base+path,context=context,timeout=10)
for attempt in range(30):
    try:
        with get('/readyz') as response: assert response.status==200
        break
    except Exception:
        if attempt==29: raise
        time.sleep(1)
for path in ['/','/track','/track/','/healthz']:
    with get(path) as response:
        assert response.status==200
        assert response.headers['X-Content-Type-Options']=='nosniff'
        assert "object-src 'none'" in response.headers['Content-Security-Policy']
        body=response.read().decode()
        if path!='/healthz':
            asset=re.search(r'src="\./(assets/[^\"]+\.js)"',body).group(1)
            prefix='/track/' if path=='/track/' else '/'
            with get(prefix+asset) as script:
                assert 'javascript' in script.headers['Content-Type'], 'Subpath served HTML instead of JS'
for path in ['/api/v1/trackers','/track/api/v1/trackers']:
    try: get(path)
    except urllib.error.HTTPError as error: assert error.code==401
    else: raise AssertionError('Protected route accepted no session')
for path in ['/activate','/track/activate','/api/v1/auth/activate','/track/api/v1/auth/activate']:
    with get(path+'?token='+'a'*64) as response:
        assert response.status==200, path
        assert 'text/html' in response.headers['Content-Type'], path
        assert 'Activate account' in response.read().decode(), path
for path in ['/activate','/track/activate']:
    request=urllib.request.Request(base+path+'?token='+'a'*64,data=b'',method='POST',headers={'Origin':'null'})
    try: urllib.request.urlopen(request,context=context,timeout=10)
    except urllib.error.HTTPError as error: assert error.code==401, (path,error.code)
    else: raise AssertionError('Invalid activation token accepted')
print('Verified activation routing and confirmation, HTTPS, trusted local certificate, security headers, root/subpath assets, readiness and protected API routing')
PY
