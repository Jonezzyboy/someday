import './style.css';
import * as App from '@wailsjs/go/main/App';
import {main} from '@wailsjs/go/models';
import {BrowserOpenURL, ClipboardGetText, EventsOn} from '@wailsjs/runtime/runtime';
import {fenceIfTrace, renderMarkdown} from './markdown';
import {type Command, openPalette} from './palette';
import {openSettings} from './settings';
import {toast} from './toast';

type Idea = main.Idea;
type View = 'inbox' | 'someday' | 'doing' | 'shipped' | 'dropped' | 'open' | 'review';

const KINDS = ['app', 'code', 'bug'];
const STATUSES = ['inbox', 'someday', 'doing', 'shipped', 'dropped'];
const OPEN = new Set(['inbox', 'someday', 'doing']);
const VIEWS: View[] = ['inbox', 'someday', 'doing', 'shipped', 'dropped', 'open', 'review'];
const VIEW_LABEL: Record<View, string> = {
  inbox: 'Inbox', someday: 'Someday', doing: 'Doing', shipped: 'Shipped', dropped: 'Dropped', open: 'All open', review: 'Review',
};
const PRIORITY = ['No priority', 'Low', 'Medium', 'High'];
const STALE_MS = 90 * 86_400_000;
const NUDGE_MS = 7 * 86_400_000;

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const form = $<HTMLFormElement>('form');
const title = $<HTMLInputElement>('title');
const notes = $<HTMLTextAreaElement>('notes');
const tagsInput = $<HTMLInputElement>('tags');
const linkInput = $<HTMLInputElement>('link');
const kind = form.elements.namedItem('kind') as RadioNodeList;
const priorityBtn = $<HTMLButtonElement>('priority');
const pinBtn = $<HTMLButtonElement>('pin');
const submit = $<HTMLButtonElement>('submit');
const cancel = $<HTMLButtonElement>('cancel');
const hint = $<HTMLSpanElement>('hint');
const search = $<HTMLInputElement>('search');
const filter = $<HTMLFieldSetElement>('filter');
const tagFilterBtn = $<HTMLButtonElement>('tag-filter');
const list = $<HTMLUListElement>('list');
const views = $<HTMLElement>('views');
const tagnav = $<HTMLElement>('tagnav');
const viewTitle = $<HTMLHeadingElement>('view-title');
const summary = $<HTMLSpanElement>('summary');
const banner = $<HTMLDivElement>('banner');
const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)');
const ago = new Intl.RelativeTimeFormat(undefined, {numeric: 'auto', style: 'narrow'});

let ideas: Idea[] = [];
let view: View = 'inbox';
let kindFilter = '';
let tagFilter = '';
let editing: Idea | null = null;
let selected = '';
let fresh = '';
let armed = '';
let draftPriority = 0;
let draftPinned = false;

function h<K extends keyof HTMLElementTagNameMap>(tag: K, props: Record<string, unknown> = {}, ...kids: (Node | string | null | false)[]) {
  const {class: cls, ...rest} = props;
  const el = Object.assign(document.createElement(tag), rest);
  if (cls) el.className = String(cls);
  el.append(...kids.filter((k): k is Node | string => k !== null && k !== false));
  return el;
}

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e));

async function act<T>(fn: () => Promise<T>): Promise<T | undefined> {
  try {
    return await fn();
  } catch (e) {
    toast(errorText(e), 'error');
    // A save rejected because another Mac changed the idea needs the fresh copy before a retry.
    refresh(App.Reload).catch(() => {});
    return undefined;
  }
}

async function refresh(load: () => Promise<Idea[]> = App.List) {
  ideas = (await load()).map(i => Object.assign(i, {tags: i.tags ?? []}));
  render();
}

const save = (idea: Idea, patch: Partial<Idea>) =>
  act(async () => {
    const saved = await App.Update(main.Idea.createFrom({...idea, ...patch}));
    // Swap in the saved copy at once so a quick second keystroke builds on it rather than the stale one.
    ideas = ideas.map(i => (i.id === saved.id ? Object.assign(saved, {tags: saved.tags ?? []}) : i));
    await refresh();
  });

const isStale = (i: Idea) => (i.status === 'inbox' || i.status === 'someday') && Date.now() - Date.parse(i.updated) > STALE_MS;
const inView = (i: Idea, v: View) => (v === 'open' ? OPEN.has(i.status) : v === 'review' ? isStale(i) : i.status === v);
const parseTags = (s: string) => s.split(/[\s,]+/).map(t => t.replace(/^#/, '')).filter(Boolean);
const selectedIdea = () => ideas.find(i => i.id === selected);

function relative(iso: string) {
  const days = Math.round((Date.parse(iso) - Date.now()) / 86_400_000);
  return days > -30 ? ago.format(days, 'day') : new Date(iso).toLocaleDateString();
}

/* Composer */

function setDraft(priority: number, pinned: boolean) {
  draftPriority = priority;
  draftPinned = pinned;
  priorityBtn.textContent = priority ? `${'!'.repeat(priority)} ${PRIORITY[priority]}` : PRIORITY[0];
  priorityBtn.dataset.level = String(priority);
  pinBtn.ariaPressed = String(pinned);
}

function resetForm() {
  editing = null;
  form.reset();
  setDraft(0, false);
  form.classList.remove('editing');
  submit.textContent = 'Add';
  hint.textContent = '⌘↵ to add';
  cancel.hidden = true;
  render();
}

function edit(idea: Idea) {
  editing = idea;
  selected = idea.id;
  title.value = idea.title;
  notes.value = idea.notes;
  tagsInput.value = idea.tags.map(t => `#${t}`).join(' ');
  linkInput.value = idea.link;
  kind.value = idea.kind;
  setDraft(idea.priority, idea.pinned);
  form.classList.add('editing');
  submit.textContent = 'Save';
  hint.textContent = 'esc to cancel';
  cancel.hidden = false;
  render();
  title.focus();
}

function newIdea() {
  resetForm();
  title.focus();
}

form.onsubmit = e => {
  e.preventDefault();
  const data = {
    title: title.value,
    notes: notes.value,
    kind: kind.value,
    tags: parseTags(tagsInput.value),
    link: linkInput.value,
    priority: draftPriority,
    pinned: draftPinned,
  };
  act(async () => {
    if (editing) {
      // The latest copy, not the one captured when editing began: status, pin or issue may have changed since.
      const base = ideas.find(i => i.id === editing!.id) ?? editing;
      await App.Update(main.Idea.createFrom({...base, ...data}));
    } else {
      const status = OPEN.has(view) ? view : 'inbox';
      fresh = (await App.Add(main.Idea.createFrom({...data, status}))).id;
    }
    await refresh();
    resetForm();
    title.focus();
  });
};
form.onkeydown = e => {
  if (e.key === 'Enter' && e.metaKey) form.requestSubmit();
};
cancel.onclick = resetForm;
priorityBtn.onclick = () => setDraft((draftPriority + 1) % 4, draftPinned);
pinBtn.onclick = () => setDraft(draftPriority, !draftPinned);

// A multi-line paste into the title becomes title + notes.
title.onpaste = e => {
  const text = e.clipboardData?.getData('text/plain') ?? '';
  const [first, ...rest] = text.trim().split('\n');
  if (!rest.length) return;
  e.preventDefault();
  title.value = first.trim();
  notes.value = fenceIfTrace(rest.join('\n').trim());
};

notes.onpaste = e => {
  const image = [...(e.clipboardData?.files ?? [])].find(f => f.type.startsWith('image/'));
  if (image) {
    e.preventDefault();
    const reader = new FileReader();
    reader.onload = () => act(async () => {
      const path = await App.SaveAttachment(String(reader.result));
      notes.setRangeText(`![screenshot](${path})\n`, notes.selectionStart, notes.selectionEnd, 'end');
    });
    reader.readAsDataURL(image);
    return;
  }
  const text = e.clipboardData?.getData('text/plain') ?? '';
  const fenced = fenceIfTrace(text);
  if (fenced !== text) {
    e.preventDefault();
    notes.setRangeText(fenced, notes.selectionStart, notes.selectionEnd, 'end');
  }
};

async function pasteAsIdea() {
  const text = (await act(() => ClipboardGetText()))?.trim();
  if (!text) return toast('Clipboard is empty', 'error');
  resetForm();
  const [first, ...rest] = text.split('\n');
  title.value = first.trim().slice(0, 200);
  notes.value = fenceIfTrace(rest.join('\n').trim());
  title.focus();
}

/* Rendering */

function visible() {
  const q = search.value.trim().toLowerCase();
  const out = ideas.filter(i =>
    (q ? [i.title, i.notes, i.link, ...i.tags].join(' ').toLowerCase().includes(q) : inView(i, view)) &&
    (!tagFilter || i.tags.includes(tagFilter)) &&
    (!kindFilter || i.kind === kindFilter));
  return out.sort(view === 'review' && !q
    ? (a, b) => Date.parse(a.updated) - Date.parse(b.updated)
    : (a, b) => Number(b.pinned) - Number(a.pinned) || b.priority - a.priority || Date.parse(b.created) - Date.parse(a.created));
}

function setView(v: View) {
  view = v;
  search.value = '';
  selected = '';
  render();
}

function renderSidebar() {
  views.replaceChildren(...VIEWS.flatMap(v => {
    const count = ideas.filter(i => inView(i, v)).length;
    const btn = h('button', {class: `nav-item v-${v}`, type: 'button', onclick: () => setView(v)},
      h('span', {class: 'dot'}), VIEW_LABEL[v], count ? h('small', {textContent: String(count)}) : null);
    btn.ariaCurrent = String(v === view && !search.value);
    return v === 'open' ? [h('hr'), btn] : [btn];
  }));

  const counts = new Map<string, number>();
  ideas.filter(i => OPEN.has(i.status)).forEach(i => i.tags.forEach(t => counts.set(t, (counts.get(t) ?? 0) + 1)));
  const tags = [...counts].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  tagnav.replaceChildren(...tags.map(([t, n]) => {
    const btn = h('button', {class: 'nav-item tag-item', type: 'button', onclick: () => { tagFilter = tagFilter === t ? '' : t; render(); }},
      h('span', {class: 'hash', textContent: '#'}), t, h('small', {textContent: String(n)}));
    btn.ariaCurrent = String(t === tagFilter);
    return btn;
  }));
  tagnav.previousElementSibling!.toggleAttribute('hidden', !tags.length);
}

function renderFilter(base: Idea[]) {
  filter.replaceChildren(...['', ...KINDS].map(k => h('label', {},
    h('input', {type: 'radio', name: 'filter', value: k, checked: k === kindFilter, onchange: () => { kindFilter = k; render(); }}),
    h('span', {}, k || 'all', h('small', {textContent: String(base.filter(i => !k || i.kind === k).length)})))));
  tagFilterBtn.hidden = !tagFilter;
  tagFilterBtn.textContent = `#${tagFilter} ✕`;
}

function renderBanner() {
  const stale = ideas.filter(isStale).length;
  let last = 0;
  try { last = Number(localStorage.getItem('nudged') ?? 0); } catch { /* storage unavailable */ }
  const show = view === 'inbox' && !search.value && stale > 0 && Date.now() - last > NUDGE_MS;
  banner.hidden = !show;
  if (!show) return;
  const dismiss = (next?: View) => () => {
    try { localStorage.setItem('nudged', String(Date.now())); } catch { /* storage unavailable */ }
    next ? setView(next) : render();
  };
  banner.replaceChildren(
    h('span', {textContent: `${stale} idea${stale > 1 ? 's haven’t' : ' hasn’t'} moved in 90 days.`}),
    h('button', {class: 'ghost', type: 'button', textContent: 'Later', onclick: dismiss()}),
    h('button', {class: 'primary', type: 'button', textContent: 'Review', onclick: dismiss('review')}));
}

type Glyph = 'link' | 'folder' | 'issue' | 'pin';

function icon(name: Glyph) {
  const paths = {
    folder: 'M2.5 4.5a1 1 0 0 1 1-1h3l1.5 1.5h4.5a1 1 0 0 1 1 1v5.5a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1z',
    link: 'M6.5 9.5l3-3M7 4.5l1-1a2.5 2.5 0 0 1 3.5 3.5l-1 1M9 11.5l-1 1A2.5 2.5 0 0 1 4.5 9l1-1',
    issue: 'M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11zM8 6.5v3',
    pin: 'M9.5 2.5l4 4-2 1-2.5 2.5.5 2.5-1 1-6-6 1-1 2.5.5L8.5 4.5z',
  };
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('aria-hidden', 'true');
  svg.innerHTML = `<path d="${paths[name]}"/>`;
  return svg;
}

const isPath = (link: string) => /^[~/]/.test(link);

// A path shows its last two folders, the part that tells repos apart; the full path is in the tooltip.
const shortPath = (path: string) => path.replace(/\/+$/, '').split('/').slice(-2).join('/');

const shortLink = (link: string) => isPath(link) ? shortPath(link) :
  link.replace(/^https?:\/\/(www\.)?/, '').replace(/^github\.com\//, '').replace(/\/browse\//, ' ').replace(/\/$/, '');

function actionButton(label: string, onclick: () => void, cls = '') {
  return h('button', {class: `act ${cls}`, type: 'button', textContent: label, onclick: (e: Event) => { e.stopPropagation(); onclick(); }});
}

function row(idea: Idea) {
  const li = h('li', {class: 'row'});
  li.dataset.id = idea.id;
  li.classList.toggle('selected', idea.id === selected);
  li.classList.toggle('editing', editing?.id === idea.id);
  li.classList.toggle('enter', idea.id === fresh);
  li.classList.toggle('closed', !OPEN.has(idea.status));
  li.onclick = () => edit(idea);

  const status = h('select', {class: `status s-${idea.status}`, ariaLabel: 'Status', title: 'Status'},
    ...STATUSES.map(s => h('option', {value: s, textContent: s, selected: s === idea.status})));
  status.onclick = e => e.stopPropagation();
  status.onchange = () => save(idea, {status: status.value});

  const head = h('div', {class: 'head'},
    h('span', {class: `tag ${idea.kind}`, textContent: idea.kind}),
    idea.priority ? h('span', {class: `prio p${idea.priority}`, textContent: '!'.repeat(idea.priority), title: `${PRIORITY[idea.priority]} priority`}) : null,
    h('strong', {textContent: idea.title}),
    idea.pinned ? h('span', {class: 'pinned', title: 'Pinned'}, icon('pin')) : null,
    isStale(idea) ? h('span', {class: 'stale', textContent: 'stale'}) : null,
    h('time', {textContent: relative(idea.created), title: `Updated ${relative(idea.updated)}`}));

  const chip = (label: string, glyph: Glyph, target: string) =>
    h('button', {class: 'chip', type: 'button', title: target, onclick: (e: Event) => { e.stopPropagation(); act(() => App.OpenLink(target)); }},
      icon(glyph), h('span', {textContent: label}));
  const meta = idea.tags.length || idea.link || idea.issue
    ? h('div', {class: 'meta'},
      ...idea.tags.map(t => h('button', {class: 'chip tagchip', type: 'button', textContent: `#${t}`,
        onclick: (e: Event) => { e.stopPropagation(); tagFilter = t; render(); }})),
      idea.link ? chip(shortLink(idea.link), isPath(idea.link) ? 'folder' : 'link', idea.link) : null,
      idea.issue ? chip(shortLink(idea.issue), 'issue', idea.issue) : null)
    : null;

  let notesEl: HTMLElement | null = null;
  if (idea.notes.trim()) {
    notesEl = h('div', {class: 'notes'});
    notesEl.innerHTML = renderMarkdown(idea.notes);
  }

  const del = actionButton(armed === idea.id ? 'Delete' : '✕', () => remove(idea), `del${armed === idea.id ? ' armed' : ''}`);
  del.ariaLabel = `Delete "${idea.title}"`;
  const actions = view === 'review'
    ? h('div', {class: 'actions'},
      actionButton('Keep', () => save(idea, {})),
      actionButton('Someday', () => save(idea, {status: 'someday'})),
      actionButton('Drop', () => save(idea, {status: 'dropped'})))
    : h('div', {class: 'actions'},
      actionButton(idea.pinned ? 'Unpin' : 'Pin', () => save(idea, {pinned: !idea.pinned})),
      idea.issue ? null : actionButton('GitHub', () => createIssue(idea, 'github')),
      idea.issue ? null : actionButton('Jira', () => createIssue(idea, 'jira')),
      del);

  li.append(status, h('div', {class: 'body'}, head, meta, notesEl), actions);
  return li;
}

function render() {
  const q = search.value.trim();
  const shown = visible();
  if (!shown.some(i => i.id === selected)) selected = editing?.id ?? '';

  renderSidebar();
  renderFilter(ideas.filter(i => (q ? true : inView(i, view)) && (!tagFilter || i.tags.includes(tagFilter))));
  renderBanner();
  viewTitle.textContent = q ? 'Search' : VIEW_LABEL[view];
  summary.textContent = `${shown.length} ${shown.length === 1 ? 'idea' : 'ideas'}`;

  list.replaceChildren(...shown.map(row));
  list.querySelectorAll<HTMLElement>('.notes').forEach(n => n.classList.toggle('clamped', n.scrollHeight > n.clientHeight));
  fresh = '';
  if (!shown.length) {
    const empty = q ? 'Nothing matches.'
      : view === 'review' ? 'Nothing stale. Every idea has moved in the last 90 days.'
        : view === 'inbox' ? 'Inbox zero. Your next idea goes up top, or press ⌥Space from anywhere.'
          : `Nothing in ${VIEW_LABEL[view]}.`;
    list.replaceChildren(h('li', {class: 'empty', textContent: empty}));
  }
}

/* Actions */

async function remove(idea: Idea) {
  if (armed !== idea.id) {
    armed = idea.id;
    return render();
  }
  armed = '';
  const li = list.querySelector<HTMLElement>(`[data-id="${idea.id}"]`);
  await act(async () => {
    if (li && !reduceMotion.matches) {
      await li.animate([{opacity: 1, transform: 'none'}, {opacity: 0, transform: 'translateX(8px)'}],
        {duration: 150, easing: 'cubic-bezier(0.23, 1, 0.32, 1)', fill: 'forwards'}).finished;
    }
    await App.Delete(idea.id);
    if (editing?.id === idea.id) resetForm();
    await refresh();
  });
}

async function createIssue(idea: Idea, where: 'github' | 'jira') {
  toast(where === 'github' ? 'Creating GitHub issue…' : 'Creating Jira ticket…');
  const updated = await act(() => (where === 'github' ? App.CreateGitHubIssue(idea.id) : App.CreateJiraIssue(idea.id)));
  if (!updated) return;
  await refresh();
  toast(`Created ${shortLink(updated.issue)}`);
}

function setStatus(idea: Idea, status: string) {
  return save(idea, {status: idea.status === status ? 'inbox' : status});
}

function reveal(idea: Idea, andEdit = false) {
  search.value = '';
  if (!inView(idea, view)) view = idea.status as View;
  tagFilter = idea.tags.includes(tagFilter) ? tagFilter : '';
  kindFilter = '';
  selected = idea.id;
  andEdit ? edit(idea) : render();
  list.querySelector(`[data-id="${idea.id}"]`)?.scrollIntoView({block: 'nearest'});
}

async function exportIdeas() {
  const path = await act(() => App.Export());
  if (path) toast(`Exported ${ideas.length} ideas to ${path.split('/').pop()}`);
}

async function importIdeas() {
  const msg = await act(() => App.Import());
  if (!msg) return;
  await refresh();
  toast(msg);
}

const settings = () => act(() => openSettings(() => refresh()));

function commands(): Command[] {
  const sel = selectedIdea();
  const cmds: Command[] = [];
  if (sel) {
    const group = `Selected · ${sel.title.slice(0, 40)}`;
    cmds.push(
      {group, label: 'Edit', hint: '↵', run: () => edit(sel)},
      {group, label: sel.status === 'shipped' ? 'Move back to inbox' : 'Mark shipped', hint: 'x', run: () => setStatus(sel, 'shipped')},
      {group, label: 'Move to doing', run: () => save(sel, {status: 'doing'})},
      {group, label: 'Move to someday', run: () => save(sel, {status: 'someday'})},
      {group, label: 'Drop', hint: 'd', run: () => setStatus(sel, 'dropped')},
      {group, label: sel.pinned ? 'Unpin' : 'Pin', hint: 'p', run: () => save(sel, {pinned: !sel.pinned})},
      ...PRIORITY.map((p, n) => ({group, label: `Priority: ${p}`, hint: String(n), run: () => save(sel, {priority: n})})),
    );
    if (sel.link) cmds.push({group, label: 'Open link', hint: 'o', run: () => act(() => App.OpenLink(sel.link))});
    if (sel.issue) cmds.push({group, label: 'Open issue', run: () => act(() => App.OpenLink(sel.issue))});
    else cmds.push(
      {group, label: 'Create GitHub issue', hint: 'g', run: () => createIssue(sel, 'github')},
      {group, label: 'Create Jira ticket', hint: 't', run: () => createIssue(sel, 'jira')});
    cmds.push({group, label: 'Delete', hint: '⌫⌫', run: () => { armed = sel.id; remove(sel); }});
  }
  cmds.push(
    {group: 'Capture', label: 'New idea', hint: '⌘N', run: newIdea},
    {group: 'Capture', label: 'Paste clipboard as new idea', run: pasteAsIdea},
    {group: 'Capture', label: 'Search', hint: '⌘F', run: () => search.select()},
    ...VIEWS.map(v => ({group: 'Go to', label: VIEW_LABEL[v], run: () => setView(v)})),
    ...['', ...KINDS].map(k => ({group: 'Filter', label: k ? `Only ${k}` : 'All kinds', run: () => { kindFilter = k; render(); }})),
    ...[...new Set(ideas.flatMap(i => i.tags))].map(t => ({group: 'Filter', label: `#${t}`, searchOnly: true, run: () => { tagFilter = t; render(); }})),
    {group: 'Data', label: 'Export…', hint: '⇧⌘E', run: exportIdeas},
    {group: 'Data', label: 'Import…', run: importIdeas},
    {group: 'Data', label: 'Settings…', hint: '⌘,', run: settings},
    ...ideas.map(i => ({group: 'Ideas', label: i.title, hint: i.status, searchOnly: true, run: () => reveal(i, true)})),
  );
  return cmds;
}

/* Keyboard */

const typing = (t: EventTarget | null) => t instanceof HTMLElement && t.matches('input, textarea, select, [contenteditable]');

function move(delta: number) {
  const ids = visible().map(i => i.id);
  if (!ids.length) return;
  const at = ids.indexOf(selected);
  selected = ids[at < 0 ? (delta > 0 ? 0 : ids.length - 1) : Math.max(0, Math.min(ids.length - 1, at + delta))];
  armed = '';
  render();
  list.querySelector('.selected')?.scrollIntoView({block: 'nearest'});
}

document.onkeydown = e => {
  if (document.querySelector('dialog[open]')) return;
  if (e.metaKey && !e.shiftKey && e.key === 'k') { e.preventDefault(); return openPalette(commands()); }
  if (e.metaKey && e.key === 'f') { e.preventDefault(); return search.select(); }
  if (e.metaKey && e.key === 'n') { e.preventDefault(); return newIdea(); }
  if (e.key === 'Escape') {
    if (editing) return resetForm();
    if (typing(e.target)) return (e.target as HTMLElement).blur();
    selected = '';
    armed = '';
    return render();
  }
  if (typing(e.target) || e.metaKey || e.ctrlKey || e.altKey) return;

  const sel = selectedIdea();
  const key = e.key;
  if (key === 'j' || key === 'ArrowDown') move(1);
  else if (key === 'k' || key === 'ArrowUp') move(-1);
  else if (key === 'n' || key === 'c') newIdea();
  else if (key === '/') search.select();
  else if (!sel) return;
  else if (key === 'Enter' || key === 'e') edit(sel);
  else if (key === 'x') setStatus(sel, 'shipped');
  else if (key === 'd') setStatus(sel, 'dropped');
  else if (key === 's') save(sel, {status: STATUSES[(STATUSES.indexOf(sel.status) + 1) % STATUSES.length]});
  else if (key === 'p') save(sel, {pinned: !sel.pinned});
  else if ('0123'.includes(key)) save(sel, {priority: Number(key)});
  else if (key === 'o' && sel.link) act(() => App.OpenLink(sel.link));
  else if (key === 'g' && !sel.issue) createIssue(sel, 'github');
  else if (key === 't' && !sel.issue) createIssue(sel, 'jira');
  else if (key === 'Backspace' || key === 'Delete') remove(sel);
  else return;
  e.preventDefault();
};

search.oninput = () => { selected = ''; render(); };
search.onkeydown = e => {
  if (e.key === 'Escape' && !editing) {
    search.value = '';
    render();
    title.focus();
  }
  if (e.key === 'ArrowDown') { search.blur(); move(1); }
};
tagFilterBtn.onclick = () => { tagFilter = ''; render(); };
$('open-settings').onclick = settings;
$('open-palette').onclick = () => openPalette(commands());

// Links inside rendered notes open in the browser rather than navigating the app's webview.
list.addEventListener('click', e => {
  const a = (e.target as HTMLElement).closest('a');
  if (!a) return;
  e.preventDefault();
  e.stopPropagation();
  BrowserOpenURL(a.href);
}, true);

/* App events */

EventsOn('ideas-changed', () => act(() => refresh()));
EventsOn('open-idea', (id: string) => {
  const idea = ideas.find(i => i.id === id);
  if (idea) reveal(idea, true);
});
EventsOn('menu', (name: string) => {
  const handlers: Record<string, () => unknown> = {
    new: newIdea, palette: () => openPalette(commands()), import: importIdeas, export: exportIdeas, settings,
  };
  handlers[name]?.();
});

window.onblur = () => document.body.classList.add('inactive');
window.onfocus = () => {
  document.body.classList.remove('inactive');
  act(() => refresh(App.Reload));
};

setDraft(0, false);
act(() => refresh());
title.focus();
