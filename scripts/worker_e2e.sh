#!/usr/bin/env bash
# end-to-end: hub + worker + real kopia filesystem repo; usage: worker_e2e.sh <bin-dir> <scratch-dir>
# takes up to ~2 minutes because it waits for a cron minute boundary.
set -u
BIN=$(realpath $1); T=$(realpath $2); H=http://127.0.0.1:8097
export HOME=$T/home KOPIA_CHECK_FOR_UPDATES=false # keep the user's kopia config and cache untouched
mkdir -p $HOME $T/src $T/m1 $T/m2 $T/man && echo hello > $T/src/a.txt && mkdir $T/src/sub && head -c 40M /dev/urandom > $T/src/sub/big.bin && echo manual > $T/man/m.txt && echo one > $T/m1/a.txt && echo two > $T/m2/b.txt && echo skip > $T/m2/c.tmp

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

mkdir -p $T/restore
ALLOW_COMMANDS=true RESTORE_DIR=$T/restore HUB_URL=$H TOKEN=$(jq -r .token <<<$I) STATE_DIR=$T/state $BIN/worker >$T/worker.log 2>&1 & WORKER=$!
code() { curl -s -o /dev/null -w "%{http_code}" "$@"; }
allruns() { curl -s "$H/api/collections/runs/records?expand=plan&sort=-created&perPage=200" -H "Authorization: $SU"; }
# finished runs only, leaving out the abandoned run made by hand below
runs() { allruns | jq --arg stuck "${STUCK:-}" '.items |= map(select((.status == "success" or .status == "failed") and .id != $stuck))'; }
for i in $(seq 130); do [ "$(runs | jq '[.items[].expand.plan.name] | unique | length')" = 3 ] && break; sleep 1; done

fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got '$2' want '$3'"; fail=1; fi; }

# while the worker is still up: run steps, snapshot now and browsing, all over its event stream
good=$(runs | jq -c '[.items[] | select(.expand.plan.name=="good")][0]')
check "run has a path step" "$(jq -r '[.steps[].kind] | join(",")' <<<$good)" path
check "multi run has all steps" "$(runs | jq -r '[.items[] | select(.expand.plan.name=="multi")][0] | [.steps[].kind] | join(",")')" before,path,path,after
manual=$(post plans "{\"name\":\"manual\",\"instances\":[\"$(jq -r .id <<<$I)\"],\"repository\":\"$R\",\"paths\":[\"$T/man\"],\"schedule\":\"0 0 1 1 *\"}" | jq -r .id)
now=$(curl -s -X POST $H/api/nuggets/plans/$manual/snapshot -H "Authorization: $SU")
check "snapshot now reaches the worker" "$(jq -c .started <<<$now)" '["e2e"]'
check "snapshot now shows as pending or running" "$(allruns | jq -r '[.items[] | select(.expand.plan.name=="manual")][0].status | test("pending|running|success")')" true
for i in $(seq 60); do [ "$(runs | jq -r '[.items[] | select(.expand.plan.name=="manual")][0].status')" = success ] && break; sleep 0.5; done
check "snapshot now made a run" "$(runs | jq -r '[.items[] | select(.expand.plan.name=="manual")][0].status')" success
check "snapshot now needs a superuser" "$(code -X POST $H/api/nuggets/plans/$manual/snapshot)" 401

RUN=$(jq -r .id <<<$good); SID=$(jq -r .snapshotId <<<$good)
files() { curl -s "$H/api/nuggets/runs/$RUN/files?snapshot=$SID&path=${1:-}" -H "Authorization: $SU"; }
check "lists snapshot root" "$(files | jq -r '[.entries[].name] | sort | join(",")')" a.txt,sub
FT=$(curl -s -X POST $H/api/files/token -H "Authorization: $SU" | jq -r .token)
check "downloads a file" "$(curl -s "$H/api/nuggets/runs/$RUN/download?snapshot=$SID&path=a.txt&token=$FT")" hello
curl -s -o $T/dl.zip "$H/api/nuggets/runs/$RUN/download?snapshot=$SID&type=dir&token=$FT"
check "downloads a folder as zip" "$(unzip -p $T/dl.zip a.txt 2>&1)" hello
check "download needs a token" "$(code "$H/api/nuggets/runs/$RUN/download?snapshot=$SID&path=a.txt")" 401
check "rejects another run's snapshot" "$(code "$H/api/nuggets/runs/$RUN/files?snapshot=ffffffffffffffffffffffffffffffff" -H "Authorization: $SU")" 400
check "rejects .. in path" "$(code "$H/api/nuggets/runs/$RUN/files?snapshot=$SID&path=a/../b" -H "Authorization: $SU")" 400
check "rejects flag-like snapshot" "$(code "$H/api/nuggets/runs/$RUN/files?snapshot=--help" -H "Authorization: $SU")" 400
check "listing needs a superuser" "$(code "$H/api/nuggets/runs/$RUN/files?snapshot=$SID")" 401
check "lists a subfolder" "$(files sub | jq -r '[.entries[].name] | join(",")')" big.bin
curl -s -o $T/big.dl "$H/api/nuggets/runs/$RUN/download?snapshot=$SID&path=sub/big.bin&token=$FT"
check "downloads a 40 MB file intact" "$(cmp -s $T/src/sub/big.bin $T/big.dl && echo same)" same
check "path step counts changed files" "$(jq -r '.steps[0].changedFiles' <<<$good)" 2
IID=$(jq -r .id <<<$I)
check "snapshots as nuggets@<instance>" "$(kopia --config-file=$T/admin.config snapshot list --all --json | jq -r --arg id "$SID" '.[] | select(.id==$id) | .source.userName + "@" + .source.host')" "nuggets@$IID"
restore() { curl -s -X POST "$H/api/nuggets/runs/$RUN/restore?snapshot=$SID&path=$1" -H "Authorization: $SU"; }
target=$(restore a.txt | jq -r .target)
check "restores a file to RESTORE_DIR" "$(case $target in $T/restore/*) cat $target;; esac)" hello
target=$(restore sub | jq -r .target)
check "restores a folder to RESTORE_DIR" "$(cmp -s $T/src/sub/big.bin $target/big.bin && echo same)" same
check "restore needs a superuser" "$(code -X POST "$H/api/nuggets/runs/$RUN/restore?snapshot=$SID&path=a.txt")" 401
check "health check starts on the instance" "$(curl -s -X POST $H/api/nuggets/repositories/$R/health -H "Authorization: $SU" | jq -r .instance)" e2e
repo() { curl -s $H/api/collections/repositories/records/$R -H "Authorization: $SU"; }
for i in $(seq 120); do [ "$(repo | jq -r .healthAt)" != "" ] && break; sleep 0.5; done
check "health check ran clean" "$(repo | jq -r '.healthError')" ""
check "health check measured storage" "$(repo | jq -r '.storedSize > 0')" true
# the admin client that created the repository owns maintenance and keeps it on schedule: left alone
check "maintenance owner left alone" "$(repo | jq -r .maintenanceOwner)" "$(kopia --config-file=$T/admin.config maintenance info --json | jq -r .owner)"
check "health results don't bump the repository" "$(repo | jq -r '.updated == .created')" true
sched=$(curl -s $H/api/nuggets/schedule -H "Authorization: $SU")
check "schedule has a next run" "$(jq -r --arg p "$(jq -r .plan <<<$good)" '.[$p].next != ""' <<<$sched)" true
check "running plans aren't overdue" "$(jq -r --arg p "$(jq -r .plan <<<$good)" '.[$p].overdue | length' <<<$sched)" 0
# a worker that restarts mid-run can't finish it: its next start fails the run
TOK1=$(jq -r .token <<<$I)
STUCK=$(curl -s -X POST $H/api/worker/runs -H "Authorization: Bearer $TOK1" -H 'Content-Type: application/json' -d "{\"plan\":\"$(jq -r .plan <<<$good)\",\"status\":\"running\",\"startedAt\":\"2026-11-26 10:00:00Z\"}" | jq -r .id)
check "a running run has no finish yet" "$(curl -s $H/api/collections/runs/records/$STUCK -H "Authorization: $SU" | jq -r '.status + "|" + .finishedAt')" "running|"
check "snapshot now waits for a running run" "$(curl -s -X POST $H/api/nuggets/plans/$(jq -r .plan <<<$good)/snapshot -H "Authorization: $SU" | jq -c "[.started, .busy]")" '[[],["e2e"]]'
# regenerating the token must cut the worker's open stream, which carries repository tokens
TOK2=$(curl -s -X PATCH $H/api/collections/instances/records/$(jq -r .id <<<$I) -H "Authorization: $SU" -H 'Content-Type: application/json' -d '{"token:autogenerate":""}' | jq -r .token)
for i in $(seq 30); do grep -q "hub event stream:.* 401" $T/worker.log && break; sleep 0.1; done
check "new token cuts the old stream" "$(grep -q 'hub event stream:.* 401' $T/worker.log && echo cut)" cut
HUB_URL=$H TOKEN=$TOK2 STATE_DIR=$T/state2 $BIN/worker >$T/worker2.log 2>&1 & W2=$!
for i in $(seq 50); do [ "$(curl -s $H/api/collections/runs/records/$STUCK -H "Authorization: $SU" | jq -r .status)" = failed ] && break; sleep 0.1; done
check "restarted worker fails its abandoned run" "$(curl -s $H/api/collections/runs/records/$STUCK -H "Authorization: $SU" | jq -r .error)" "the worker restarted before this run finished"
kill $W2; wait $W2 2>/dev/null
kill -INT $WORKER; wait $WORKER; WEXIT=$?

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
