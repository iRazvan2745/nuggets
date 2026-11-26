#!/usr/bin/env bash
# end-to-end: hub + worker + real kopia filesystem repo; usage: worker_e2e.sh <bin-dir> <scratch-dir>
# takes up to ~2 minutes because it waits for a cron minute boundary.
set -u
BIN=$(realpath $1); T=$(realpath $2); H=http://127.0.0.1:8097
export HOME=$T/home KOPIA_CHECK_FOR_UPDATES=false # keep the user's kopia config and cache untouched
mkdir -p $HOME $T/src $T/m1 $T/m2 && echo hello > $T/src/a.txt && echo one > $T/m1/a.txt && echo two > $T/m2/b.txt && echo skip > $T/m2/c.tmp

kopia --config-file=$T/admin.config repository create filesystem --path=$T/repo --password=e2epass123 >/dev/null 2>&1 || { echo "repo create failed"; exit 1; }
TOK=$(kopia --config-file=$T/admin.config repository status -t -s 2>/dev/null | grep 'from-config --token' | awk '{print $NF}')

$BIN/nuggets migrate --dir $T/pb >/dev/null
$BIN/nuggets superuser upsert admin@test.local adminpass123 --dir $T/pb >/dev/null
$BIN/nuggets serve --dir $T/pb --http 127.0.0.1:8097 >$T/serve.log 2>&1 & HUB=$!
trap 'kill $HUB 2>/dev/null; kill $WORKER 2>/dev/null' EXIT
for i in $(seq 50); do curl -sf $H/api/health >/dev/null && break; sleep 0.1; done

SU=$(curl -s -X POST $H/api/collections/_superusers/auth-with-password -H 'Content-Type: application/json' -d '{"identity":"admin@test.local","password":"adminpass123"}' | jq -r .token)
post() { curl -s -X POST $H/api/collections/$1/records -H "Authorization: $SU" -H 'Content-Type: application/json' -d "$2"; }
I=$(post instances '{"name":"e2e"}')
R=$(post repositories "$(jq -n --arg t "$TOK" '{name:"fs",connectToken:$t}')" | jq -r .id)
post plans "{\"name\":\"good\",\"instances\":[\"$(jq -r .id <<<$I)\"],\"repository\":\"$R\",\"paths\":[\"$T/src\"],\"schedule\":\"* * * * *\",\"keepLatest\":3}" >/dev/null
post plans "{\"name\":\"bad\",\"instances\":[\"$(jq -r .id <<<$I)\"],\"repository\":\"$R\",\"paths\":[\"$T/missing\"],\"schedule\":\"* * * * *\"}" >/dev/null

# multi: two paths, ignore + compression policy, and commands around the run
post plans "$(jq -n --arg i "$(jq -r .id <<<$I)" --arg r "$R" --arg t "$T" '{name:"multi",instances:[$i],repository:$r,paths:["\($t)/m1","\($t)/m2"],schedule:"* * * * *",ignore:["*.tmp"],compression:"zstd",beforeCommand:"touch \($t)/before.ok",afterCommand:"touch \($t)/after.ok"}')" >/dev/null

ALLOW_COMMANDS=true HUB_URL=$H TOKEN=$(jq -r .token <<<$I) STATE_DIR=$T/state $BIN/worker >$T/worker.log 2>&1 & WORKER=$!
runs() { curl -s "$H/api/collections/runs/records?expand=plan&sort=created" -H "Authorization: $SU"; }
for i in $(seq 130); do [ "$(runs | jq '[.items[].expand.plan.name] | unique | length')" = 3 ] && break; sleep 1; done
kill -INT $WORKER; wait $WORKER; WEXIT=$?

fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got '$2' want '$3'"; fail=1; fi; }
good=$(runs | jq -c '[.items[] | select(.expand.plan.name=="good")][0]')
bad=$(runs | jq -c '[.items[] | select(.expand.plan.name=="bad")][0]')
check "good plan run succeeded" "$(jq -r .status <<<$good)" success
SID=$(jq -r .snapshotId <<<$good)
check "snapshot exists in repo" "$(kopia --config-file=$T/admin.config snapshot list --all --json | jq --arg id "$SID" 'map(.id) | index($id) != null')" true
check "bad plan run failed" "$(jq -r .status <<<$bad)" failed
check "bad plan run has error" "$(jq -r '.error | test("missing")' <<<$bad)" true
check "policy keepLatest applied" "$(kopia --config-file=$T/state/$R.config policy show $T/src --json | jq .retention.keepLatest)" 3
multi=$(runs | jq -c '[.items[] | select(.expand.plan.name=="multi")][0]')
check "multi run succeeded" "$(jq -r .status <<<$multi)" success
check "multi has one snapshot per path" "$(jq -r '.snapshotId | split(" ") | length' <<<$multi)" 2
check "multi snapshots exist in repo" "$(kopia --config-file=$T/admin.config snapshot list --all --json | jq --argjson ids "$(jq '.snapshotId | split(" ")' <<<$multi)" '[.[].id] as $all | $ids | all(. as $i | $all | index($i) != null)')" true
check "multi file count summed, ignore applied" "$(jq -r .fileCount <<<$multi)" 2
check "ignore policy set" "$(kopia --config-file=$T/state/$R.config policy show $T/m2 --json | jq -c .files.ignore)" '["*.tmp"]'
check "compression policy set" "$(kopia --config-file=$T/state/$R.config policy show $T/m1 --json | jq -r .compression.compressorName)" zstd
check "before command ran" "$([ -f $T/before.ok ] && echo yes)" yes
check "after command ran" "$([ -f $T/after.ok ] && echo yes)" yes
check "health check recorded" "$(curl -s $H/api/collections/instances/records/$(jq -r .id <<<$I) -H "Authorization: $SU" | jq -r '.lastHealthCheckAt != ""')" true
check "state dir is private" "$(stat -c %a $T/state)" 700
check "worker exits cleanly on SIGINT" "$WEXIT" 0
[ $fail = 0 ] || { echo "--- worker.log"; cat $T/worker.log; }
exit $fail
