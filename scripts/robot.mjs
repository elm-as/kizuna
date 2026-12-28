// Adversaire automatique pour les duels amicaux d'un essai local. Il vise 6 bonnes réponses sur 10,
// grâce au contenu de départ du dépôt ; il répond au hasard aux questions qu'il ne connaît pas.
// Usage : node scripts/robot.mjs [adresse] [nombre de duels, 0 = sans fin] [nom]
import { randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
const base = (process.argv[2] ?? "http://127.0.0.1:8090") + "/api/v1", limit = Number(process.argv[3] ?? 0);
if (!/^http:\/\/(127\.0\.0\.1|localhost)[:/]/.test(base)) throw new Error("Le robot ne joue que sur un serveur local.");
const known = new Map(JSON.parse(readFileSync(new URL("../backend/seed/content.json", import.meta.url), "utf8")).questions
  .flatMap((q) => Object.values(q.translations).map((t) => [t.prompt, { label: t.labels?.[q.solution.correct], bool: q.solution.correct }])));
function pick({ prompt, options }) {
  const k = known.get(prompt);
  // Vrai ou faux : toujours affichés dans cet ordre.
  const good = k && (k.label ? options.find((o) => o.label === k.label) : k.bool === "true" ? options[0] : k.bool === "false" ? options[1] : undefined);
  const others = options.filter((o) => o !== good);
  return good && Math.random() < 0.6 ? good.id : others[Math.floor(Math.random() * others.length)].id;
}
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const over = new Set(["FINISHED", "CANCELLED", "EXPIRED", "ABANDONED", "DISPUTED"]);

async function robot(name, kind) {
  const suffix = randomBytes(2).toString("hex"), email = `${name}${suffix}@example.test`, password = randomBytes(18).toString("hex");
  let token;
  const call = async (method, path, body, retried) => {
    const r = await fetch(base + path, { method, headers: { "content-type": "application/json", ...(token && { authorization: `Bearer ${token}` }) }, body: body && JSON.stringify(body) });
    if (r.status === 401 && token && !retried) { await login(); return call(method, path, body, true); }
    const text = await r.text(), json = text ? JSON.parse(text) : null;
    if (!r.ok) throw Object.assign(new Error(`${method} ${path} : ${r.status} ${text.slice(0, 160)}`), { status: r.status });
    return json;
  };
  const device = { platform: "android", device_name: "robot" };
  const login = async () => { token = undefined; token = (await call("POST", "/auth/login", { email, password, ...device })).tokens.access_token; };
  token = (await call("POST", "/auth/register", { email, password, username: `${name}_${suffix}`, language: "fr", timezone: "UTC", ...device })).tokens.access_token;
  console.log(`${name}_${suffix} attend (${kind})`);
  for (let done = 0; !limit || done < limit; ) {
    try {
      const q = await call("GET", "/matchmaking");
      if (!q.duel_id) { if (q.status !== "searching") await call("POST", "/matchmaking", { kind }); await wait(1500); continue; }
      let d = await call("GET", `/duels/${q.duel_id}`), answered = 0;
      console.log(`${name} contre ${d.opponent?.username}`);
      while (!over.has(d.state)) {
        const c = d.current;
        if (d.state === "IN_PROGRESS" && c && !c.my_choice && answered !== d.round) {
          answered = d.round;
          await wait(Math.min(2000 + Math.random() * 5000, Math.max(0, c.remaining_ms - 1500)));
          await call("POST", `/duels/${d.id}/answers`, { round: c.round, choice: pick(c) }).catch((e) => console.log(name, e.message));
        }
        await wait(700);
        d = await call("GET", `/duels/${d.id}`);
      }
      done++;
      console.log(`${name} : ${d.state} ${d.result?.outcome} ${d.me?.score}/${d.opponent?.score}`);
    } catch (e) { console.log(name, e.message); await wait(3000); }
  }
}
await robot(process.argv[4] ?? "Robot", "casual");
