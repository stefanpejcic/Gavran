<?php
// SPDX-License-Identifier: GPL-3.0-or-later
//
// Serves Gavran inside cPanel the way cPanel serves phpMyAdmin and phpPgAdmin: at
// /cpsess…/3rdparty/gavran/index.php (MySQL) and pgsql.php (PostgreSQL), under the user's cPanel session.
//
// cpsrvd runs this as the cPanel user for every request and hands it the session's database login:
// REMOTE_DBOWNER (a temporary cpses_ user) and REMOTE_PASSWORD, which cPanel's own UAPI call
// Session::create_temp_user turns into a MySQL user with the account's grants and a PAM login for
// PostgreSQL. The first request opens a page that makes that call from the browser, as cPanel's own
// phpMyAdmin link does, and then opens Gavran. Every request after it goes on to Gavran on the loopback
// interface with that login and GAVRAN_EMBED_SECRET; Gavran keeps no session of its own, so when the
// cPanel session ends, so does Gavran's.
//
// /etc/gavran/cpanel.json: {"backend": "http://127.0.0.1:8097", "secret": "…"}. Every cPanel user can read
// it; the secret only lets someone hand Gavran a database login they already hold.

function gavran_fail(int $code, string $why, string $text = ''): void
{
    error_log('gavran: ' . $why);
    http_response_code($code);
    header('Content-Type: text/plain; charset=utf-8');
    header('Cache-Control: no-store');
    echo ($text !== '' ? $text : 'Gavran is not available right now. Please try again shortly, or use phpMyAdmin.') . "\n";
    exit;
}

function gavran_proxy(string $engine): void
{
    $config = json_decode((string) @file_get_contents('/etc/gavran/cpanel.json'), true);
    $backend = is_array($config) ? rtrim((string) ($config['backend'] ?? ''), '/') : '';
    $secret = is_array($config) ? (string) ($config['secret'] ?? '') : '';
    if (!preg_match('#^http://(127\.0\.0\.1|\[::1\]|localhost):\d+$#', $backend) || strlen($secret) < 32) {
        gavran_fail(503, '/etc/gavran/cpanel.json needs "backend" (http://127.0.0.1:port) and "secret"');
    }

    $account = (string) getenv('REAL_DBOWNER');
    $temp = (string) getenv('REMOTE_DBOWNER');
    $pass = (string) ($_ENV['REMOTE_PASSWORD'] ?? getenv('REMOTE_PASSWORD'));
    $token = (string) getenv('cp_security_token');
    if ($account === '' || strpos($temp, 'cpses_') !== 0 || $pass === '' || !preg_match('#^/cpsess\d+$#', $token)) {
        gavran_fail(403, 'cpsrvd gave no session database login');
    }
    $script = $engine === 'pgsql' ? 'pgsql.php' : 'index.php';
    $base = $token . '/3rdparty/gavran/' . $script;

    // cpsrvd sets no PATH_INFO, so the app path is what follows the script in the request URI
    $uri = (string) ($_SERVER['REQUEST_URI'] ?? '');
    $path = (string) parse_url($uri, PHP_URL_PATH);
    if (strpos($path, $base) !== 0) {
        gavran_fail(400, 'unexpected request path');
    }
    $path = substr($path, strlen($base));
    $query = (string) ($_SERVER['QUERY_STRING'] ?? '');

    if ($path === '') {
        gavran_launch($token, $base, $query);
        return;
    }
    if ($path[0] !== '/' || strpos($path, '/../') !== false || substr($path, -3) === '/..') {
        gavran_fail(400, 'bad path');
    }

    if ($engine === 'pgsql') {
        // PostgreSQL admits the session through PAM as the account itself, from 127.0.0.200, into one of its databases
        $database = gavran_first_database($account, 'PGSQL');
        if ($database === '') {
            gavran_fail(404, 'no PostgreSQL database', 'Create a PostgreSQL database in cPanel first, then open Gavran again.');
        }
        $login = ['PostgreSQL', $account, $temp . '_' . $pass, $database];
    } else {
        $login = ['MySQL', $temp, $pass, ''];
    }

    $method = (string) $_SERVER['REQUEST_METHOD'];
    $headers = [
        'X-Gavran-Embed-Secret: ' . $secret,
        'X-Gavran-Embed-Server: ' . $login[0],
        'X-Gavran-Embed-User: ' . $login[1],
        'X-Gavran-Embed-Password: ' . base64_encode($login[2]),
        'X-Gavran-Embed-Base: ' . $base,
        'X-Gavran-Embed-Exit: ' . $token . '/',
        'Expect:',
    ];
    if ($login[3] !== '') {
        $headers[] = 'X-Gavran-Embed-Database: ' . $login[3];
    }
    foreach (['HTTP_ACCEPT' => 'Accept', 'HTTP_ACCEPT_LANGUAGE' => 'Accept-Language', 'CONTENT_TYPE' => 'Content-Type',
              'HTTP_X_CSRF_TOKEN' => 'X-CSRF-Token', 'HTTP_IF_NONE_MATCH' => 'If-None-Match',
              'HTTP_IF_MODIFIED_SINCE' => 'If-Modified-Since'] as $k => $name) {
        if (isset($_SERVER[$k]) && $_SERVER[$k] !== '') {
            $headers[] = $name . ': ' . str_replace(["\r", "\n"], '', $_SERVER[$k]);
        }
    }
    // only Gavran's own preference cookies; cPanel's session cookies stay here
    $cookies = [];
    foreach ($_COOKIE as $k => $v) {
        if (is_string($v) && preg_match('/^gavran_[a-z]+$/', $k) && preg_match('/^[A-Za-z0-9_-]*$/', $v)) {
            $cookies[] = "$k=$v";
        }
    }
    if ($cookies) {
        $headers[] = 'Cookie: ' . implode('; ', $cookies);
    }

    // headers worth passing back; anything else (HSTS, Content-Length) is cpsrvd's business
    $pass_back = ['content-type', 'content-disposition', 'cache-control', 'etag', 'last-modified', 'content-security-policy',
        'x-frame-options', 'referrer-policy', 'x-robots-tag', 'vary', 'allow'];
    $ch = curl_init($backend . $path . ($query !== '' ? '?' . $query : ''));
    $opts = [
        CURLOPT_CUSTOMREQUEST => $method,
        CURLOPT_HTTPHEADER => $headers,
        CURLOPT_CONNECTTIMEOUT => 5,
        CURLOPT_TIMEOUT => 0,
        CURLOPT_FOLLOWLOCATION => false,
        CURLOPT_NOBODY => $method === 'HEAD',
        CURLOPT_HEADERFUNCTION => function ($ch, $line) use ($pass_back, $base) {
            if (preg_match('#^HTTP/\S+\s+(\d{3})#', $line, $m)) {
                http_response_code((int) $m[1]);
            } elseif (strpos($line, ':') !== false) {
                [$name, $value] = explode(':', rtrim($line, "\r\n"), 2);
                $lname = strtolower(trim($name));
                $value = trim($value);
                if (in_array($lname, $pass_back, true)) {
                    header("$name: $value", false);
                } elseif ($lname === 'location') {
                    header('Location: ' . (strpos($value, '/') === 0 ? $base . $value : $value));
                } elseif ($lname === 'set-cookie' && stripos($value, 'gavran_') === 0) {
                    header("Set-Cookie: $value", false);
                }
            }
            return strlen($line);
        },
        // exports and import progress go out as they come, never held here
        CURLOPT_WRITEFUNCTION => function ($ch, $chunk) {
            echo $chunk;
            flush();
            return strlen($chunk);
        },
    ];
    if ($method !== 'GET' && $method !== 'HEAD') {
        // the body streams on to Gavran too, so a large import costs no memory here
        $in = fopen('php://input', 'rb');
        $opts[CURLOPT_UPLOAD] = true;
        $opts[CURLOPT_INFILE] = $in;
        $len = (string) ($_SERVER['CONTENT_LENGTH'] ?? '');
        if (ctype_digit($len)) {
            $opts[CURLOPT_INFILESIZE] = (int) $len;
        }
    }
    curl_setopt_array($ch, $opts);
    if (curl_exec($ch) === false && !headers_sent()) {
        gavran_fail(502, 'Gavran did not answer: ' . curl_error($ch));
    }
}

// gavran_first_database is the account's first database of an engine, from cPanel's own list of them.
function gavran_first_database(string $account, string $engine): string
{
    if (!preg_match('/^[a-z0-9_.-]+$/i', $account)) {
        return '';
    }
    $map = json_decode((string) @file_get_contents("/var/cpanel/databases/$account.json"), true);
    $dbs = array_keys((array) ($map[$engine]['dbs'] ?? []));
    sort($dbs, SORT_STRING);
    return (string) ($dbs[0] ?? '');
}

// gavran_launch asks cPanel for the session's database users, as its phpMyAdmin link does, then opens Gavran.
function gavran_launch(string $token, string $base, string $query): void
{
    parse_str($query, $q);
    $to = $base . '/';
    if (isset($q['db']) && is_string($q['db']) && preg_match('/^[A-Za-z0-9_$-]{1,64}$/', $q['db'])) {
        $to .= 'db/' . rawurlencode($q['db']);
    }
    header('Content-Type: text/html; charset=utf-8');
    header('Cache-Control: no-store');
    header('Referrer-Policy: no-referrer');
    $create = json_encode($token . '/execute/Session/create_temp_user');
    $open = json_encode($to);
    echo <<<HTML
<!doctype html>
<html><head><meta charset="utf-8"><meta name="robots" content="noindex"><title>Gavran</title>
<style>body{font:15px system-ui,sans-serif;display:grid;place-items:center;height:90vh;color:#555}</style></head>
<body><p>Opening Gavran…</p>
<script>
fetch($create, { credentials: 'same-origin' }).catch(function () {}).then(function () { location.replace($open); });
</script>
<noscript>Gavran needs JavaScript.</noscript>
</body></html>
HTML;
}
