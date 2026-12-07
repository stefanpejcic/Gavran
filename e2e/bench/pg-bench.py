#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
# PostgreSQL benchmark for the README, in two parts: python3 bench/pg-bench.py load, then python3 bench/pg-bench.py export.
# Load: 10 sessions per client, each opening the same table page 200 times, one at a time.
# A page is everything the client's own browse view asks for, so pgAdmin's open, run, poll and close count as one page.
# Pages: the first rows of alice_perf.public.big (10M rows, from pg-big.sql) and the 5 rows of shop.public.customers.
# Peak RAM is the cgroup peak of the client's container after a fresh start; RAM at idle is read 10 s after that start.
# Export: one session dumps alice_perf.public.big as SQL, structure and data, from the client's own export.
# Start the clients with compose.yml and compose-pg.yml first. Run as root on the bench host.
import http.client, json, os, random, re, statistics, subprocess, sys, threading, time, urllib.parse

HERE = os.path.dirname(os.path.abspath(__file__))
PASS = re.search(r'^E2E_PASSWORD=(.*)$', open(os.path.join(HERE, '..', 'test.env')).read(), re.M).group(1)
PGADMIN_PASS = os.environ.get('BENCH_PGADMIN_PASSWORD', '')
SESSIONS, REQ = 10, int(os.environ.get('REQ', 200))
CLIENTS = os.environ.get('CLIENTS', 'gavran pgadmin adminer pgweb').split()
PAGES = os.environ.get('PAGES', 'big small').split()
TABLES = {'big': ('alice_perf', 'big'), 'small': ('shop', 'customers')}
PORTS = {'gavran': 18113, 'pgadmin': 18114, 'adminer': 18112, 'pgweb': 18115}
CONTAINERS = {'gavran': 'bench-gavran-pg', 'pgadmin': 'bench-pgadmin', 'adminer': 'bench-adminer', 'pgweb': 'bench-pgweb'}


class Session:
    """One keep-alive connection with its cookies, like one browser tab."""

    def __init__(self, port):
        self.conn = http.client.HTTPConnection('127.0.0.1', port, timeout=600)
        self.cookies, self.headers = {}, {}

    def req(self, method, path, body=None, headers=None, form=None, count=False):
        h = dict(self.headers, **(headers or {}))
        if form is not None:
            body, h['Content-Type'] = urllib.parse.urlencode(form), 'application/x-www-form-urlencoded'
        elif body is not None and not isinstance(body, (str, bytes)):
            body, h['Content-Type'] = json.dumps(body), 'application/json'
        if self.cookies:
            h['Cookie'] = '; '.join(f'{k}={v}' for k, v in self.cookies.items())
        self.conn.request(method, path, body=body, headers=h)
        r = self.conn.getresponse()
        if count and r.status < 400:
            # an export is counted as it streams, never held in memory
            n = 0
            while chunk := r.read(1 << 20):
                n += len(chunk)
            return n
        data = r.read()
        for k, v in r.getheaders():
            if k.lower() == 'set-cookie':
                name, _, val = v.split(';', 1)[0].partition('=')
                self.cookies[name.strip()] = val.strip()
        if r.status >= 400:
            raise RuntimeError(f'{method} {path}: HTTP {r.status} {data[:200]!r}')
        return data


class Gavran:
    def login(self, s):
        s.headers['X-CSRF-Token'] = json.loads(s.req('POST', '/api/login', {'user': 'alice', 'password': PASS}))['csrf']

    def page(self, s, db, table):
        return s.req('POST', f'/api/databases/{db}/schemas/public/tables/{table}/rows/query', {'limit': 50})

    def export(self, s, db, table):
        return s.req('GET', f'/api/databases/{db}/export?format=sql&schema=public&tables=%5B%22{table}%22%5D', count=True)


class Pgweb:
    # sessions mode keys each user's connection on this header; one connection serves one database
    def login(self, s):
        s.headers['X-Session-Id'] = f'bench-{random.getrandbits(64):x}'
        s.db = None

    def page(self, s, db, table):
        if s.db != db:
            s.req('POST', '/api/connect', form={'url': f'postgres://alice:{urllib.parse.quote(PASS)}@postgres17:5432/{db}?sslmode=disable'})
            s.db = db
        return s.req('GET', f'/api/tables/public.{table}/rows?limit=50')

    def export(self, s, db, table):
        self.page(s, db, table)
        return s.req('GET', f'/api/export?table=public.{table}', count=True)


class Adminer:
    def login(self, s):
        token = re.search(rb"name='token' value='([^']*)'", s.req('GET', '/')).group(1).decode()
        s.req('POST', '/', form={'auth[driver]': 'pgsql', 'auth[server]': 'postgres17', 'auth[username]': 'alice',
                                 'auth[password]': PASS, 'auth[db]': '', 'token': token})

    def page(self, s, db, table):
        return s.req('GET', f'/?pgsql=postgres17&username=alice&db={db}&ns=public&select={table}&limit=50')

    def export(self, s, db, table):
        url = f'/?pgsql=postgres17&username=alice&db={db}&ns=public&dump={table}'
        token = re.search(rb"name='token' value='([^']*)'", s.req('GET', url)).group(1).decode()
        return s.req('POST', url, form={'output': 'file', 'format': 'sql', 'db_style': '', 'table_style': 'DROP+CREATE',
                                        'data_style': 'INSERT', 'tables[]': table, 'data[]': table, 'token': token}, count=True)


class PgAdmin:
    # one pgAdmin account for every session; each session signs in on its own and opens View Data, first 100 rows
    def login(self, s):
        token = re.search(rb'"csrfToken": "([^"]*)"', s.req('GET', '/login')).group(1).decode()
        s.req('POST', '/authenticate/login', form={'email': 'bench@example.com', 'password': PGADMIN_PASS, 'csrf_token': token, 'internal_button': 'Login'})
        s.req('GET', '/browser/')
        js = s.req('GET', '/browser/js/utils.js')
        s.headers['X-pgA-CSRFToken'] = re.search(rb"csrf_token'\] = '([^']*)'", js).group(1).decode()
        g = s.gid = json.loads(s.req('GET', '/browser/server_group/nodes/'))['data'][0]['_id']
        # the node list answers 410 for a group without servers, the properties list does not
        servers = json.loads(s.req('GET', f'/browser/server/obj/{g}/'))
        sid = next((x['id'] for x in servers if x['name'] == 'bench'), None)
        if sid is None:
            sid = json.loads(s.req('POST', f'/browser/server/obj/{g}/', {
                'name': 'bench', 'host': 'postgres17', 'port': 5432, 'db': 'postgres', 'username': 'alice',
                'sslmode': 'disable', 'connect_now': False}))['node']['_id']
        s.req('POST', f'/browser/server/connect/{g}/{sid}', {'password': PASS})
        s.sid, s.ids = sid, {}

    def ids(self, s, db, table):
        if db not in s.ids:
            did = next(x['_id'] for x in json.loads(s.req('GET', f'/browser/database/nodes/{s.gid}/{s.sid}/'))['data'] if x['label'] == db)
            s.req('POST', f'/browser/database/connect/{s.gid}/{s.sid}/{did}', {})
            scid = next(x['_id'] for x in json.loads(s.req('GET', f'/browser/schema/nodes/{s.gid}/{s.sid}/{did}/'))['data'] if x['label'] == 'public')
            tid = next(x['_id'] for x in json.loads(s.req('GET', f'/browser/table/nodes/{s.gid}/{s.sid}/{did}/{scid}/'))['data'] if x['label'] == table)
            s.ids[db] = (did, tid)
        return s.ids[db]

    def page(self, s, db, table):
        did, tid = self.ids(s, db, table)
        trans = random.randint(1, 9999999)
        s.req('POST', f'/sqleditor/initialize/viewdata/{trans}/1/table/{s.gid}/{s.sid}/{did}/{tid}', {})
        s.req('GET', f'/sqleditor/view_data/start/{trans}')
        while True:
            out = s.req('GET', f'/sqleditor/poll/{trans}')
            if json.loads(out)['data']['status'] != 'Busy':
                break
        s.req('DELETE', f'/sqleditor/close/{trans}')
        return out

    # its backup tool runs pg_dump as a background job into the account's storage; the time is until the job ends
    def export(self, s, db, table):
        did, _ = self.ids(s, db, table)
        job = json.loads(s.req('POST', f'/backup/job/{s.sid}/object', {
            'file': 'big.sql', 'format': 'plain', 'database': db, 'type': 'objects', 'tables': [['public', table]]}))['data']['job_id']
        while True:
            st = json.loads(s.req('GET', f'/misc/bgprocess/{job}'))
            if st.get('exit_code') is not None:
                break
            time.sleep(0.2)
        size = subprocess.run(['podman', 'exec', 'bench-pgadmin', 'sh', '-c', 'stat -c %s /var/lib/pgadmin/storage/*/big.sql'],
                              capture_output=True, text=True).stdout.split()
        return int(size[0]) if st['exit_code'] == 0 and size else 0


DRIVERS = {'gavran': Gavran(), 'pgweb': Pgweb(), 'adminer': Adminer(), 'pgadmin': PgAdmin()}


def rows_in(c, out, pg):
    # every row of the big table carries a 60 character pad; the small table's rows each have an e-mail address
    if pg == 'big':
        return len(re.findall(rb'x{40}', out))
    return len(set(re.findall(rb'[a-z]+@example\.com', out)))


def cgroup(c):
    path = subprocess.run(['podman', 'inspect', CONTAINERS[c], '--format', '{{.State.CgroupPath}}'], capture_output=True, text=True).stdout.strip()
    return '/sys/fs/cgroup' + path


def wait_up(port):
    for _ in range(120):
        try:
            Session(port).req('GET', '/login' if port == PORTS['pgadmin'] else '/')
            return True
        except Exception:
            time.sleep(1)
    return False


def fresh(c, wait):
    subprocess.run(['podman', 'restart', CONTAINERS[c]], capture_output=True)
    if not wait_up(PORTS[c]):
        print(f'{c} did not come back')
        return False
    time.sleep(wait)
    return True


def export(c):
    d = DRIVERS[c]
    if not fresh(c, 5):
        return
    s = Session(PORTS[c])
    d.login(s)
    t = time.perf_counter()
    size = d.export(s, 'alice_perf', 'big')
    took = time.perf_counter() - t
    peak = int(open(cgroup(c) + '/memory.peak').read())
    print(f'{c:<8} {size / 1048576:8.1f} MB dump  {took:6.1f} s  peak RAM {peak / 1048576:.1f} MB', flush=True)


def run(c, pg):
    d, port = DRIVERS[c], PORTS[c]
    if not fresh(c, 10):
        return
    idle = int(open(cgroup(c) + '/memory.current').read())
    db, table = TABLES[pg]
    sessions = []
    for _ in range(SESSIONS):
        s = Session(port)
        d.login(s)
        sessions.append(s)
    rows = rows_in(c, d.page(sessions[0], db, table), pg)
    times, errors = [], []

    def worker(s):
        for _ in range(REQ):
            t = time.perf_counter()
            try:
                d.page(s, db, table)
            except Exception as e:
                errors.append(str(e))
                s.conn.close()
            times.append((time.perf_counter() - t) * 1000)

    start = time.perf_counter()
    threads = [threading.Thread(target=worker, args=(s,)) for s in sessions]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    total = time.perf_counter() - start
    peak = int(open(cgroup(c) + '/memory.peak').read())
    times.sort()
    print(f'{c:<8} {pg:<5} {len(times) / total:7.1f} pages/s  mean {statistics.mean(times):6.1f} ms  p95 {times[int(len(times) * .95)]:6.1f} ms'
          f'  failed {len(errors)}  rows {rows}  idle RAM {idle / 1048576:.1f} MB  peak RAM {peak / 1048576:.1f} MB', flush=True)
    if errors:
        print('  first error:', errors[0])


if sys.argv[1:] == ['export']:
    for c in CLIENTS:
        export(c)
else:
    for pg in PAGES:
        for c in CLIENTS:
            run(c, pg)
print('DONE')
