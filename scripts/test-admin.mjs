// Essaie l'administration dans un vrai navigateur (Chrome ou Edge, sans fenêtre, profil jetable), sans dépendance.
//   KIZUNA_ADMIN_FILE : fichier contenant email=... et password=... d'un compte super_admin de test
//   node scripts/test-admin.mjs [dossier des captures]
import { spawn } from 'node:child_process';
import { existsSync, mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const base = process.env.KIZUNA_URL ?? 'http://localhost:8080';
if (!/^http:\/\/(localhost|127\.0\.0\.1)[:/]/.test(base + '/')) throw new Error('Ce test écrit des données : serveur local seulement.');
const account = Object.fromEntries(readFileSync(process.env.KIZUNA_ADMIN_FILE ?? '.local/test-admin.txt', 'utf8').trim().split(/\r?\n/).map((l) => l.split(/=(.*)/s)));
const shots = process.argv[2] ?? '.local/admin-shots';
mkdirSync(shots, { recursive: true });
const exe = [process.env.BROWSER_EXE, 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe', 'C:/Program Files/Google/Chrome/Application/chrome.exe', '/usr/bin/google-chrome', '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'].find((p) => p && existsSync(p));
const profile = mkdtempSync(join(tmpdir(), 'kizuna-admin-'));
const browser = spawn(exe, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`, '--no-first-run', '--window-size=1280,900', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
const problems = [];
let failed = null;

try {
  const port = await new Promise((ok, ko) => {
    let log = '';
    browser.stderr.on('data', (d) => { log += d; const m = log.match(/ws:\/\/127\.0\.0\.1:(\d+)/); if (m) ok(m[1]); });
    setTimeout(() => ko(new Error('Le navigateur ne démarre pas.')), 20_000);
  });
  const page = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find((t) => t.type === 'page');
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((ok) => ws.addEventListener('open', ok, { once: true }));
  const waiting = new Map();
  let n = 0;
  ws.addEventListener('message', ({ data }) => {
    const m = JSON.parse(data);
    if (m.id) { waiting.get(m.id)(m); waiting.delete(m.id); }
    if (m.method === 'Runtime.exceptionThrown') problems.push(m.params.exceptionDetails.exception?.description ?? m.params.exceptionDetails.text);
    if (m.method === 'Log.entryAdded' && m.params.entry.level === 'error') problems.push(`${m.params.entry.text} ${m.params.entry.url ?? ''}`);
  });
  const send = (method, params = {}) => new Promise((ok) => { waiting.set(++n, ok); ws.send(JSON.stringify({ id: n, method, params })); });
  const js = async (expression) => {
    const { result } = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description);
    return result.result.value;
  };
  const until = async (what, expression) => {
    for (let i = 0; i < 100; i++) { if (await js(expression)) return; await new Promise((r) => setTimeout(r, 100)); }
    throw new Error(`Jamais vu : ${what}\n${await js('document.body.innerText.slice(0, 600)')}`);
  };
  const shot = async (name) => writeFileSync(join(shots, name + '.png'), Buffer.from((await send('Page.captureScreenshot')).result.data, 'base64'));
  const click = (text, scope = 'document') => js(`(() => { const b = [...${scope}.querySelectorAll('button,a')].find((x) => x.textContent === ${JSON.stringify(text)}); if (!b) throw new Error('bouton absent : ' + ${JSON.stringify(text)}); b.click(); })()`);
  const step = (t) => console.log('ok', t);

  await send('Runtime.enable'); await send('Log.enable'); await send('Page.enable');
  await send('Page.navigate', { url: base + '/admin/' });
  await until('formulaire de connexion', `!!document.querySelector('form.login')`);
  await js(`(() => { const [a, b] = document.querySelectorAll('form.login input'); a.value = ${JSON.stringify(account.email)}; b.value = ${JSON.stringify(account.password)}; document.querySelector('form.login').requestSubmit(); })()`);
  await until('vue d’ensemble', `document.querySelector('.kpis')`);
  await shot('stats'); step('connexion');

  for (const [key, title] of [['questions', 'Questions'], ['quality', 'Questions à vérifier'], ['users', 'Comptes'], ['reports', 'Signalements ouverts'], ['settings', 'Réglages'], ['audit', 'Journal d’audit']]) {
    await js(`location.hash = '${key}'`);
    await until(title, `document.querySelector('main h1')?.textContent === ${JSON.stringify(title)}`);
    await shot(key); step(title);
  }

  const mark = 'Essai ' + Date.now();
  const labels = (p) => ({ a: p + ' A', b: p + ' B', c: p + ' C', d: p + ' D' });
  const question = { format: 'multiple_choice', difficulty: 2, category: 'shonen', work: null, solution: { correct: 'a' }, media: [], tags: [], translations: { fr: { prompt: mark + ' <b>gras</b> ?', explanation: 'Explication.', labels: labels('Choix') }, en: { prompt: mark + ' EN?', explanation: 'Because.', labels: labels('Option') } } };
  await js(`location.hash = 'questions'`);
  await until('liste', `document.querySelector('main h1')?.textContent === 'Questions'`);
  await click('Nouvelle question');
  await js(`document.querySelector('dialog textarea').value = ${JSON.stringify(JSON.stringify(question))}`);
  await shot('editor');
  await click('Enregistrer', `document.querySelector('dialog')`);
  await until('fermeture de l’éditeur', `!document.querySelector('dialog')`);
  const find = async () => {
    await js(`(() => { const s = document.querySelector('input[type=search]'); s.value = ${JSON.stringify(mark)}; s.dispatchEvent(new Event('change')); })()`);
    await until('la question', `document.querySelectorAll('tbody tr').length === 1 && document.querySelector('tbody').textContent.includes(${JSON.stringify(mark)})`);
  };
  await until('la liste', `!!document.querySelector('input[type=search]')`);
  await find();
  if (await js(`!!document.querySelector('tbody b')`)) throw new Error('Du HTML saisi par un auteur est interprété.');
  for (const [button, status] of [['Envoyer en relecture', 'En relecture'], ['Approuver', 'Approuvée'], ['Publier', 'Publiée'], ['Retirer', 'Archivée']]) {
    await click(button, `document.querySelector('tbody')`);
    await until(status, `document.querySelector('tbody')?.textContent.includes(${JSON.stringify(status)})`);
    step(`question : ${status}`);
  }
  await click('Se déconnecter');
  await until('déconnexion', `!!document.querySelector('form.login') && document.querySelector('header').hidden`);
  step('déconnexion');
  if (problems.length) throw new Error('Erreurs dans la console :\n' + problems.join('\n'));
  ws.close();
} catch (e) { failed = e; }
browser.kill();
await new Promise((r) => (browser.exitCode === null ? browser.once('exit', r) : r()));
try { rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }); } catch { /* le système nettoiera son dossier temporaire */ }
if (failed) { console.error('ÉCHEC', failed.message); process.exit(1); }
console.log('Administration : tout est passé.');
