// Administration Kizuna. Le jeton reste en mémoire : il disparaît avec l'onglet, et
// aucun cookie n'est utilisé, donc aucune requête inter-site ne peut être authentifiée.
let token = null, me = null;
const $ = (s) => document.querySelector(s);
const main = $('main');

// Tout texte passe par textContent : aucune donnée ne peut injecter de HTML.
function el(tag, props = {}, ...kids) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) k.startsWith('on') ? n.addEventListener(k.slice(2), v) : v != null && (k in n ? (n[k] = v) : n.setAttribute(k, v));
  n.append(...kids.flat().filter((x) => x != null).map((x) => (x instanceof Node ? x : String(x))));
  return n;
}
let toastTimer;
function toast(msg) { $('#toast').textContent = msg; clearTimeout(toastTimer); toastTimer = setTimeout(() => ($('#toast').textContent = ''), 6000); }

async function api(method, path, body) {
  const r = await fetch('/api/v1' + path, { method, headers: { ...(token && { Authorization: 'Bearer ' + token }), ...(body && { 'Content-Type': 'application/json' }) }, body: body && JSON.stringify(body) });
  const j = r.status === 204 ? null : await r.json().catch(() => null);
  if (r.ok) return j;
  if (r.status === 401 && token) { signOut(); throw new Error('Session expirée, reconnectez-vous.'); }
  const e = j?.error ?? { message: 'Erreur ' + r.status };
  throw new Error([e.message, ...Object.entries(e.fields ?? {}).map(([k, v]) => `${k} : ${v}`)].join('\n'));
}
const act = (fn) => async (ev) => { const b = ev.currentTarget; b.disabled = true; try { await fn(); } catch (e) { toast(e.message); } finally { b.disabled = false; } };
const date = (s) => (s ? new Date(s).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' }) : '');

function table(cols, rows, empty) {
  if (!rows.length) return el('div', { className: 'scroll' }, el('p', { className: 'empty' }, empty));
  return el('div', { className: 'scroll' }, el('table', {}, el('thead', {}, el('tr', {}, cols.map(([h]) => el('th', { scope: 'col' }, h)))),
    el('tbody', {}, rows.map((r) => el('tr', {}, cols.map(([, f, c]) => el('td', { className: c ?? '' }, f(r) ?? '')))))));
}
function dialog(title, content, onOk, ok = 'Valider') {
  const err = el('pre', { className: 'err', role: 'alert' });
  const d = el('dialog', { 'aria-label': title }, el('h1', {}, title), content, err, el('div', { className: 'bar' },
    el('button', { className: 'primary', onclick: async () => { try { await onOk(); d.close(); route(); } catch (e) { err.textContent = e.message; } } }, ok), el('button', { onclick: () => d.close() }, 'Annuler')));
  d.addEventListener('close', () => d.remove());
  document.body.append(d); d.showModal();
}

const statuses = { draft: 'Brouillon', review: 'En relecture', approved: 'Approuvée', published: 'Publiée', archived: 'Archivée' };
const steps = {
  draft: [['review', 'Envoyer en relecture', 'content.write'], ['archived', 'Archiver', 'content.write']], review: [['approved', 'Approuver', 'content.review'], ['draft', 'Renvoyer', 'content.review']],
  approved: [['published', 'Publier', 'content.publish'], ['draft', 'Reprendre', 'content.publish']], published: [['archived', 'Retirer', 'content.publish']], archived: [['draft', 'Rouvrir', 'content.write']],
};
const can = (p) => me.permissions.includes(p);
const blank = { format: 'multiple_choice', difficulty: 2, category: 'shonen', work: null, solution: { correct: 'a' }, media: [], tags: [],
  translations: { fr: { prompt: '', explanation: '', labels: { a: '', b: '', c: '', d: '' } }, en: { prompt: '', explanation: '', labels: { a: '', b: '', c: '', d: '' } } } };

function editor(q) {
  const keep = q ? Object.fromEntries(Object.keys(blank).map((k) => [k, q[k]])) : blank;
  const t = el('textarea', { value: JSON.stringify(keep, null, 2), 'aria-label': 'Question au format JSON', spellcheck: false });
  dialog(q ? 'Modifier le brouillon' : 'Nouvelle question', t, () => api(q ? 'PUT' : 'POST', '/admin/questions' + (q ? '/' + q.id : ''), JSON.parse(t.value)), 'Enregistrer');
}
function importer() {
  const f = el('input', { type: 'file', accept: 'application/json', 'aria-label': 'Fichier JSON' });
  dialog('Importer un lot', el('div', {}, el('p', {}, 'Fichier JSON de la forme {"questions": [...]}, 500 au maximum. Tout arrive en brouillon.'), f), async () => {
    if (!f.files[0]) throw new Error('Choisissez un fichier.');
    const r = await api('POST', '/admin/questions/import', { questions: JSON.parse(await f.files[0].text()).questions });
    toast(`${r.created.length} créées, ${r.errors.length} refusées`);
    if (r.errors.length) throw new Error(r.errors.map((e) => `Ligne ${e.row + 1} : ${e.code} ${JSON.stringify(e.fields ?? {})}`).join('\n'));
  }, 'Importer');
}
const filter = { status: '', q: '' };
async function questions(cursor = '') {
  const reviewer = !can('content.write');
  const d = await api('GET', reviewer ? '/admin/review-queue?limit=50' : `/admin/questions?limit=50&status=${filter.status}&q=${encodeURIComponent(filter.q)}&cursor=${cursor}`);
  const status = el('select', { 'aria-label': 'Statut', onchange: (e) => { filter.status = e.target.value; route(); } }, el('option', { value: '' }, 'Tous les statuts'), Object.entries(statuses).map(([v, l]) => el('option', { value: v, selected: filter.status === v }, l)));
  const search = el('input', { type: 'search', placeholder: 'Chercher dans l’énoncé', value: filter.q, 'aria-label': 'Recherche', onchange: (e) => { filter.q = e.target.value; route(); } });
  return [el('h1', {}, reviewer ? 'Questions à relire' : 'Questions'),
    !reviewer && el('div', { className: 'bar' }, status, search, el('button', { className: 'primary', onclick: () => editor() }, 'Nouvelle question'), el('button', { onclick: importer }, 'Importer')),
    table([['Énoncé', (q) => [el('div', {}, q.translations.fr.prompt), el('small', {}, q.translations.en.prompt)]], ['Format', (q) => q.format], ['Niveau', (q) => q.difficulty], ['Catégorie', (q) => q.category], ['Statut', (q) => statuses[q.status]],
      ['Réussite', (q) => (q.served_count ? Math.round((100 * q.correct_count) / q.served_count) + ' % sur ' + q.served_count : 'Jamais posée')],
      ['Actions', (q) => [q.status === 'draft' && can('content.write') && el('button', { onclick: () => editor(q) }, 'Modifier'),
        steps[q.status].filter(([, , p]) => can(p)).map(([to, l]) => el('button', { onclick: act(async () => { await api('POST', `/admin/questions/${q.id}/transition`, { to }); route(); }) }, l))].flat().filter(Boolean), 'act']],
    d.items, 'Aucune question ici.'), d.next_cursor && el('button', { onclick: act(async () => main.replaceChildren(...(await questions(d.next_cursor)).filter(Boolean))) }, 'Page suivante')];
}
async function quality() {
  const issue = { almost_always_wrong: 'Presque toujours fausse', too_easy: 'Trop facile pour son niveau', reported: 'Signalée' };
  return [el('h1', {}, 'Questions à vérifier'), table([['Énoncé', (q) => q.prompt], ['Problème', (q) => issue[q.issue]], ['Niveau', (q) => q.difficulty], ['Réussite', (q) => Math.round(q.success_rate * 100) + ' %'], ['Posée', (q) => q.served_count], ['Signalements', (q) => q.open_reports]], (await api('GET', '/admin/questions/quality')).items, 'Rien à signaler.')];
}
async function stats() {
  const s = await api('GET', '/admin/stats'); const pc = (x) => (x == null ? 'n/d' : Math.round(x * 100) + ' %');
  const k = [['Comptes', s.users], ['Inscriptions, 7 j', s.registrations_7d], ['Actifs, 24 h', s.active_24h], ['Actifs, 7 j', s.active_7d], ['Parties, 7 j', s.sessions_7d], ['Parties terminées', pc(s.completion_rate_7d)], ['Bonnes réponses', pc(s.accuracy_7d)], ['Duels, 7 j', s.duels_7d], ['Duels abandonnés', pc(s.duel_abandon_rate_7d)], ['Signalements ouverts', s.open_reports], ['Connectés (cette instance)', s.realtime_this_instance.users]];
  return [el('h1', {}, 'Vue d’ensemble'), el('div', { className: 'kpis' }, k.map(([l, v]) => el('div', {}, el('b', {}, v ?? 0), el('span', {}, l)))),
    table([['Jour', (d) => d.day], ['Parties', (d) => d.sessions], ['Joueurs', (d) => d.players]], s.daily, 'Aucune partie sur les 7 derniers jours.')];
}
let userQuery = '';
async function users() {
  const suspend = (u) => {
    const days = el('input', { type: 'number', min: 0, value: 3 }), reason = el('input', { required: true });
    dialog(`Suspendre ${u.username}`, el('div', { className: 'bar' }, el('label', {}, 'Jours (0 = indéterminé)', days), el('label', {}, 'Motif', reason)), () => api('POST', `/admin/users/${u.id}/suspend`, { days: +days.value, reason: reason.value }), 'Suspendre');
  };
  const roles = (u) => {
    const boxes = ['super_admin', 'administrator', 'content_manager', 'content_reviewer', 'moderator', 'support_agent', 'analytics_viewer'].map((r) => el('label', {}, el('span', {}, el('input', { type: 'checkbox', value: r, checked: u.roles.includes(r) }), ' ' + r)));
    dialog(`Rôles de ${u.username}`, el('div', {}, boxes), () => api('PUT', `/admin/users/${u.id}/roles`, { roles: boxes.map((b) => b.querySelector('input')).filter((i) => i.checked).map((i) => i.value) }));
  };
  const d = await api('GET', '/admin/users?q=' + encodeURIComponent(userQuery));
  return [el('h1', {}, 'Comptes'), el('div', { className: 'bar' }, el('input', { type: 'search', placeholder: 'Pseudo, adresse exacte ou identifiant', value: userQuery, 'aria-label': 'Recherche', onchange: (e) => { userQuery = e.target.value; route(); } })),
    table([['Pseudo', (u) => u.username], ['Adresse', (u) => u.email + (u.email_verified ? '' : ' (non vérifiée)')], ['Statut', (u) => (u.status === 'suspended' ? `Suspendu ${u.suspended_until ? 'jusqu’au ' + date(u.suspended_until) : ''}` : 'Actif')], ['Niveau', (u) => u.level], ['Cote', (u) => u.rating], ['Rôles', (u) => u.roles.join(', ')], ['Inscription', (u) => date(u.created_at)],
      ['Actions', (u) => [can('users.suspend') && (u.status === 'suspended' ? el('button', { onclick: act(async () => { await api('POST', `/admin/users/${u.id}/unsuspend`); route(); }) }, 'Lever') : el('button', { onclick: () => suspend(u) }, 'Suspendre')), can('roles.grant') && el('button', { onclick: () => roles(u) }, 'Rôles')].filter(Boolean), 'act']], d.items, 'Aucun compte trouvé.')];
}
async function reports() {
  const close = (r, status) => { const t = el('input', { 'aria-label': 'Décision' }); dialog(status === 'resolved' ? 'Clore le signalement' : 'Rejeter le signalement', el('label', {}, 'Décision', t), () => api('POST', `/admin/reports/${r.id}/resolve`, { status, resolution: t.value })); };
  const [d, s] = await Promise.all([api('GET', '/admin/reports'), api('GET', '/admin/signals')]);
  return [el('h1', {}, 'Signalements ouverts'), table([['Cible', (r) => r.target ?? r.target_id], ['Type', (r) => (r.target_type === 'user' ? 'Joueur' : 'Question')], ['Motif', (r) => r.reason], ['Note', (r) => r.note], ['Par', (r) => r.reporter ?? 'Compte supprimé'], ['Reçu', (r) => date(r.created_at)], ['Actions', (r) => [el('button', { onclick: () => close(r, 'resolved') }, 'Clore'), el('button', { onclick: () => close(r, 'dismissed') }, 'Rejeter')], 'act']], d.items, 'Aucun signalement en attente.'),
    el('h1', {}, 'Activité inhabituelle'), el('p', {}, 'Indices à examiner. Aucun ne prouve une triche à lui seul.'), table([['Joueur', (x) => x.username], ['Signal', (x) => x.kind], ['Total', (x) => x.total], ['Détail', (x) => el('pre', {}, JSON.stringify(x.data))], ['Date', (x) => date(x.created_at)]], s.items, 'Aucun signal.')];
}
async function settings() {
  const edit = (s) => { const t = el('textarea', { value: JSON.stringify(s.value, null, 2), 'aria-label': s.key }); dialog(s.key, t, () => api('PUT', '/admin/settings/' + s.key, { value: JSON.parse(t.value) }), 'Enregistrer'); };
  return [el('h1', {}, 'Réglages'), table([['Clé', (s) => s.key], ['Valeur', (s) => el('pre', {}, JSON.stringify(s.value, null, 1))], ['Modifié', (s) => date(s.updated_at)], ['Actions', (s) => el('button', { onclick: () => edit(s) }, 'Modifier'), 'act']], (await api('GET', '/admin/settings')).items, '')];
}
async function audit() {
  return [el('h1', {}, 'Journal d’audit'), table([['Date', (a) => date(a.created_at)], ['Auteur', (a) => a.actor ?? 'Système'], ['Action', (a) => a.action], ['Cible', (a) => `${a.target_type} ${a.target_id}`], ['Détail', (a) => el('pre', {}, JSON.stringify(a.data))]], (await api('GET', '/admin/audit')).items, 'Journal vide.')];
}
const pages = { stats: ['Vue d’ensemble', 'stats.read', stats], questions: ['Questions', ['content.write', 'content.review'], questions], quality: ['Qualité', 'content.write', quality], users: ['Comptes', 'users.read', users], reports: ['Signalements', 'reports.handle', reports], settings: ['Réglages', 'settings.write', settings], audit: ['Audit', 'audit.read', audit] };
const allowed = () => Object.entries(pages).filter(([, [, p]]) => [p].flat().some(can));

async function route() {
  if (!me) return login();
  const open = allowed(); const key = open.some(([k]) => '#' + k === location.hash) ? location.hash.slice(1) : open[0]?.[0];
  $('nav').replaceChildren(...open.map(([k, [l]]) => el('a', { href: '#' + k, ...(k === key && { 'aria-current': 'page' }) }, l)));
  if (!key) return main.replaceChildren(el('p', { className: 'empty' }, 'Ce compte n’a aucun droit d’administration.'));
  main.replaceChildren(el('p', { className: 'empty' }, 'Chargement…'));
  try { main.replaceChildren(...(await pages[key][2]()).filter(Boolean)); } catch (e) { main.replaceChildren(el('p', { className: 'empty err' }, e.message), el('button', { onclick: route }, 'Réessayer')); }
}
function signOut() { token = me = null; $('header').hidden = true; login(); }
function login() {
  const email = el('input', { type: 'email', required: true, autocomplete: 'username' }), pw = el('input', { type: 'password', required: true, autocomplete: 'current-password' }), err = el('p', { className: 'err', role: 'alert' });
  main.replaceChildren(el('form', { className: 'login', onsubmit: async (e) => { e.preventDefault(); err.textContent = ''; try { const r = await api('POST', '/auth/login', { email: email.value, password: pw.value, platform: 'web', device_name: 'Administration' }); token = r.tokens.access_token; me = r.profile; $('#who').textContent = me.username; $('header').hidden = false; route(); } catch (x) { err.textContent = x.message; } } },
    el('h1', {}, '絆 Kizuna, administration'), el('label', {}, 'Adresse', email), el('label', {}, 'Mot de passe', pw), el('button', { className: 'primary' }, 'Se connecter'), err));
}
$('#logout').addEventListener('click', async () => { await api('POST', '/auth/logout').catch(() => {}); signOut(); });
addEventListener('hashchange', route);
login();
