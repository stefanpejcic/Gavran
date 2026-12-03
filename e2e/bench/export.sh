#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Export test for the README: each client dumps alice_perf.big (10M rows, about 1 GB) as SQL, structure and data,
# from its own export form. Reports the time, the size of the dump and the cgroup peak of the client after a fresh start.
# Start the clients with compose.yml first. Run as root on the bench host.
set -u
cd "$(dirname "$0")/.."
P=$(grep '^E2E_PASSWORD=' test.env | cut -d= -f2-)
CLIENTS=${CLIENTS:-gavran phpmyadmin adminer}
d=$(mktemp -d); cd "$d"
cgroup() { echo "/sys/fs/cgroup$(podman inspect "bench-$1" --format '{{.State.CgroupPath}}')"; }
wait_up() { for _ in $(seq 1 90); do curl -s -o /dev/null "$1" && return 0; sleep 1; done; return 1; }
OUT="-s -o /dev/null -w %{http_code}_%{size_download}_%{time_total}"

dump() {
  case $1 in
    gavran)
      curl -s -c j -H 'Content-Type: application/json' --data "{\"user\":\"alice\",\"password\":\"$P\"}" 127.0.0.1:18110/api/login -o /dev/null
      curl $OUT -b j '127.0.0.1:18110/api/databases/alice_perf/export?format=sql&tables=%5B%22big%22%5D' ;;
    phpmyadmin)
      curl -s -c j -b j 127.0.0.1:18111/ -o l.html
      curl -s -c j -b j -o /dev/null --data-urlencode "token=$(grep -o 'name="token" value="[^"]*"' l.html | head -1 | cut -d'"' -f4)" \
        --data-urlencode "set_session=$(grep -o 'name="set_session" value="[^"]*"' l.html | head -1 | cut -d'"' -f4)" \
        --data "pma_username=alice&server=1&route=/" --data-urlencode "pma_password=$P" '127.0.0.1:18111/index.php?route=/'
      curl -s -c j -b j '127.0.0.1:18111/index.php?route=/table/export&db=alice_perf&table=big' -o e.html
      curl $OUT -b j --data-urlencode "token=$(grep -o 'name="token" value="[^"]*"' e.html | head -1 | cut -d'"' -f4)" \
        --data 'export_type=table&export_method=quick&quick_or_custom=quick&db=alice_perf&table=big&single_table=TRUE&what=sql&output_format=sendit&filename_template=%40TABLE%40&allrows=1&charset=utf-8&compression=none&sql_structure_or_data=structure_and_data' \
        '127.0.0.1:18111/index.php?route=/export' ;;
    adminer)
      curl -s -c j -b j 127.0.0.1:18112/ -o l.html
      curl -s -c j -b j -o /dev/null --data-urlencode "token=$(grep -o "name='token' value='[^']*'" l.html | head -1 | cut -d"'" -f4)" \
        --data "auth%5Bdriver%5D=server&auth%5Bserver%5D=mysql84&auth%5Busername%5D=alice&auth%5Bdb%5D=" --data-urlencode "auth[password]=$P" 127.0.0.1:18112/
      curl -s -c j -b j '127.0.0.1:18112/?server=mysql84&username=alice&db=alice_perf&dump=big' -o e.html
      curl $OUT -b j --data-urlencode "token=$(grep -o "name='token' value='[^']*'" e.html | head -1 | cut -d"'" -f4)" \
        --data 'output=file&format=sql&db_style=&table_style=DROP%2BCREATE&data_style=INSERT&tables%5B%5D=big&data%5B%5D=big' \
        '127.0.0.1:18112/?server=mysql84&username=alice&db=alice_perf&dump=big' ;;
  esac
}

for c in $CLIENTS; do
  case $c in gavran) p=18110 ;; phpmyadmin) p=18111 ;; adminer) p=18112 ;; esac
  podman restart "bench-$c" >/dev/null
  wait_up "http://127.0.0.1:$p/" || { echo "$c did not come back"; continue; }
  sleep 5
  IFS=_ read -r code size time < <(dump "$c")
  peak=$(cat "$(cgroup "$c")/memory.peak")
  printf "%-10s HTTP %s  %8.1f MB dump  %6.1f s  peak RAM %.1f MB\n" "$c" "$code" "$(echo "$size / 1048576" | bc -l)" "$time" "$(echo "$peak / 1048576" | bc -l)"
done
cd /; rm -rf "$d"
echo DONE
