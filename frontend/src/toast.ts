const host = document.getElementById('toasts')!;
const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)');

export function toast(message: string, kind: 'info' | 'error' = 'info') {
  const el = document.createElement('div');
  el.className = `toast ${kind}`;
  el.role = kind === 'error' ? 'alert' : 'status';
  el.textContent = message;
  host.append(el);
  setTimeout(async () => {
    if (!reduceMotion.matches) {
      await el.animate([{opacity: 1}, {opacity: 0, transform: 'translateY(4px)'}],
        {duration: 150, easing: 'ease-out', fill: 'forwards'}).finished;
    }
    el.remove();
  }, kind === 'error' ? 6000 : 3000);
}
