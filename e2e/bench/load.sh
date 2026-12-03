#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Load test for the README: 10 sessions per client, each asking for the same page 200 times, one request at a time.
# Pages: the first 50 rows of alice_perf.big (10M rows, from the perf test) and the 5 rows of shop.customers.
# Peak RAM is the cgroup peak of the client's container after a fresh start; RAM at idle is read 10 s after that start.
# Start the clients with compose.yml first. Run as root on the bench host.
set -u
cd "$(dirname "$0")/.."
P=$(grep '^E2E_PASSWORD=' test.env | cut -d= -f2-)
N=10; REQ=${REQ:-200}
CLIENTS=${CLIENTS:-gavran phpmyadmin adminer}
PAGES=${PAGES:-big small}
d=$(mktemp -d); cd "$d"

port() { case $1 in gavran) echo 18110 ;; phpmyadmin) echo 18111 ;; adminer) echo 18112 ;; esac; }
cgroup() { echo "/sys/fs/cgroup$(podman inspect "bench-$1" --format '{{.State.CgroupPath}}')"; }
wait_up() { for _ in $(seq 1 90); do curl -s -o /dev/null "$1" && return 0; sleep 1; done; return 1; }
jar() { awk '!/^#/ || /^#HttpOnly_/ {if (NF >= 7) printf "%s=%s; ", $6, $7}' "$1"; }

# session i for a client: cookie header value in c$i, extra headers in h$i
login() {
  local c=$1 i=$2 p; p=$(port "$c"); : > h$i
  case $c in
    gavran)
      curl -s -c j$i -H 'Content-Type: application/json' --data "{\"user\":\"alice\",\"password\":\"$P\"}" "127.0.0.1:$p/api/login" -o l$i.json
      echo "X-CSRF-Token: $(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["csrf"])' l$i.json)" > h$i ;;
    phpmyadmin)
      curl -s -c j$i -b j$i "127.0.0.1:$p/" -o l$i.html
      curl -s -c j$i -b j$i -o /dev/null --data-urlencode "token=$(grep -o 'name="token" value="[^"]*"' l$i.html | head -1 | cut -d'"' -f4)" \
        --data-urlencode "set_session=$(grep -o 'name="set_session" value="[^"]*"' l$i.html | head -1 | cut -d'"' -f4)" \
        --data "pma_username=alice&server=1&route=/" --data-urlencode "pma_password=$P" "127.0.0.1:$p/index.php?route=/" ;;
    adminer)
      curl -s -c j$i -b j$i "127.0.0.1:$p/" -o l$i.html
      curl -s -c j$i -b j$i -o /dev/null --data-urlencode "token=$(grep -o "name='token' value='[^']*'" l$i.html | head -1 | cut -d"'" -f4)" \
        --data "auth%5Bdriver%5D=server&auth%5Bserver%5D=mysql84&auth%5Busername%5D=alice&auth%5Bdb%5D=" --data-urlencode "auth[password]=$P" "127.0.0.1:$p/" ;;
  esac
  jar j$i > c$i
}

url() { # client page -> the page's address
  local p; p=$(port "$1")
  case $1-$2 in
    gavran-big) echo "http://127.0.0.1:$p/api/databases/alice_perf/tables/big/rows/query" ;;
    gavran-small) echo "http://127.0.0.1:$p/api/databases/shop/tables/customers/rows/query" ;;
    phpmyadmin-big) echo "http://127.0.0.1:$p/index.php?route=/sql&db=alice_perf&table=big&pos=0&session_max_rows=50" ;;
    phpmyadmin-small) echo "http://127.0.0.1:$p/index.php?route=/sql&db=shop&table=customers&pos=0&session_max_rows=50" ;;
    adminer-big) echo "http://127.0.0.1:$p/?server=mysql84&username=alice&db=alice_perf&select=big&limit=50" ;;
    adminer-small) echo "http://127.0.0.1:$p/?server=mysql84&username=alice&db=shop&select=customers&limit=50" ;;
  esac
}

request() { # client session page -> runs ab; pages differ in length (tokens, timings), so lengths are not compared
  local c=$1 i=$2 pg=$3
  if [ "$c" = gavran ]; then
    echo '{"limit":50}' > body
    ab -l -n "$REQ" -c 1 -C "$(cat c$i)" -H "$(cat h$i)" -p body -T application/json "$(url "$c" "$pg")"
  else
    ab -l -n "$REQ" -c 1 -C "$(cat c$i)" "$(url "$c" "$pg")"
  fi
}

check() { # client page -> how many of the 50 rows one response holds
  local c=$1 pg=$2 f=check.out
  if [ "$c" = gavran ]; then curl -s -b "$(cat c1)" -H "$(cat h1)" -H 'Content-Type: application/json' --data '{"limit":50}' "$(url "$c" "$pg")" -o $f
  else curl -s -b "$(cat c1)" "$(url "$c" "$pg")" -o $f; fi
  # every row of the big table carries a 60 character pad; the small table's rows each have an e-mail address
  if [ "$pg" = big ]; then grep -o 'x\{40\}' $f | wc -l; else grep -o '[a-z]*@example.com' $f | sort -u | wc -l; fi
}

run() { # client page
  local c=$1 pg=$2 p; p=$(port "$c")
  podman restart "bench-$c" >/dev/null
  wait_up "http://127.0.0.1:$p/" || { echo "$c did not come back"; return; }
  sleep 10
  local idle; idle=$(cat "$(cgroup "$c")/memory.current")
  for i in $(seq 1 $N); do login "$c" "$i"; done
  local rows; rows=$(check "$c" "$pg")
  local start pids="" i
  start=$(date +%s.%N)
  for i in $(seq 1 $N); do request "$c" "$i" "$pg" > ab$i.txt 2>&1 & pids="$pids $!"; done
  wait $pids
  local total peak
  total=$(echo "$(date +%s.%N) - $start" | bc)
  peak=$(cat "$(cgroup "$c")/memory.peak")
  printf "%-10s %-5s %7.1f req/s  mean %6.1f ms  worst p95 %5s ms  non-2xx %s  failed %s  rows %s  idle RAM %.1f MB  peak RAM %.1f MB\n" "$c" "$pg" \
    "$(echo "$N * $REQ / $total" | bc -l)" \
    "$(cat ab*.txt | awk '/Time per request.*\(mean\)$/{s+=$4;n++} END{print s/n}')" \
    "$(cat ab*.txt | awk '/ 95%/{if($2>m)m=$2} END{print m}')" \
    "$(cat ab*.txt | awk '/Non-2xx/{s+=$3} END{print s+0}')" \
    "$(cat ab*.txt | awk '/^Failed requests/{s+=$3} END{print s+0}')" \
    "$rows" "$(echo "$idle / 1048576" | bc -l)" "$(echo "$peak / 1048576" | bc -l)"
  rm -f ab*.txt
}

for pg in $PAGES; do for c in $CLIENTS; do run "$c" "$pg"; done; done
cd /; rm -rf "$d"
echo DONE
