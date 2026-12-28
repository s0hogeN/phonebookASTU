'use strict';

const $ = id => document.getElementById(id);
const dialog = $('editor');
const form = $('edit-form');
const csrf = $('logout').elements.csrf;
const normalize = value => String(value).trim().replace(/\s+/g,' ').toLowerCase();
const staffFields = [
    ['fio','ФИО или название службы'],['unit','Подразделение'],['job_title','Должность'],
    ['short_num','Короткий номер'],['cabinet','Кабинет'],['email','Электронная почта'],
    ['unit_general','Головное подразделение'],['serialnum','Порядок в списке'],['parent','Выделение строки']
];
const unitFields = [
    ['label','Название подразделения'],['serialnum','Порядок в списке'],['visible','Показ в меню'],
    ['email','Электронная почта'],['phone','Телефон']
];
const pageSize = 40;
let staff = [], units = [], labels = new Map(), employeeMode = true, page = 0;
let edit, busy = false, notification;
const orphan = e => !labels.has(normalize(e.unit));

function node(tag,text,cls) {
    const n = document.createElement(tag);
    if (text !== undefined) n.textContent = text;
    if (cls) n.className = cls;
    return n;
}
function notice(text,warning=false) {
    clearTimeout(notification);
    $('message').textContent = text;
    $('message').hidden = !text;
    $('message').classList.toggle('warn',warning);
    if (!warning) notification = setTimeout(() => $('message').hidden=true,5000);
}
async function request(path, method='GET', data, version) {
    const headers = {Accept:'application/json','X-CSRF-Token':csrf.value};
    if (data) headers['Content-Type']='application/json';
    if (version) headers['X-Record-Version']=version;
    const r = await fetch(path,{method,headers,body:JSON.stringify(data)});
    if (r.status===401 || r.status===403) {
        if (dialog.open) $('relogin').hidden=false;
        else location.replace('/author');
        throw new Error('Войдите в новой вкладке и повторите действие здесь.');
    }
    if (!r.ok) {
        if ([400,409,422,503].includes(r.status)) throw new Error(await r.text());
        throw new Error('Не удалось выполнить запрос. Обновите список для проверки.');
    }
    return r.status===204 ? null : r.json();
}

function setFilter() {
    const select = $('filter');
    const before = select.value;
    select.replaceChildren(new Option('Все подразделения',''));
    if (employeeMode) {
        select.add(new Option('Без совпадения в списке','missing'));
        for (const u of units) select.add(new Option(u.label,String(u.id)));
    } else {
        select.add(new Option('Видимые в меню','1'));
        select.add(new Option('Скрытые в меню','0'));
    }
    select.value = before;
    if (select.selectedIndex<0) select.selectedIndex=0;
}

async function refresh(message='') {
    if (busy) return;
    busy=true;
    $('add').disabled=$('reload').disabled=true;
    try {
        const [newUnits,newStaff] = await Promise.all([request('/api/units'),request('/api/employees')]);
        units=newUnits;
        staff=newStaff;
        labels=new Map(units.map(u=>[normalize(u.label),u]));
        setFilter();
        render();
        $('add').disabled=false;
        notice(message);
    } catch {
        $('count').textContent='Список не обновлён';
        notice((message ? message+' ' : '')+'Не удалось загрузить данные. Нажмите «Обновить».',true);
    } finally {busy=false; $('reload').disabled=false;}
}

function render() {
    const filter=$('filter').value;
    const terms=normalize($('search').value).split(' ').filter(Boolean);
    const all=employeeMode?staff:units;
    const fields=employeeMode?staffFields:unitFields;
    const rows=all.filter(row=>{
        if (filter && (employeeMode ? (filter==='missing' ? !orphan(row) : String(labels.get(normalize(row.unit))?.id)!==filter) : String(row.visible)!==filter)) return false;
        const text=normalize([row.id,...fields.map(([name])=>row[name])].join(' '));
        return terms.every(t=>text.includes(t));
    });
    const pages=Math.max(1,Math.ceil(rows.length/pageSize));
    page=Math.min(page,pages-1);
    $('count').textContent='Записей: '+rows.length+' из '+all.length;
    const missing=staff.filter(orphan).length;
    $('warning').textContent=employeeMode && missing ? 'Без совпадения с подразделением: '+missing : '';
    $('pages').hidden=pages===1;
    $('page').textContent=(page+1)+' / '+pages;
    $('prev').disabled=page===0;
    $('next').disabled=page===pages-1;
    $('empty').hidden=!!rows.length;
    const columns=employeeMode ? ['Сотрудник','Подразделение','Должность','Номер и кабинет','Почта','Действия'] :
        ['Подразделение','Порядок','В меню','Телефон','Почта','Действия'];
    $('columns').replaceChildren(...columns.map(c=>node('th',c)));
    const body=document.createDocumentFragment();
    for (const row of rows.slice(page*pageSize,(page+1)*pageSize)) {
        const tr=node('tr');
        tr.dataset.id=row.id;
        function cell(text,extra,cls) {
            const td=node('td',text === ''?'—':text,cls);
            td.dataset.label=columns[tr.children.length];
            if (extra) td.append(node('small',extra));
            tr.append(td);
            return td;
        }
        if (employeeMode) {
            cell(row.fio,'ID '+row.id+' · Порядок '+row.serialnum);
            cell(row.unit,orphan(row)?'Проверьте подразделение':row.unit_general,orphan(row)?'warn':'');
            cell(row.job_title,row.parent==='yes'?'Руководитель':row.parent==='last'?'Конец группы':'');
            cell(row.short_num,row.cabinet?'Каб. '+row.cabinet:'');
        } else {
            cell(row.label,'ID '+row.id);
            cell(row.serialnum);
            cell(row.visible===1?'Да':'Нет');
            cell(row.phone);
        }
        cell(row.email);
        const actions=cell(undefined);
        for (const remove of [false,true]) {
            const btn=node('button',remove?'Удалить':'Изменить',remove?'danger':'edit');
            btn.onclick=()=>openForm(row,remove);
            actions.append(btn);
        }
        body.append(tr);
    }
    $('rows').replaceChildren(body);
}

function fieldFor(name,title,value) {
    const wide=!['serialnum','parent','visible','short_num','cabinet'].includes(name);
    const label=node('label',title,wide?'wide':'');
    let input=node('input');
    if (name==='unit' || name==='parent' || name==='visible') {
        input=node('select');
        if (name==='unit') {
            input.add(new Option('Выберите подразделение',''));
            for (const u of units) input.add(new Option(u.label,u.label));
            value=labels.get(normalize(value))?.label || '';
        } else if (name==='visible') {
            input.add(new Option('Показывать','1'));
            input.add(new Option('Скрыть','0'));
        } else {
            for (const [k,v] of [['no','Обычная строка'],['yes','Руководитель'],['last','Конец группы']]) input.add(new Option(v,k));
            if (!['no','yes','last'].includes(value)) input.add(new Option(value||'Без выделения',value));
        }
    } else if (name==='serialnum') {
        input.type='number'; input.step='1'; input.min='-2147483648'; input.max='2147483647';
    } else if (name==='unit_general') input.setAttribute('list','unit-options');
    input.name=name;
    input.required=['unit','serialnum','visible','label'].includes(name);
    input.value=String(value);
    label.append(input);
    return label;
}
function openForm(record=null,remove=false) {
    if (busy) return;
    edit={record,remove,employeeMode};
    const what=employeeMode?'сотрудника':'подразделение';
    $('edit-title').textContent=(remove?'Удалить ':record?'Изменить ':'Добавить ')+what+(remove?'?':'');
    $('edit-error').hidden=$('relogin').hidden=true;
    $('save').textContent=remove?'Удалить':'Сохранить';
    $('fields').replaceChildren();
    if (remove) {
        $('tip').textContent=(record.fio||record.label||record.job_title||'Запись')+' · ID '+record.id+'. Отменить удаление нельзя.';
    } else {
        const defaults={serialnum:0,visible:1,parent:'no'};
        const fields=employeeMode?staffFields:unitFields;
        for (const [name,title] of fields) $('fields').append(fieldFor(name,title,record?.[name]??defaults[name]??''));
        const options=node('datalist');
        options.id='unit-options';
        for(const u of units) options.append(new Option(u.label,u.label));
        $('fields').append(options);
        $('tip').textContent=employeeMode?'Несколько номеров или адресов указывайте через пробел.':'При переименовании обновятся ссылки у сотрудников. Видимость управляет только меню.';
        edit.initial=Object.fromEntries(new FormData(form));
    }
    dialog.showModal();
    if (remove) $('cancel').focus();
}
function payload() {
    const values=Object.fromEntries(new FormData(form));
    for (const key of ['serialnum','visible']) if (key in values) values[key]=Number(values[key]);
    if (edit.record) {
        for (const k of Object.keys(values)) {
            if (k!=='unit' && String(values[k])===edit.initial[k]) values[k]=edit.record[k];
        }
        values.version=edit.record.version;
    }
    return values;
}
form.onsubmit=async event=>{
    event.preventDefault();
    if ($('save').disabled) return;
    const {record,remove,employeeMode:emp}=edit;
    const data=remove?undefined:payload();
    const base=emp?'/api/employees':'/api/units';
    const path=remove?(emp?base+'/empdel':base+'del'):record?base+(emp?'/empup':'/unitsup'):base;
    $('save').disabled=$('cancel').disabled=true;
    for (const input of $('fields').querySelectorAll('input,select')) input.disabled=true;
    $('edit-error').hidden=true;
    try {
        if (!$('relogin').hidden) csrf.value=(await request('/admin/session')).csrf;
        await request(path+(record?'?id='+record.id:''),remove?'DELETE':record?'PUT':'POST',data,record?.version);
        dialog.close();
        await refresh(remove?'Запись удалена.':'Изменения сохранены.');
    } catch (error) {
        $('edit-error').textContent=error instanceof TypeError?'Ошибка связи. Обновите список перед повторной отправкой.':error.message;
        $('edit-error').hidden=false;
    } finally {
        for (const input of $('fields').querySelectorAll('input,select')) input.disabled=false;
        $('save').disabled=$('cancel').disabled=false;
    }
};
function switchMode(emp) {
    employeeMode=emp;
    $('emp-edit').setAttribute('aria-pressed',String(emp));
    $('units-edit').setAttribute('aria-pressed',String(!emp));
    $('add').textContent=emp?'Добавить сотрудника':'Добавить подразделение';
    $('filter').value='';
    setFilter();
    $('reset').click();
}
$('emp-edit').onclick=()=>switchMode(true);
$('units-edit').onclick=()=>switchMode(false);
$('search').oninput=$('filter').onchange=()=>{page=0; render();};
$('reset').onclick=()=>{$('search').value=$('filter').value=''; page=0; render();};
$('reload').onclick=()=>refresh();
$('add').onclick=()=>openForm();
$('prev').onclick=()=>{page--;render();window.scrollTo(0,0);};
$('next').onclick=()=>{page++;render();window.scrollTo(0,0);};
$('cancel').onclick=()=>dialog.close();
dialog.oncancel=e=>{if ($('save').disabled) e.preventDefault();};
window.addEventListener('pageshow',e=>{if (e.persisted) location.reload();});
refresh();
