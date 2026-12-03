// SPDX-License-Identifier: GPL-3.0-or-later

const root = document.documentElement;

// theme: system, light or dark, kept in this browser only
function setTheme(value) {
  root.dataset.theme = value;
  try {
    if (value === 'system') localStorage.removeItem('gavran_theme');
    else localStorage.setItem('gavran_theme', value);
  } catch {
    // private windows may refuse storage; the choice then lasts for this page
  }
  for (const b of document.querySelectorAll('.themes button')) b.setAttribute('aria-checked', String(b.dataset.value === value));
}
for (const b of document.querySelectorAll('.themes button')) b.addEventListener('click', () => setTheme(b.dataset.value));
setTheme(root.dataset.theme || 'system');

// small screens fold the navigation into a menu
const menu = document.querySelector('.menu-btn');
const nav = document.getElementById('nav');
menu?.addEventListener('click', () => {
  const open = nav.classList.toggle('open');
  menu.setAttribute('aria-expanded', String(open));
});

for (const btn of document.querySelectorAll('[data-copy]')) {
  btn.addEventListener('click', async () => {
    const source = document.getElementById(btn.dataset.copy);
    try {
      await navigator.clipboard.writeText(source.innerText);
      btn.textContent = 'Copied';
    } catch {
      getSelection().selectAllChildren(source);
      btn.textContent = 'Press Ctrl+C';
    }
    setTimeout(() => (btn.textContent = 'Copy'), 1800);
  });
}

// screenshots page: device tabs and a lightbox
const tabs = document.querySelectorAll('.tabs [role=tab]');
for (const tab of tabs) {
  tab.addEventListener('click', () => {
    for (const t of tabs) {
      const on = t === tab;
      t.setAttribute('aria-selected', String(on));
      document.getElementById(t.getAttribute('aria-controls')).hidden = !on;
    }
    history.replaceState(null, '', `#${tab.dataset.hash}`);
  });
  if (location.hash === `#${tab.dataset.hash}`) tab.click();
}

const box = document.querySelector('dialog.lightbox');
if (box) {
  const img = box.querySelector('img');
  const title = box.querySelector('.lightbox-title');
  for (const btn of document.querySelectorAll('[data-zoom]')) {
    btn.addEventListener('click', () => {
      const small = btn.querySelector('img');
      img.src = small.currentSrc || small.src;
      img.alt = small.alt;
      title.textContent = btn.closest('figure').querySelector('strong')?.textContent ?? '';
      box.showModal();
    });
  }
  box.addEventListener('click', (e) => e.target === box && box.close());
  box.querySelector('[data-close]').addEventListener('click', () => box.close());
}

// home page screenshot slider: tabs, arrows and a slow autoplay. Hovering pauses it and leaving resumes it,
// also after picking a screenshot by hand, which starts the wait for the next one again
const slider = document.querySelector('[data-slider]');
if (slider) {
  const slides = [...slider.querySelectorAll('[data-slide]')];
  const tabs = [...slider.querySelectorAll('[data-go]')];
  const every = 6000;
  let current = 0;
  let timer = 0;
  let left = every;
  let since = 0;
  let auto = !matchMedia('(prefers-reduced-motion: reduce)').matches;
  let paused = false;

  const run = () => {
    clearTimeout(timer);
    if (!auto || paused) return;
    since = performance.now();
    timer = setTimeout(() => show(current + 1, true), left);
  };
  // on a phone the slider leaves out screenshots marked data-wide-only, tab and all
  const narrow = matchMedia('(max-width: 640px)');
  const off = (n) => narrow.matches && slides[n].hasAttribute('data-wide-only');
  const show = (i, next, dir = 1) => {
    current = (i + slides.length) % slides.length;
    while (off(current)) current = (current + dir + slides.length) % slides.length;
    slides.forEach((s, n) => (s.hidden = n !== current));
    tabs.forEach((t, n) => t.setAttribute('aria-selected', String(n === current)));
    if (!next || !auto) return;
    // restart the line that fills up under the open tab
    left = every;
    slider.classList.remove('playing');
    void slider.offsetWidth;
    slider.classList.add('playing');
    run();
  };
  // a screenshot picked by hand gets the full time before the slider moves on
  const pick = (i) => show(i, true);
  const pause = () => {
    if (!auto || paused) return;
    paused = true;
    clearTimeout(timer);
    left = Math.max(0, left - (performance.now() - since));
    slider.classList.add('paused');
  };
  const resume = () => {
    if (!auto || !paused) return;
    paused = false;
    slider.classList.remove('paused');
    run();
  };

  for (const t of tabs) t.addEventListener('click', () => pick(Number(t.dataset.go)));
  for (const b of slider.querySelectorAll('[data-step]')) b.addEventListener('click', () => show(current + Number(b.dataset.step), true, Number(b.dataset.step)));
  narrow.addEventListener('change', () => off(current) && show(current + 1, true));
  slider.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      const d = e.key === 'ArrowRight' ? 1 : -1;
      show(current + d, true, d);
    }
  });
  // a horizontal swipe on the screenshot moves to the next or previous one; vertical moves still scroll the page
  const area = slider.querySelector('.slides');
  let startX = null;
  let startY = 0;
  area.style.touchAction = 'pan-y';
  area.addEventListener('pointerdown', (e) => {
    startX = e.clientX;
    startY = e.clientY;
  });
  area.addEventListener('pointerup', (e) => {
    if (startX === null) return;
    const dx = e.clientX - startX;
    const dy = e.clientY - startY;
    startX = null;
    if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy)) {
      const d = dx < 0 ? 1 : -1;
      show(current + d, true, d);
    }
  });
  area.addEventListener('pointercancel', () => (startX = null));
  area.addEventListener('dragstart', (e) => e.preventDefault());
  if (auto) {
    slider.addEventListener('pointerenter', (e) => e.pointerType === 'mouse' && pause());
    slider.addEventListener('pointerleave', (e) => e.pointerType === 'mouse' && resume());
    slider.addEventListener('focusin', pause);
    slider.addEventListener('focusout', (e) => !slider.contains(e.relatedTarget) && resume());
    slider.classList.add('playing');
    run();
  }
}

// home page feature mailbox: folders filter the list, counts come from the list itself
const mailbox = document.querySelector('[data-box]');
if (mailbox) {
  const rows = [...mailbox.querySelectorAll('[data-in]')];
  for (const c of mailbox.querySelectorAll('[data-count]')) {
    const f = c.dataset.count;
    c.textContent = String(f === 'all' ? rows.length : rows.filter((r) => r.dataset.in === f).length);
  }
  const buttons = mailbox.querySelectorAll('[data-folder]');
  for (const b of buttons) {
    b.addEventListener('click', () => {
      for (const x of buttons) x.setAttribute('aria-pressed', String(x === b));
      for (const r of rows) r.hidden = b.dataset.folder !== 'all' && r.dataset.in !== b.dataset.folder;
    });
  }
}

// the pigeon in the header looks at the pointer: the pupil moves toward it and the head tilts a little
const logo = document.querySelector('[data-logo]');
if (logo && !matchMedia('(prefers-reduced-motion: reduce)').matches) {
  const head = logo.querySelector('.logo-head');
  const pupil = logo.querySelector('.logo-pupil');
  let frame = 0;
  addEventListener('pointermove', (e) => {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const r = logo.getBoundingClientRect();
      // the eye sits at (34, 26) of the 64 unit drawing
      const ex = r.left + (34 / 64) * r.width;
      const ey = r.top + (26 / 64) * r.height;
      const dx = e.clientX - ex;
      const dy = e.clientY - ey;
      const dist = Math.hypot(dx, dy) || 1;
      const reach = Math.min(1, dist / 160);
      pupil.style.setProperty('--px', `${((dx / dist) * 3 * reach).toFixed(2)}px`);
      pupil.style.setProperty('--py', `${((dy / dist) * 3 * reach).toFixed(2)}px`);
      // looking up turns the beak up, looking down turns it down; left of the bird tilts the other way
      const tilt = Math.max(-14, Math.min(14, (dy / dist) * 14 * reach * Math.sign(dx || 1)));
      head.style.setProperty('--tilt', `${tilt.toFixed(1)}deg`);
    });
  });
  document.addEventListener('pointerleave', () => {
    pupil.style.setProperty('--px', '0px');
    pupil.style.setProperty('--py', '0px');
    head.style.setProperty('--tilt', '0deg');
  });
}

// the mascot peeks out from behind the screenshot; a click brings it out, another sends it back to peek.
// After two rounds it runs off to hide behind the left edge instead, and a click there sends it back to the right.
const right = document.querySelector('.b-mascot:not(.b-mascot-left)');
const left = document.querySelector('.b-mascot-left');
if (right && left) {
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const PEEK = '-3.75rem';
  const HIDDEN = '-6.5rem';
  const OUT = 'calc(50% - 3rem)';
  let state = 'peek';
  let rounds = 0;
  let busy = false;

  // move one mascot along its lane, hopping, facing the way it goes; side is the CSS property that places it
  async function go(el, side, to, time, face, ease) {
    const from = getComputedStyle(el)[side === 'start' ? 'insetInlineStart' : 'insetInlineEnd'];
    for (const a of el.getAnimations()) a.cancel();
    const prop = side === 'start' ? 'insetInlineStart' : 'insetInlineEnd';
    const t = still ? 0 : time;
    const move = el.animate([{ [prop]: from }, { [prop]: to }], { duration: t, easing: ease, fill: 'forwards' });
    const step = time > 900 ? 275 : 130;
    const hop = t
      ? el.animate(
          [{ transform: `scaleX(${face}) translateY(0) rotate(-4deg)` }, { transform: `scaleX(${face}) translateY(-6px) rotate(4deg)` }],
          { duration: step, iterations: Math.max(1, Math.round(t / step)), direction: 'alternate' },
        )
      : null;
    await move.finished;
    hop?.cancel();
  }
  const slow = 'cubic-bezier(0.3, 0.6, 0.4, 1)';
  const fast = 'cubic-bezier(0.5, 0, 0.75, 1)';

  async function click(fn) {
    if (busy) return;
    busy = true;
    await fn();
    busy = false;
  }

  right.addEventListener('click', () =>
    click(async () => {
      if (state === 'peek') {
        await go(right, 'start', OUT, 1400, 1, slow);
        state = 'out';
        return;
      }
      rounds++;
      if (rounds < 2) {
        await go(right, 'start', PEEK, 650, -1, fast);
        state = 'peek';
        return;
      }
      // after the second round it has had enough: it vanishes behind the picture and turns up on the other side
      rounds = 0;
      await go(right, 'start', HIDDEN, 650, -1, fast);
      await go(left, 'end', PEEK, 900, -1, slow);
      state = 'left';
    }),
  );

  left.addEventListener('click', () =>
    click(async () => {
      if (state !== 'left') return;
      await go(left, 'end', HIDDEN, 650, 1, fast);
      await go(right, 'start', PEEK, 900, 1, slow);
      state = 'peek';
    }),
  );
}

// docs: a copy button on every code block
for (const pre of document.querySelectorAll('.doc pre')) {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'btn copy-code';
  btn.textContent = 'Copy';
  btn.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(pre.querySelector('code')?.innerText ?? pre.innerText);
      btn.textContent = 'Copied';
    } catch {
      getSelection().selectAllChildren(pre);
      btn.textContent = 'Press Ctrl+C';
    }
    setTimeout(() => (btn.textContent = 'Copy'), 1600);
  });
  pre.append(btn);
}

// docs: "on this page" marks the section being read
const tocLinks = [...document.querySelectorAll('.doc-toc a')];
if (tocLinks.length) {
  const targets = tocLinks.map((a) => document.getElementById(a.hash.slice(1))).filter(Boolean);
  const mark = () => {
    let current = targets[0];
    for (const t of targets) if (t.getBoundingClientRect().top < 140) current = t;
    for (const a of tocLinks) a.setAttribute('aria-current', String(a.hash.slice(1) === current?.id));
  };
  addEventListener('scroll', mark, { passive: true });
  mark();
}

// docs: search over an index the build writes, loaded the first time someone types
const search = document.querySelector('[data-docs-search]');
if (search) {
  const input = search.querySelector('input');
  const list = search.querySelector('.docs-results');
  let index = null;
  let active = -1;
  const escape = (s) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
  const highlight = (s, words) => {
    let out = escape(s);
    for (const w of words) out = out.replace(new RegExp(`(${w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')})`, 'gi'), '<mark>$1</mark>');
    return out;
  };
  const snippet = (text, word) => {
    const i = text.toLowerCase().indexOf(word);
    if (i < 0) return '';
    const start = Math.max(0, i - 40);
    return (start ? '…' : '') + text.slice(start, i + 80).trim() + '…';
  };
  async function run() {
    const q = input.value.trim().toLowerCase();
    if (!q) {
      list.hidden = true;
      return;
    }
    index ??= await fetch('/docs/search.json').then((r) => r.json());
    const words = q.split(/\s+/).filter(Boolean);
    const hits = [];
    for (const page of index) {
      const hay = (page.title + ' ' + page.text).toLowerCase();
      if (!words.every((w) => hay.includes(w))) continue;
      // a heading that matches sends the reader straight to that section
      const head = page.headings.find((h) => words.every((w) => h.text.toLowerCase().includes(w)));
      const score = (page.title.toLowerCase().includes(q) ? 10 : 0) + (head ? 5 : 0) + words.reduce((n, w) => n + hay.split(w).length - 1, 0) / 50;
      hits.push({ page, head, score });
    }
    hits.sort((a, b) => b.score - a.score);
    active = -1;
    list.innerHTML = hits.length
      ? hits
          .slice(0, 8)
          .map(
            ({ page, head }) =>
              `<a role="option" href="${page.url}${head ? '#' + head.id : ''}"><span>${highlight(page.title, words)}${head ? ' › ' + highlight(head.text, words) : ''}</span><small>${highlight(snippet(page.text, words[0]), words)}</small></a>`,
          )
          .join('')
      : '<p>Nothing found. Try another word.</p>';
    list.hidden = false;
  }
  input.addEventListener('input', run);
  input.addEventListener('focus', () => input.value && run());
  input.addEventListener('keydown', (e) => {
    const items = [...list.querySelectorAll('a')];
    if (e.key === 'Escape') {
      list.hidden = true;
      input.blur();
    } else if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && items.length) {
      e.preventDefault();
      active = (active + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
      items.forEach((a, i) => a.setAttribute('aria-selected', String(i === active)));
    } else if (e.key === 'Enter' && items.length) {
      location.href = items[Math.max(active, 0)].href;
    }
  });
  document.addEventListener('click', (e) => {
    if (!search.contains(e.target)) list.hidden = true;
  });
  // "/" jumps to the search box, as on many documentation sites
  addEventListener('keydown', (e) => {
    if (e.key === '/' && !/input|textarea/i.test(document.activeElement?.tagName ?? '')) {
      e.preventDefault();
      input.focus();
    }
  });
}

// home benchmark: while the charts scroll past, the big number counts up to the figure of the chart in view
// (the first chart shows what the section opens with, so it does not animate)
// and the heading beside it changes to match
{
  const bench = document.querySelector('.b-bench');
  const big = bench?.querySelector('[data-big]');
  const figures = bench ? [...bench.querySelectorAll('figure[data-big]')] : [];
  if (bench && big && figures.length) {
    const box = big.closest('.b-big');
    const suffix = box.querySelector('[data-suffix]');
    const say = bench.querySelector('[data-say]');
    const still = matchMedia('(prefers-reduced-motion: reduce)');
    const stacked = matchMedia('(max-width: 900px)');
    let current = -1;
    let counting = 0;

    const count = (to) => {
      cancelAnimationFrame(counting);
      if (still.matches) {
        big.textContent = to;
        return;
      }
      const start = performance.now();
      const step = (now) => {
        const t = Math.min(1, (now - start) / 700);
        big.textContent = Math.round(to * (1 - Math.pow(1 - t, 3)));
        if (t < 1) counting = requestAnimationFrame(step);
      };
      counting = requestAnimationFrame(step);
      box.classList.remove('grow');
      void box.offsetWidth;
      box.classList.add('grow');
    };

    const show = (i) => {
      if (i === current) return;
      // the first chart matches what the section opens with, so reaching it changes nothing
      if (current === -1 && i === 0) return;
      const quiet = i === 0;
      current = i;
      const f = figures[i];
      figures.forEach((g) => g.classList.toggle('on', g === f));
      bench.classList.add('live');
      if (quiet) big.textContent = f.dataset.big;
      else count(Number(f.dataset.big));
      const swap = () => {
        suffix.textContent = f.dataset.suffix;
        say.replaceChildren(f.querySelector('template').content.cloneNode(true));
        say.classList.remove('out');
        say.classList.toggle('in', !quiet);
      };
      if (still.matches || quiet) return swap();
      say.classList.remove('in');
      say.classList.add('out');
      setTimeout(swap, 200);
    };

    // the chart nearest to the upper middle of the window is the one being read
    let queued = false;
    const pick = () => {
      queued = false;
      const r = bench.getBoundingClientRect();
      if (r.bottom < 0 || r.top > innerHeight) return;
      // on narrow screens the claim sticks above the charts, so the reading line sits in the space below it
      const top = stacked.matches ? bench.querySelector('.b-bench-text').getBoundingClientRect().bottom : 0;
      const line = stacked.matches ? top + (innerHeight - top) * 0.4 : innerHeight * 0.45;
      let best = 0;
      let dist = Infinity;
      figures.forEach((f, i) => {
        const b = f.getBoundingClientRect();
        const d = Math.abs(b.top + b.height / 2 - line);
        if (d < dist) {
          dist = d;
          best = i;
        }
      });
      if (current !== -1 || r.top < innerHeight * 0.6) show(best);
    };
    addEventListener('scroll', () => {
      if (!queued) {
        queued = true;
        requestAnimationFrame(pick);
      }
    }, { passive: true });

  }
}

// the raven peeks out from behind the screenshot; a click brings it out to run a query, each click another one.
// It goes back behind the picture by itself, after three queries or when left alone for a few seconds. Ravens like shiny things, and so do its queries.
const raven = document.querySelector('[data-raven]');
const say = document.querySelector('[data-raven-say]');
if (raven && say) {
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const PEEK = '-3.75rem';
  const OUT = 'calc(50% - 3rem)';
  const code = say.querySelector('code');
  const result = say.querySelector('.b-say-result');
  const queries = [
    ['SELECT name FROM shiny_things ORDER BY sparkle DESC LIMIT 1;', 'tin foil · 1 row in set (0.00 sec)'],
    ['EXPLAIN SELECT * FROM worms WHERE fresh = 1;', 'type: ref · key: idx_fresh · rows: 3'],
    ['UPDATE nest SET twigs = twigs + 1 WHERE id = 1;', 'Query OK, 1 row affected (0.01 sec)'],
    ['SELECT COUNT(*) FROM crumbs WHERE park = \'Kalemegdan\';', '42 · 1 row in set (0.00 sec)'],
    ['CREATE INDEX idx_sparkle ON shiny_things (sparkle);', 'Query OK, 0 rows affected (0.02 sec)'],
    ['SELECT * FROM cats WHERE awake = 1;', 'Empty set (0.00 sec) · safe to land'],
  ];
  let next = 0;
  let shown = 0;
  let out = false;
  let busy = false;
  const wait = (ms) => new Promise((r) => setTimeout(r, still ? 0 : ms));

  // walk along the lane, hopping, facing the way it goes
  async function go(to, time, face) {
    const from = getComputedStyle(raven).insetInlineStart;
    for (const a of raven.getAnimations()) a.cancel();
    const t = still ? 0 : time;
    const move = raven.animate([{ insetInlineStart: from }, { insetInlineStart: to }], { duration: t, easing: 'cubic-bezier(0.3, 0.6, 0.4, 1)', fill: 'forwards' });
    const hop = t
      ? raven.animate([{ transform: `scaleX(${face}) translateY(0) rotate(-4deg)` }, { transform: `scaleX(${face}) translateY(-6px) rotate(4deg)` }], {
          duration: 160,
          iterations: Math.max(1, Math.round(t / 160)),
          direction: 'alternate',
        })
      : null;
    await move.finished;
    hop?.cancel();
  }

  // types the query a few characters at a time, then shows what the server said
  async function run() {
    const [sql, answer] = queries[next];
    next = (next + 1) % queries.length;
    shown++;
    say.hidden = false;
    result.textContent = '';
    code.textContent = '';
    code.classList.add('typing');
    for (let i = 1; i <= sql.length; i += 2) {
      code.textContent = sql.slice(0, i);
      await wait(22);
    }
    code.textContent = sql;
    code.classList.remove('typing');
    await wait(350);
    result.textContent = answer;
  }

  // back behind the screenshot: the bubble goes, the raven hops home
  let timer = 0;
  async function home() {
    clearTimeout(timer);
    busy = true;
    say.hidden = true;
    shown = 0;
    await go(PEEK, 650, -1);
    raven.style.transform = '';
    out = false;
    busy = false;
  }

  raven.addEventListener('click', async () => {
    if (busy) return;
    busy = true;
    clearTimeout(timer);
    if (!out) {
      await go(OUT, 900, 1);
      out = true;
    }
    await run();
    busy = false;
    // it goes back on its own: soon after its third query, or when nobody clicks for a while
    timer = setTimeout(home, shown >= 3 ? 3000 : 8000);
  });
}

// the 404 raven's query asks for the address that was opened
const lostPath = document.querySelector('[data-lost-path]');
if (lostPath) {
  let p = location.pathname;
  try {
    p = decodeURIComponent(p);
  } catch {
    // a malformed address is shown as it came
  }
  lostPath.textContent = p.length > 48 ? p.slice(0, 47) + '…' : p;
}
