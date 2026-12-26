#!/bin/sh
set -eu

context=${KUBECTL_CONTEXT:-stream-check}
pod=${REDIS_POD:-redis-master-0}

kubectl --context "$context" -n stream exec -i "$pod" -- sh -s <<'REMOTE'
set -eu

prefix="stream-eviction-check-$(date +%s)-$$:"
auth="REDISCLI_AUTH=$REDIS_PASSWORD"
before=$(env "$auth" redis-cli INFO stats | sed -n 's/^evicted_keys:\([0-9][0-9]*\).*/\1/p')
before=${before:-0}

cleanup() {
    keys=$(env "$auth" redis-cli --scan --pattern "${prefix}*")
    for key in $keys; do
        env "$auth" redis-cli DEL "$key" >/dev/null
    done
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

i=1
while [ "$i" -le 96 ]; do
    head -c 1048576 /dev/zero | env "$auth" redis-cli -x SET "${prefix}${i}" >/dev/null
    env "$auth" redis-cli EXPIRE "${prefix}${i}" 600 >/dev/null
    i=$((i + 1))
done

after=$(env "$auth" redis-cli INFO stats | sed -n 's/^evicted_keys:\([0-9][0-9]*\).*/\1/p')
after=${after:-0}
window_exists=$(env "$auth" redis-cli EXISTS stream:analysis:window)
echo "evicted_keys before=$before after=$after"
echo "analysis_window_exists=$window_exists"

if [ "$after" -le "$before" ]; then
    echo "Redis did not evict any temporary TTL keys" >&2
    exit 1
fi
if [ "$window_exists" -ne 1 ]; then
    echo "The shared analysis window is missing" >&2
    exit 1
fi
REMOTE
