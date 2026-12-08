let toastHideTimer: number | null = null;

export function showToast(msg: string) {
  let el = document.getElementById('galaxie-toast');
  if (!el) {
    el = document.createElement('div');
    el.id = 'galaxie-toast';
    el.className = 'galaxie-toast';
    document.body.appendChild(el);
  }
  el.textContent = msg;
  el.classList.add('show');
  if (toastHideTimer) window.clearTimeout(toastHideTimer);
  toastHideTimer = window.setTimeout(() => el?.classList.remove('show'), 2200);
}
