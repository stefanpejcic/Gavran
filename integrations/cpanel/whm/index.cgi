#!/usr/local/cpanel/3rdparty/bin/perl
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Gavran: WHM > Plugins > Gavran.
#
# cpsrvd runs this as root, only for WHM users with all privileges (AppConfig acls=all), and every
# URL carries the session's cpsess token, which also guards the forms against cross-site posts.
# It edits /etc/gavran.env, the settings a Docker install keeps in compose and .env, checks them
# with `gavran -check` before restarting Gavran with them, and updates Gavran from GitHub releases.
use strict;
use warnings;

BEGIN { unshift @INC, '/usr/local/cpanel'; }

my $prefix  = '/usr/local/gavran';
my $gavran  = "$prefix/gavran";
my $bin     = "$prefix/cpanel/bin";
my $envfile = '/etc/gavran.env';

my $root = eval {
    require Whostmgr::ACLS;
    Whostmgr::ACLS::init_acls();
    Whostmgr::ACLS::hasroot();
};
if ( !$root ) {
    print "Status: 403\r\nContent-type: text/plain; charset=utf-8\r\n\r\nGavran: root only.\n";
    exit;
}

# Settings shown on the page, in the order of the Configuration docs. Secrets are not shown.
my @groups = (
    [
        'Database servers',
        'Gavran signs in with the cPanel session\'s temporary database login, on the servers of this machine.',
        [
            [ 'GAVRAN_DB_HOSTS', 'Servers', 'text', 'MySQL=127.0.0.1:3306', 'MySQL=host:port, and PostgreSQL=postgres://127.0.0.200:5432?source=127.0.0.200 for cPanel\'s PostgreSQL' ],
        ]
    ],
    [
        'Limits',
        '',
        [
            [ 'GAVRAN_QUERY_TIMEOUT',   'Query time limit',  'text', '5m',   'Like 30s, 5m or 1h' ],
            [ 'GAVRAN_MAX_ROWS',        'Rows per page',     'text', '1000', 'Most rows one page or one result shows' ],
            [ 'GAVRAN_IMPORT_MAX_SIZE', 'Largest import',    'text', '512M', 'Like 100M or 2G' ],
        ]
    ],
    [
        'Service',
        'Users reach Gavran through cPanel, on the cPanel port, so it only listens on this machine.',
        [
            [ 'GAVRAN_LISTEN', 'Internal address', 'text', '127.0.0.1:8097', 'A loopback address and a free port' ],
        ]
    ],
    [
        'Defaults',
        'Each user can change language and theme in Gavran; signing in and out follows the cPanel session.',
        [
            [ 'GAVRAN_DEFAULT_LOCALE', 'Language',  'select', 'en',     [qw(en sr-Latn)] ],
            [ 'GAVRAN_DEFAULT_THEME',  'Theme',     'select', 'system', [qw(system light dark)] ],
            [ 'GAVRAN_LOG_LEVEL',      'Log level', 'select', 'info',   [qw(debug info warn error)] ],
        ]
    ],
    [
        'Branding',
        'Put logos in /etc/gavran/: Gavran cannot read files under /home.',
        [
            [ 'GAVRAN_BRAND_NAME',      'Name',          'text', '', 'Gavran when empty' ],
            [ 'GAVRAN_BRAND_LOGO',      'Logo file',     'text', '', '.png, .jpg, .svg or .webp, up to 512 KB' ],
            [ 'GAVRAN_BRAND_LOGO_DARK', 'Logo on dark',  'text', '', 'Optional, for the top bar and the dark theme' ],
            [ 'GAVRAN_BRAND_ICON',      'Tab icon',      'text', '', 'Optional, same formats and .ico' ],
            [ 'GAVRAN_BRAND_ACCENT',    'Accent colour', 'text', '', 'Like #2563eb' ],
        ]
    ],
);

sub esc {
    my $s = shift // '';
    $s =~ s/&/&amp;/g;
    $s =~ s/</&lt;/g;
    $s =~ s/>/&gt;/g;
    $s =~ s/"/&quot;/g;
    $s =~ s/'/&#39;/g;
    return $s;
}

sub read_file {
    my $f = shift;
    open my $fh, '<', $f or return '';
    local $/;
    return scalar <$fh>;
}

sub read_env {
    my ( @lines, %v );
    for my $line ( split /\n/, read_file($envfile) ) {
        push @lines, $line;
        $v{$1} = $2 if $line =~ /^(GAVRAN_[A-Z_]+)=(.*)$/;
    }
    return ( \@lines, \%v );
}

# Writes the settings, keeping secrets, comments and anything this page does not show.
sub env_text {
    my ( $lines, $new ) = @_;
    my %left = %$new;
    my @out;
    for my $line (@$lines) {
        if ( $line =~ /^(GAVRAN_[A-Z_]+)=/ && exists $new->{$1} ) {
            my $k = $1;
            next unless exists $left{$k};
            my $val = delete $left{$k};
            push @out, "$k=$val" if $val ne '';
            next;
        }
        push @out, $line;
    }
    for my $k ( sort keys %left ) {
        push @out, "$k=$left{$k}" if $left{$k} ne '';
    }
    return join( "\n", @out ) . "\n";
}

sub write_file {
    my ( $f, $text, $mode ) = @_;
    open my $fh, '>', "$f.tmp" or die "$f.tmp: $!";
    chmod $mode, "$f.tmp";
    print {$fh} $text;
    close $fh or die "$f.tmp: $!";
    rename "$f.tmp", $f or die "$f: $!";
}

sub run {
    my @cmd = @_;
    my $pid = open my $fh, '-|';
    die "fork: $!" unless defined $pid;
    if ( !$pid ) {
        open STDERR, '>&', \*STDOUT;
        exec @cmd or exit 127;
    }
    local $/;
    my $out = <$fh> // '';
    close $fh;
    return ( $? >> 8, $out );
}

sub service_active {
    my ($code) = run( 'systemctl', 'is-active', '--quiet', 'gavran.service' );
    return $code == 0;
}

sub newer {
    my ( $a, $b ) = @_;    # is $b newer than $a
    my @a = split /[.\-]/, $a;
    my @b = split /[.\-]/, $b;
    for my $i ( 0 .. 2 ) {
        my ( $x, $y ) = ( $a[$i] // 0, $b[$i] // 0 );
        return 0 if $x !~ /^\d+$/ || $y !~ /^\d+$/;
        return $y > $x if $x != $y;
    }
    return 0;
}

sub parse_form {
    my $body = '';
    if ( ( $ENV{'REQUEST_METHOD'} // '' ) eq 'POST' ) {
        my $len = $ENV{'CONTENT_LENGTH'} // 0;
        $len = 1_000_000 if $len > 1_000_000;
        read( STDIN, $body, $len );
    }
    my %f;
    for my $pair ( split /&/, $body ) {
        my ( $k, $v ) = split /=/, $pair, 2;
        next unless defined $k;
        for ( $k, $v ) {
            next unless defined;
            tr/+/ /;
            s/%([0-9A-Fa-f]{2})/chr hex $1/ge;
        }
        $f{$k} = $v // '';
    }
    return \%f;
}

# --- actions -----------------------------------------------------------------------------
my $form = parse_form();
my $action = $form->{'action'} // '';
my ( @notes, $output );

sub note { push @notes, [@_] }

if ( $action eq 'save' ) {
    my ( $lines, $old ) = read_env();
    my ( %new, @bad );
    for my $g (@groups) {
        for my $f ( @{ $g->[2] } ) {
            my $k = $f->[0];
            my $v = $form->{$k} // '';
            $v =~ s/^\s+|\s+$//g;
            push @bad, $f->[1] if $v =~ /[\x00-\x1f\x7f\\"']/;
            $new{$k} = $v;
        }
    }
    push @bad, 'Internal address (must be 127.0.0.1:port)' if $new{'GAVRAN_LISTEN'} !~ /^(?:127\.0\.0\.1|localhost|\[::1\]):\d{1,5}$/;
    if (@bad) {
        note( 'danger', 'Not saved: check ' . join( ', ', @bad ) . '.' );
    }
    else {
        my $text = env_text( $lines, \%new );
        write_file( "$envfile.new", $text, 0600 );
        local $ENV{'GAVRAN_ENV_FILE'} = "$envfile.new";
        my ( $code, $out ) = run( "$bin/gavran-envrun", $gavran, '-check' );
        if ( $code != 0 ) {
            unlink "$envfile.new";
            note( 'danger', 'Not saved: Gavran refused these settings.' );
            $output = $out;
        }
        else {
            my $backup = read_file($envfile);
            rename "$envfile.new", $envfile or die "$envfile: $!";
            my ( $wcode, $wout ) = run("$bin/gavran-cpanel");
            run( 'systemctl', 'restart', 'gavran.service' );
            sleep 2;
            if ( service_active() ) {
                note( 'success', 'Saved. Gavran restarted with the new settings.' );
                note( 'warning', $wout ) if $wcode != 0 || $wout ne '';
            }
            else {
                my ( undef, $log ) = run( 'journalctl', '-u', 'gavran.service', '-n', '15', '--no-pager', '-o', 'cat' );
                write_file( $envfile, $backup, 0600 );
                run( 'systemctl', 'restart', 'gavran.service' );
                note( 'danger', 'Gavran did not start with these settings, so the previous ones are back.' );
                $output = $log;
            }
        }
    }
}
elsif ( $action eq 'update' ) {
    my ( $code, $out ) = run( "$bin/gavran-update" );
    $output = $out;
    note( $code == 0 ? 'success' : 'danger', $code == 0 ? 'Gavran is updated.' : 'The update failed; Gavran keeps running the version it had.' );
}
elsif ( $action eq 'restart' ) {
    run( 'systemctl', 'restart', 'gavran.service' );
    sleep 1;
    note( service_active() ? 'success' : 'danger', service_active() ? 'Gavran restarted.' : 'Gavran did not start; see the log below.' );
}

# --- page --------------------------------------------------------------------------------
my ( undef, $env ) = read_env();
my ( undef, $installed ) = run( $gavran, '-version' );
$installed =~ s/\s+//g;
my ( undef, $check ) = run( "$bin/gavran-update", '--check' );
my ($latest) = $check =~ /^latest=(\S*)/m;
$latest //= '';
my $active = service_active();

print "Content-type: text/html; charset=utf-8\r\n\r\n";
my $chrome = eval { require Whostmgr::HTMLInterface; 1 };
if ($chrome) {
    Whostmgr::HTMLInterface::defheader( 'Gavran', '', '/cgi/gavran/index.cgi' );
}
else {
    print qq{<!doctype html>\n<html><head><meta charset="utf-8"><title>Gavran</title></head><body>\n};
}

print <<'CSS';
<style>
  .gavran { max-width: 980px; padding-top: 22px; }
  .gavran .masthead { display: flex; align-items: center; gap: 14px; margin-bottom: 18px; }
  .gavran .masthead h1 { margin: 0; font-size: 24px; font-weight: 700; }
  .gavran .masthead p { margin: 2px 0 0; color: #666; }
  .gavran .masthead .links { margin-left: auto; display: flex; gap: 18px; font-size: 14px; }
  .gavran .logo { flex: none; overflow: visible; }
  .gavran h2 { margin-top: 28px; font-size: 20px; }
  .gavran .lead-in { color: #666; margin: -4px 0 12px; }
  .gavran .grid { display: grid; grid-template-columns: 220px 1fr; gap: 10px 18px; align-items: center; }
  .gavran .grid label { margin: 0; font-weight: 600; }
  .gavran .grid .help { grid-column: 2; color: #777; font-size: 12px; margin-top: -6px; }
  .gavran .status { display: flex; gap: 28px; flex-wrap: wrap; align-items: center; padding: 14px 18px; border: 1px solid #ddd; border-radius: 4px; background: #fafafa; }
  .gavran .status b { display: block; font-size: 12px; color: #777; font-weight: 600; text-transform: uppercase; }
  .gavran .dot { display: inline-block; width: 9px; height: 9px; border-radius: 50%; margin-right: 6px; }
  .gavran pre { max-height: 320px; overflow: auto; font-size: 12px; background: #1d2b3a; color: #e8eef4; padding: 12px; border-radius: 4px; }
  .gavran .actions { margin-top: 18px; display: flex; gap: 8px; flex-wrap: wrap; }
  .gavran form.inline { display: inline; }
</style>
CSS

print qq{<div class="gavran">\n};
print <<'HEAD';
<div class="masthead">
  <svg class="logo" viewBox="0 0 32 32" width="48" height="48" aria-hidden="true"><rect width="32" height="32" rx="8" fill="#1e1b2e"/><path d="M7 21c3-1 5-4 6-8 1-3 4-5 7-5 2 0 4 1 5 3l3 1-3 2c0 5-4 9-9 9H9l-2 2v-4z" fill="#f4f1fb"/><circle cx="20.5" cy="11.5" r="1.3" fill="#1e1b2e"/></svg>
  <div><h1>Gavran</h1><p>A lightweight database client for MySQL, MariaDB and PostgreSQL</p></div>
  <div class="links">
    <a href="https://github.com/stefanpejcic/Gavran/tree/main/integrations/cpanel" target="_blank" rel="noopener">Docs</a>
    <a href="https://github.com/stefanpejcic/Gavran" target="_blank" rel="noopener">Source</a>
  </div>
</div>
HEAD
for my $n (@notes) {
    print qq{<div class="alert alert-$n->[0]">} . esc( $n->[1] ) . qq{</div>\n};
}
print '<pre>' . esc($output) . "</pre>\n" if defined $output && $output ne '';

my $color = $active ? '#2e9d4f' : '#c0392b';
my $state = $active ? 'Running' : 'Stopped';
my $upd   = $latest ne '' && newer( $installed, $latest );
print qq{<div class="status">\n};
print qq{<div><b>Service</b><span class="dot" style="background:$color"></span>$state</div>\n};
print qq{<div><b>Installed</b>} . esc($installed) . qq{</div>\n};
print qq{<div><b>Latest</b>} . ( $latest ne '' ? esc($latest) : 'unknown' ) . qq{</div>\n};
print qq{<div style="margin-left:auto">};
if ($upd) {
    print qq{<form class="inline" method="post" action="index.cgi"><input type="hidden" name="action" value="update"><button class="btn btn-primary" type="submit">Update to } . esc($latest) . qq{</button></form> };
}
elsif ( $latest ne '' ) {
    print qq{<span style="color:#2e9d4f">Up to date</span> };
}
print qq{<form class="inline" method="post" action="index.cgi"><input type="hidden" name="action" value="restart"><button class="btn btn-default" type="submit">Restart</button></form>};
print qq{</div></div>\n};

print qq{<form method="post" action="index.cgi">\n<input type="hidden" name="action" value="save">\n};
print qq{<p class="lead-in" style="margin-top:18px">Gavran is in cPanel's Databases section next to phpMyAdmin and opens the same way, signed in with the cPanel session. It keeps nothing of its own: preferences, history and saved queries stay in each user's browser.</p>\n};

for my $g (@groups) {
    my ( $title, $intro, $fields ) = @$g;
    print '<h2>' . esc($title) . "</h2>\n";
    print '<p class="lead-in">' . esc($intro) . "</p>\n" if $intro ne '';
    print qq{<div class="grid">\n};
    for my $f (@$fields) {
        my ( $k, $label, $type, $def, $extra ) = @$f;
        my $val = $env->{$k} // '';
        print qq{<label for="$k">} . esc($label) . qq{</label>};
        if ( $type eq 'select' ) {
            my $cur = $val ne '' ? $val : $def;
            print qq{<select class="form-control" id="$k" name="$k">};
            for my $o (@$extra) {
                print qq{<option value="} . esc($o) . '"' . ( $o eq $cur ? ' selected' : '' ) . '>' . esc($o) . '</option>';
            }
            print qq{</select>\n};
        }
        else {
            print qq{<input class="form-control" id="$k" name="$k" value="} . esc($val) . qq{" placeholder="} . esc($def) . qq{">\n};
            print '<div class="help">' . esc($extra) . "</div>\n" if defined $extra && $extra ne '';
        }
    }
    print qq{</div>\n};
}
print qq{<div class="actions"><button class="btn btn-primary" type="submit">Save and restart</button></div>\n</form>\n};


my ( undef, $log ) = run( 'journalctl', '-u', 'gavran.service', '-n', '30', '--no-pager', '-o', 'short-iso' );
print qq{<h2>Log</h2><pre>} . esc($log) . qq{</pre>\n};
print qq{</div>\n};

if ($chrome) {
    Whostmgr::HTMLInterface::deffooter();
}
else {
    print "</body></html>\n";
}
