'use strict';

const $ = id => document.getElementById(id);
const results = $('container-main');
const help = results.firstElementChild.cloneNode(true);
const mobile = matchMedia('(max-width: 768px)');
const menu = $('units-menu');
const toggle = $('units-toggle');
const filter = $('filter-units');
const search = $('search');
const buttons = [...menu.querySelectorAll('.button-el')];
let timer, controller, lastGroups, selected;
const normalize = s => s.toLowerCase().trim().replace(/\s+/g,' ').replaceAll('ё','е');

function element(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined) node.textContent = text;
    return node;
}

function filterMenu() {
    const term = normalize(filter.value);
    let count = 0;
    for (const button of buttons) {
        button.hidden = !normalize(button.textContent).includes(term);
        if (!button.hidden) count++;
    }
    $('no-units').hidden = count > 0;
    $('btn-list').scrollTop = 0;
}

function setOpen(open) {
    menu.hidden = !open;
    toggle.setAttribute('aria-expanded', String(open));
    if (open) {
        filter.value = '';
        filterMenu();
        filter.focus({preventScroll:true});
    }
}
toggle.onclick = () => setOpen(menu.hidden);
filter.oninput = filterMenu;
menu.onkeydown = event => {
    if (event.key === 'Escape') { setOpen(false); toggle.focus(); }
    if (event.key === 'Enter' && event.target === filter) buttons.find(b => !b.hidden)?.click();
};
$('btn-list').onclick = event => {
    const button = event.target.closest('button');
    if (!button) return;
    selected = button.textContent.trim();
    search.value = '';
    setOpen(false);
    toggle.focus({preventScroll:true});
    load(new URLSearchParams({unit_id: button.dataset.id}));
};
document.addEventListener('click', event => {
    if (!menu.hidden && !menu.contains(event.target) && event.target !== toggle) setOpen(false);
});

function mailLinks(parent, value) {
    value.trim().split(/[\s,;]+/).filter(Boolean).forEach((email, i) => {
        if (i) parent.append(element('br'));
        const a = element('a','',email);
        a.href = 'mailto:' + encodeURIComponent(email).replace('%40','@');
        const icon = element('img');
        icon.src = '/static/img/mail.png';
        icon.alt = '';
        a.prepend(icon);
        parent.append(a);
    });
}

function externalCell(phones) {
    const box = element('div','external-numbers');
    const list = element('div','external-list');
    for (const phone of phones) {
        const label = element(phone.dial ? 'a' : 'span','external-phone',phone.label);
        if (phone.dial) label.href = 'tel:' + phone.dial;
        const line = element('div','external-line');
        line.append(label);
        list.append(line);
    }
    if (!phones.length) list.append(element('span','phone-empty','—'));
    box.append(list);
    return box;
}

function rowFor(e) {
    const row = element('div','container-row');
    if (e.parent === 'yes') row.classList.add('parent');
    if (e.parent === 'last') row.classList.add('last_parent');
    function cell(cls, text) {
        const node = element('div','cont-el ' + cls);
        const p = element('p');
        if (cls === 'email' && text) mailLinks(p,text);
        else p.textContent = text || '—';
        node.append(p);
        return node;
    }
    const job = cell('job-title',e.job_title);
    const email = cell('email',e.email);
    const fio = cell('fio',e.fio);
    const internal = cell('internal-number',e.short_num);
    if (mobile.matches) {
        const details = element('div','cont-info-1');
        const links = element('div','cont-info-2');
        details.append(fio,job);
        internal.prepend(element('span','internal-label','Добавочный номер'));
        links.append(internal,email);
        row.append(details,links);
    } else row.append(job,internal,fio,email);
    row.append(cell('cabinet',e.cabinet));
    return row;
}

function draw() {
    $('info-title').textContent = mobile.matches ? 'ФИО и должность' : 'ФИО';
    $('contact-title').textContent = mobile.matches ? 'Контакты' : 'Номер телефона';
    if (!lastGroups) return;
    const fragment = document.createDocumentFragment();
    for (const {unit, employees, phones, phone_runs: runs} of lastGroups) {
        const title = element('div','unit-title');
        title.append(element('div','',unit.label));
        if (unit.email) {
            const mail = element('div','contact');
            mailLinks(mail,unit.email);
            title.append(mail);
        }
        fragment.append(title);
        if (!employees.length) {
            const external = externalCell(phones);
            external.prepend(element('span','external-label','Внешний телефон'));
            title.append(external);
            if (!phones.length && !unit.email) fragment.append(element('p','hint','В подразделении пока нет контактов.'));
            continue;
        }
        let offset = 0;
        for (const run of runs) {
            const group = element('div','unit-rows');
            const external = externalCell(run.phones);
            if (mobile.matches) external.prepend(element('span','external-label','Внешний телефон'));
            const staff = element('div','staff-rows');
            for (const e of employees.slice(offset,offset+run.count)) staff.append(rowFor(e));
            offset += run.count;
            group.append(external,staff);
            fragment.append(group);
        }
    }
    if (!lastGroups.length) fragment.append(element('p','hint',selected ? 'Подразделение недоступно. Обновите страницу.' : 'Ничего не найдено.'));
    results.replaceChildren(fragment);
}
mobile.onchange = draw;
draw();

function cancel() {
    clearTimeout(timer);
    controller?.abort();
    lastGroups = null;
}
async function load(params) {
    cancel();
    const current = new AbortController();
    controller = current;
    results.textContent = 'Загрузка…';
    try {
        const response = await fetch('/search?' + params, {signal:current.signal});
        if (!response.ok) throw new Error();
        const data = await response.json();
        if (current.signal.aborted) return;
        lastGroups = data;
        draw();
    } catch {
        if (current.signal.aborted) return;
        const retry = element('button','dropdown-toggle','Повторить');
        retry.onclick = () => load(params);
        results.replaceChildren(element('p','hint','Не удалось получить данные.'),retry);
    }
}
search.oninput = () => {
    cancel();
    setOpen(false);
    selected = '';
    const q = search.value.trim();
    if (!q) return results.replaceChildren(help.cloneNode(true));
    results.textContent = 'Поиск…';
    timer = setTimeout(() => load(new URLSearchParams({q})),230);
};
search.onkeydown = event => {
    if (event.key === 'Escape') {search.value = ''; search.oninput();}
};
$('download-button').onclick = async function () {
    const title = this.textContent;
    this.disabled = true;
    this.textContent = 'Подготовка…';
    try {
        const response = await fetch('/download-excel');
        if (!response.ok) throw new Error();
        const link = element('a');
        link.href = URL.createObjectURL(await response.blob());
        link.download = 'Phonebook.xlsx';
        document.body.append(link);
        link.click();
        link.remove();
        setTimeout(() => URL.revokeObjectURL(link.href),30000);
    } catch {alert('Не удалось скачать справочник. Повторите попытку.');}
    finally {this.disabled = false; this.textContent = title;}
};
window.addEventListener('scroll', () => $('header').classList.toggle('blurred',scrollY > 10), {passive:true});
