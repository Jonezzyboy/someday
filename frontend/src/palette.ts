export type Command = {
  group: string;
  label: string;
  hint?: string;
  // Only listed once the user has typed, so the palette opens on actions rather than every idea.
  searchOnly?: boolean;
  run: () => void;
};

const dialog = document.getElementById('palette') as HTMLDialogElement;
const input = dialog.querySelector('input')!;
const list = dialog.querySelector('ul')!;

let commands: Command[] = [];
let shown: Command[] = [];
let active = 0;

function render() {
  const words = input.value.toLowerCase().split(/\s+/).filter(Boolean);
  shown = commands.filter(c => (!c.searchOnly || words.length) &&
    words.every(w => `${c.group} ${c.label}`.toLowerCase().includes(w)));
  active = Math.min(active, Math.max(shown.length - 1, 0));

  let group = '';
  list.replaceChildren(...shown.flatMap((c, i) => {
    const items: HTMLElement[] = [];
    if (c.group !== group) {
      group = c.group;
      const h = document.createElement('li');
      h.className = 'group';
      h.textContent = group;
      items.push(h);
    }
    const li = document.createElement('li');
    li.className = 'cmd';
    li.role = 'option';
    li.ariaSelected = String(i === active);
    li.textContent = c.label;
    if (c.hint) {
      const kbd = document.createElement('kbd');
      kbd.textContent = c.hint;
      li.append(kbd);
    }
    li.onmousemove = () => { if (active !== i) { active = i; render(); } };
    li.onclick = () => run(i);
    items.push(li);
    return items;
  }));
  if (!shown.length) list.innerHTML = '<li class="empty">No matches</li>';
  list.querySelector('[aria-selected=true]')?.scrollIntoView({block: 'nearest'});
}

function run(i: number) {
  const c = shown[i];
  dialog.close();
  c?.run();
}

input.oninput = () => { active = 0; render(); };
input.onkeydown = e => {
  if (e.key === 'ArrowDown' || (e.ctrlKey && e.key === 'n')) active = Math.min(active + 1, shown.length - 1);
  else if (e.key === 'ArrowUp' || (e.ctrlKey && e.key === 'p')) active = Math.max(active - 1, 0);
  else if (e.key === 'Enter') {
    // Without this the keypress lands on whatever the command focused, e.g. submitting the composer.
    e.preventDefault();
    return run(active);
  }
  else return;
  e.preventDefault();
  render();
};
dialog.onclick = e => { if (e.target === dialog) dialog.close(); };

export function openPalette(next: Command[]) {
  if (dialog.open) return dialog.close();
  commands = next;
  input.value = '';
  active = 0;
  render();
  dialog.showModal();
  input.focus();
}
