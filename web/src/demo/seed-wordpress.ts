// SPDX-License-Identifier: GPL-3.0-or-later
// A made-up WordPress site, with the core tables shaped the way WordPress creates them.

import { createTable, type ColumnDef } from './ddl';
import { sq, type Engine } from './engine';

const DB = 'wordpress';
const COLL = 'utf8mb4_unicode_520_ci';

const col = (name: string, type: string, o: Partial<ColumnDef> = {}): ColumnDef => ({ name, type, nullable: false, default: null, autoIncrement: false, ...o });
const val = (v: string) => ({ default: { kind: 'value', value: v } });
const id = (name: string) => col(name, 'bigint unsigned', { autoIncrement: true });
const big = (name: string) => col(name, 'bigint unsigned', val('0'));
const str = (name: string, n: number, d = '') => col(name, `varchar(${n})`, val(d));
const date = (name: string) => col(name, 'datetime', val('0000-00-00 00:00:00'));
const text = (name: string, type = 'longtext') => col(name, type, { nullable: true, default: { kind: 'null', value: '' } });
const pk = (...c: string[]) => ({ name: '', kind: 'primary', columns: c.map((column) => ({ column })) });
const ix = (name: string, ...c: string[]) => ({ name, kind: 'index', columns: c.map((column) => ({ column })) });
const uq = (name: string, ...c: string[]) => ({ name, kind: 'unique', columns: c.map((column) => ({ column })) });

function table(e: Engine, name: string, columns: ColumnDef[], indexes: { name: string; kind: string; columns: { column: string }[] }[]) {
  createTable(e, DB, { name, columns, indexes, options: { engine: 'InnoDB', collation: COLL } }, false);
}

function rows(e: Engine, t: string, cols: string[], data: unknown[][]) {
  for (const r of data) e.run(DB, `INSERT INTO ${sq(t)} (${cols.map(sq).join(', ')}) VALUES (${cols.map(() => '?').join(', ')})`, r as never[]);
}

// gmt is two hours behind the site's Europe/Belgrade summer time
const gmt = (local: string) => new Date(Date.parse(local.replace(' ', 'T') + 'Z') - 2 * 3600_000).toISOString().slice(0, 19).replace('T', ' ');

export function seedWordPress(e: Engine) {
  e.createDatabase(DB);

  table(e, 'wp_users', [id('ID'), str('user_login', 60), str('user_pass', 255), str('user_nicename', 50), str('user_email', 100), str('user_url', 100), date('user_registered'), str('user_activation_key', 255), col('user_status', 'int', val('0')), str('display_name', 250)], [
    pk('ID'), ix('user_login_key', 'user_login'), ix('user_nicename', 'user_nicename'), ix('user_email', 'user_email'),
  ]);
  rows(e, 'wp_users', ['user_login', 'user_pass', 'user_nicename', 'user_email', 'user_url', 'user_registered', 'display_name'], [
    ['admin', '$P$BdemoOnlyNotARealHash000000000/', 'admin', 'admin@example.com', 'https://blog.example.com', '2024-03-01 08:12:44', 'Site Admin'],
    ['milica', '$P$BdemoOnlyNotARealHash111111111/', 'milica', 'milica@example.com', '', '2024-03-04 10:02:10', 'Milica Stanković'],
    ['tom', '$P$BdemoOnlyNotARealHash222222222/', 'tom', 'tom@example.com', 'https://tom.example.org', '2024-06-18 19:40:03', 'Tom Baker'],
  ]);

  table(e, 'wp_usermeta', [id('umeta_id'), big('user_id'), text('meta_key', 'varchar(255)'), text('meta_value')], [pk('umeta_id'), ix('user_id', 'user_id'), ix('meta_key', 'meta_key')]);
  const caps = (role: string) => `a:1:{s:${role.length}:"${role}";b:1;}`;
  rows(e, 'wp_usermeta', ['user_id', 'meta_key', 'meta_value'], [
    [1, 'nickname', 'admin'], [1, 'first_name', ''], [1, 'last_name', ''], [1, 'locale', ''], [1, 'wp_capabilities', caps('administrator')], [1, 'wp_user_level', '10'], [1, 'show_admin_bar_front', 'true'],
    [2, 'nickname', 'milica'], [2, 'first_name', 'Milica'], [2, 'last_name', 'Stanković'], [2, 'locale', 'sr_RS'], [2, 'wp_capabilities', caps('editor')], [2, 'wp_user_level', '7'],
    [3, 'nickname', 'tom'], [3, 'first_name', 'Tom'], [3, 'last_name', 'Baker'], [3, 'locale', 'en_GB'], [3, 'wp_capabilities', caps('author')], [3, 'wp_user_level', '2'],
  ]);

  table(e, 'wp_posts', [
    id('ID'), big('post_author'), date('post_date'), date('post_date_gmt'), col('post_content', 'longtext'), col('post_title', 'text'), col('post_excerpt', 'text'),
    str('post_status', 20, 'publish'), str('comment_status', 20, 'open'), str('ping_status', 20, 'open'), str('post_password', 255), str('post_name', 200),
    col('to_ping', 'text'), col('pinged', 'text'), date('post_modified'), date('post_modified_gmt'), text('post_content_filtered'), big('post_parent'),
    str('guid', 255), col('menu_order', 'int', val('0')), str('post_type', 20, 'post'), str('post_mime_type', 100), col('comment_count', 'bigint', val('0')),
  ], [pk('ID'), ix('post_name', 'post_name'), ix('type_status_date', 'post_type', 'post_status', 'post_date', 'ID'), ix('post_parent', 'post_parent'), ix('post_author', 'post_author')]);
  const posts: [number, string, string, string, string, string, string, number, string, number, string][] = [
    // author, date, title, slug, status, type, content, parent, mime, comments, excerpt
    [1, '2024-03-01 08:12:44', 'Hello world!', 'hello-world', 'publish', 'post', '<!-- wp:paragraph -->\n<p>Welcome to WordPress. This is your first post. Edit or delete it, then start writing!</p>\n<!-- /wp:paragraph -->', 0, '', 1, ''],
    [1, '2024-03-01 08:12:44', 'Sample Page', 'sample-page', 'publish', 'page', '<!-- wp:paragraph -->\n<p>This is an example page. It is different from a blog post because it will stay in one place.</p>\n<!-- /wp:paragraph -->', 0, '', 0, ''],
    [1, '2024-03-01 08:12:44', 'Privacy Policy', 'privacy-policy', 'draft', 'page', '<!-- wp:heading -->\n<h2 class="wp-block-heading">Who we are</h2>\n<!-- /wp:heading -->\n<!-- wp:paragraph -->\n<p>Our website address is: https://blog.example.com.</p>\n<!-- /wp:paragraph -->', 0, '', 0, ''],
    [2, '2024-04-12 09:30:00', 'How we roast: a light roast in twelve minutes', 'how-we-roast', 'publish', 'post', '<!-- wp:paragraph -->\n<p>First crack starts around minute nine. We drop the beans <strong>ninety seconds</strong> later.</p>\n<!-- /wp:paragraph -->\n<!-- wp:image {"id":9} -->\n<figure class="wp-block-image"><img src="https://blog.example.com/wp-content/uploads/2024/04/roaster.jpg" alt="The roaster" class="wp-image-9"/></figure>\n<!-- /wp:image -->', 0, '', 3, 'First crack, development time and why we stop early.'],
    [3, '2024-06-20 17:05:12', 'Cold brew at home, without special gear', 'cold-brew-at-home', 'publish', 'post', '<!-- wp:list -->\n<ul><li>100 g coarse coffee</li><li>1 l cold water</li><li>16 hours in the fridge</li></ul>\n<!-- /wp:list -->', 0, '', 1, ''],
    [2, '2024-09-02 11:00:00', 'Kafa iz Etiopije: Yirgacheffe', 'kafa-iz-etiopije', 'publish', 'post', '<!-- wp:paragraph -->\n<p>Cvetna, lagana, sa notom limuna. Probajte je bez mleka.</p>\n<!-- /wp:paragraph -->', 0, '', 0, ''],
    [3, '2024-11-15 22:47:31', 'Grinder shoot-out (draft)', 'grinder-shoot-out', 'draft', 'post', '<!-- wp:paragraph -->\n<p>TODO: add burr photos &amp; the table with particle sizes.</p>\n<!-- /wp:paragraph -->', 0, '', 0, ''],
    [2, '2024-12-24 07:00:00', 'Holiday opening hours', 'holiday-opening-hours', 'future', 'post', '<!-- wp:paragraph -->\n<p>We close on 1 January and open again on the 3rd.</p>\n<!-- /wp:paragraph -->', 0, '', 0, ''],
    [2, '2024-04-12 09:20:41', 'roaster', 'roaster', 'inherit', 'attachment', '', 4, 'image/jpeg', 0, ''],
    [2, '2024-04-12 09:29:55', 'How we roast: a light roast in twelve minutes', '4-revision-v1', 'inherit', 'revision', '<!-- wp:paragraph -->\n<p>First crack starts around minute nine.</p>\n<!-- /wp:paragraph -->', 4, '', 0, ''],
    [1, '2024-03-02 10:00:00', 'Home', 'home', 'publish', 'nav_menu_item', '', 0, '', 0, ''],
    [1, '2024-03-02 10:00:00', '', '12', 'publish', 'nav_menu_item', '', 0, '', 0, ''],
  ];
  rows(e, 'wp_posts', ['post_author', 'post_date', 'post_date_gmt', 'post_content', 'post_title', 'post_excerpt', 'post_status', 'comment_status', 'ping_status', 'post_name', 'to_ping', 'pinged', 'post_modified', 'post_modified_gmt', 'post_parent', 'guid', 'menu_order', 'post_type', 'post_mime_type', 'comment_count'],
    posts.map(([author, d, title, slug, status, type, content, parent, mime, comments, excerpt], i) => [
      author, d, status === 'draft' ? '0000-00-00 00:00:00' : gmt(d), content, title, excerpt, status, type === 'post' ? 'open' : 'closed', type === 'post' ? 'open' : 'closed', status === 'draft' ? '' : slug, '', '', d, gmt(d), parent,
      type === 'attachment' ? 'https://blog.example.com/wp-content/uploads/2024/04/roaster.jpg' : `https://blog.example.com/?${type === 'page' ? 'page_id' : 'p'}=${i + 1}`, type === 'nav_menu_item' ? i - 9 : 0, type, mime, comments,
    ]),
  );

  table(e, 'wp_postmeta', [id('meta_id'), big('post_id'), text('meta_key', 'varchar(255)'), text('meta_value')], [pk('meta_id'), ix('post_id', 'post_id'), ix('meta_key', 'meta_key')]);
  rows(e, 'wp_postmeta', ['post_id', 'meta_key', 'meta_value'], [
    [2, '_wp_page_template', 'default'], [3, '_wp_page_template', 'default'],
    [4, '_thumbnail_id', '9'], [4, '_edit_last', '2'], [4, '_edit_lock', '1712914211:2'],
    [7, '_edit_lock', '1731707251:3'],
    [9, '_wp_attached_file', '2024/04/roaster.jpg'],
    [9, '_wp_attachment_metadata', 'a:4:{s:5:"width";i:1600;s:6:"height";i:1067;s:4:"file";s:19:"2024/04/roaster.jpg";s:8:"filesize";i:284113;}'],
    [9, '_wp_attachment_image_alt', 'The roaster'],
    [11, '_menu_item_type', 'custom'], [11, '_menu_item_url', 'https://blog.example.com/'], [11, '_menu_item_menu_item_parent', '0'],
    [12, '_menu_item_type', 'post_type'], [12, '_menu_item_object', 'page'], [12, '_menu_item_object_id', '2'], [12, '_menu_item_menu_item_parent', '0'],
  ]);

  table(e, 'wp_comments', [
    id('comment_ID'), big('comment_post_ID'), col('comment_author', 'tinytext'), str('comment_author_email', 100), str('comment_author_url', 200), str('comment_author_IP', 100),
    date('comment_date'), date('comment_date_gmt'), col('comment_content', 'text'), col('comment_karma', 'int', val('0')), str('comment_approved', 20, '1'), str('comment_agent', 255),
    str('comment_type', 20, 'comment'), big('comment_parent'), big('user_id'),
  ], [pk('comment_ID'), ix('comment_post_ID', 'comment_post_ID'), ix('comment_approved_date_gmt', 'comment_approved', 'comment_date_gmt'), ix('comment_date_gmt', 'comment_date_gmt'), ix('comment_parent', 'comment_parent'), ix('comment_author_email', 'comment_author_email')]);
  const comments: [number, string, string, string, string, string, string, number, number][] = [
    [1, 'A WordPress Commenter', 'wapuu@example.org', '', '2024-03-01 08:12:44', 'Hi, this is a comment.', '1', 0, 0],
    [4, 'Jovana', 'jovana@example.com', '192.0.2.14', '2024-04-12 14:02:19', 'Koliko traje hlađenje posle prženja?', '1', 0, 0],
    [4, 'Milica Stanković', 'milica@example.com', '192.0.2.1', '2024-04-12 15:40:00', 'Oko četiri minuta, dok zrna ne budu na sobnoj temperaturi.', '1', 2, 2],
    [4, 'cheap-pills-now', 'spam@example.net', '203.0.113.66', '2024-04-13 03:11:09', 'Great post!!! <a href="http://spam.example.net">click here</a>', 'spam', 0, 0],
    [5, 'Ruth', 'ruth@example.co.uk', '198.51.100.23', '2024-06-21 08:15:47', 'Tried it with a French press as the filter. Works fine.', '1', 0, 0],
    [5, 'Anonymous', '', '198.51.100.99', '2024-06-22 12:00:00', '<script>alert("xss")</script> should never run', '0', 0, 0],
  ];
  rows(e, 'wp_comments', ['comment_post_ID', 'comment_author', 'comment_author_email', 'comment_author_url', 'comment_author_IP', 'comment_date', 'comment_date_gmt', 'comment_content', 'comment_approved', 'comment_agent', 'comment_parent', 'user_id'],
    comments.map(([post, author, email, ip, d, content, approved, parent, user]) => [post, author, email, '', ip, d, gmt(d), content, approved, 'Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0', parent, user]),
  );

  table(e, 'wp_commentmeta', [id('meta_id'), big('comment_id'), text('meta_key', 'varchar(255)'), text('meta_value')], [pk('meta_id'), ix('comment_id', 'comment_id'), ix('meta_key', 'meta_key')]);
  rows(e, 'wp_commentmeta', ['comment_id', 'meta_key', 'meta_value'], [[4, '_wp_trash_meta_status', '0'], [4, 'akismet_result', 'true'], [6, 'akismet_result', 'false']]);

  table(e, 'wp_terms', [id('term_id'), str('name', 200), str('slug', 200), col('term_group', 'bigint', val('0'))], [pk('term_id'), ix('slug', 'slug'), ix('name', 'name')]);
  rows(e, 'wp_terms', ['name', 'slug'], [['Uncategorized', 'uncategorized'], ['Roasting', 'roasting'], ['Recipes', 'recipes'], ['ethiopia', 'ethiopia'], ['cold brew', 'cold-brew'], ['Main menu', 'main-menu']]);

  table(e, 'wp_termmeta', [id('meta_id'), big('term_id'), text('meta_key', 'varchar(255)'), text('meta_value')], [pk('meta_id'), ix('term_id', 'term_id'), ix('meta_key', 'meta_key')]);
  rows(e, 'wp_termmeta', ['term_id', 'meta_key', 'meta_value'], [[2, 'color', '#7a4b2a']]);

  table(e, 'wp_term_taxonomy', [id('term_taxonomy_id'), big('term_id'), str('taxonomy', 32), col('description', 'longtext'), big('parent'), col('count', 'bigint', val('0'))], [
    pk('term_taxonomy_id'), uq('term_id_taxonomy', 'term_id', 'taxonomy'), ix('taxonomy', 'taxonomy'),
  ]);
  rows(e, 'wp_term_taxonomy', ['term_id', 'taxonomy', 'description', 'parent', 'count'], [
    [1, 'category', '', 0, 1], [2, 'category', 'How the beans get brown.', 0, 2], [3, 'category', '', 0, 1], [4, 'post_tag', '', 0, 1], [5, 'post_tag', '', 0, 1], [6, 'nav_menu', '', 0, 2],
  ]);

  table(e, 'wp_term_relationships', [big('object_id'), big('term_taxonomy_id'), col('term_order', 'int', val('0'))], [pk('object_id', 'term_taxonomy_id'), ix('term_taxonomy_id', 'term_taxonomy_id')]);
  rows(e, 'wp_term_relationships', ['object_id', 'term_taxonomy_id'], [[1, 1], [4, 2], [6, 2], [5, 3], [6, 4], [5, 5], [11, 6], [12, 6]]);

  table(e, 'wp_options', [id('option_id'), str('option_name', 191), col('option_value', 'longtext'), str('autoload', 20, 'yes')], [pk('option_id'), uq('option_name', 'option_name'), ix('autoload', 'autoload')]);
  rows(e, 'wp_options', ['option_name', 'option_value', 'autoload'], [
    ['siteurl', 'https://blog.example.com', 'yes'],
    ['home', 'https://blog.example.com', 'yes'],
    ['blogname', 'Raven Roasters', 'yes'],
    ['blogdescription', 'Small batch coffee, roasted on Tuesdays', 'yes'],
    ['admin_email', 'admin@example.com', 'yes'],
    ['users_can_register', '0', 'yes'],
    ['start_of_week', '1', 'yes'],
    ['timezone_string', 'Europe/Belgrade', 'yes'],
    ['date_format', 'j. F Y.', 'yes'],
    ['permalink_structure', '/%postname%/', 'yes'],
    ['posts_per_page', '10', 'yes'],
    ['template', 'twentytwentyfour', 'yes'],
    ['stylesheet', 'twentytwentyfour', 'yes'],
    ['active_plugins', 'a:2:{i:0;s:19:"akismet/akismet.php";i:1;s:24:"wordpress-seo/wp-seo.php";}', 'yes'],
    ['WPLANG', 'sr_RS', 'yes'],
    ['db_version', '57155', 'yes'],
    ['default_category', '1', 'yes'],
    ['show_on_front', 'posts', 'yes'],
    ['page_for_privacy_policy', '3', 'yes'],
    ['wp_user_roles', 'a:3:{s:13:"administrator";a:1:{s:4:"name";s:13:"Administrator";}s:6:"editor";a:1:{s:4:"name";s:6:"Editor";}s:6:"author";a:1:{s:4:"name";s:6:"Author";}}', 'yes'],
    ['cron', 'a:1:{i:1735020000;a:1:{s:16:"wp_version_check";a:1:{s:32:"40cd750bba9870f18aada2478b24840a";a:2:{s:8:"schedule";s:10:"twicedaily";s:4:"args";a:0:{}}}}}', 'yes'],
    ['_transient_timeout_feed_mod_ac0b00fe65abe10e0c5b588f3ed8c7ca', '1735064400', 'no'],
    ['_transient_feed_mod_ac0b00fe65abe10e0c5b588f3ed8c7ca', '1735021200', 'no'],
    ['_site_transient_update_core', 'O:8:"stdClass":2:{s:7:"updates";a:0:{}s:12:"last_checked";i:1735021200;}', 'no'],
  ]);

  table(e, 'wp_links', [
    id('link_id'), str('link_url', 255), str('link_name', 255), str('link_image', 255), str('link_target', 25), str('link_description', 255), str('link_visible', 20, 'Y'),
    col('link_owner', 'bigint unsigned', val('1')), col('link_rating', 'int', val('0')), date('link_updated'), str('link_rel', 255), col('link_notes', 'mediumtext'), str('link_rss', 255),
  ], [pk('link_id'), ix('link_visible', 'link_visible')]);
}
