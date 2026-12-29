'use strict';

// Таймер лишь обновляет страницу. Срок блокировки проверяет сервер.
const retry = document.getElementById('retry');
const until = Date.now() + Number(retry.dataset.seconds) * 1000;
function tick() {
    const seconds = Math.ceil((until - Date.now()) / 1000);
    if (seconds <= 0) {
        location.replace('/author');
        return;
    }
    const pad = n => String(n).padStart(2, '0');
    retry.textContent = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60].map(pad).join(':');
    setTimeout(tick, 1000);
}
tick();
