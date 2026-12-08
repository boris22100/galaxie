import { escapeHtml } from '../utils/format';

export const modalOverlay = document.getElementById('modal-overlay')!;
export const modalTitle = document.getElementById('modal-title')!;
export const modalBody = document.getElementById('modal-body')!;
export const modalActions = document.getElementById('modal-actions')!;

export function closeModal() {
  modalOverlay.classList.add('hidden');
  modalBody.innerHTML = '';
  modalActions.innerHTML = '';
}

export function openConfirmModal(message: string, onConfirm: () => Promise<void> | void) {
  modalTitle.textContent = 'CONFIRMATION';
  modalBody.innerHTML = `<div class="list-title">${escapeHtml(message)}</div>`;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">CONFIRMER</button>
  `;
  modalOverlay.classList.remove('hidden');
  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    await onConfirm();
    closeModal();
  });
}
