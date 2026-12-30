// Tests for the part of web/app.html that reads what the AI answers. Run: node --test
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import vm from "node:vm";

const html = readFileSync(new URL("web/app.html", import.meta.url), "utf8");

// The real code of the app, cut from the page.
function cut(from, to) {
  const a = html.indexOf(from), b = html.indexOf(to, a);
  assert.ok(a >= 0 && b > a, "not found in app.html: " + from);
  return html.slice(a, b);
}

function load(offers = []) {
  const saved = {};
  const ctx = vm.createContext({
    NOMBRE: {claude: "Claude"}, iaSel: () => "claude", today_: () => "2030-01-02",
    offers, revisar: [], store: {write: async c => Object.assign(saved, c)},
  });
  vm.runInContext(cut("function extractJson(", 'api("/api/novedad")') + cut("const str=v=>", "async function finishSearch("), ctx);
  const run = (code, value) => { ctx.value = value; return vm.runInContext(code, ctx); };
  return {
    saved: () => Object.values(JSON.parse(JSON.stringify(saved))),
    json: text => JSON.parse(JSON.stringify(run('extractJson(value,"{","}")', text))),
    answer: (salida, avisos = "") => run("answerText(value)", {salida, avisos}),
    add: async res => JSON.parse(JSON.stringify(await run("addFound(value)", res))),
  };
}

test("finds the JSON inside a chatty answer", () => {
  const app = load();
  assert.deepEqual(app.json('Claro:\n```json\n{"ofertas":[]}\n```\nSuerte {}'), {ofertas: []});
  assert.throws(() => app.json("no he encontrado nada"), /formato/);
});

test("reads the answer of each tool", () => {
  const app = load();
  assert.equal(app.answer('{"result":"hola"}'), "hola");            // Claude
  assert.equal(app.answer('{"status":"SUCCESS","response":"hola"}'), "hola"); // Gemini
  assert.equal(app.answer("hola"), "hola");                          // ChatGPT
});

test("explains failures in plain words", () => {
  const app = load();
  assert.throws(() => app.answer("", "Please log in"), e => e.login === true && /entrar en tu cuenta/.test(e.message));
  assert.throws(() => app.answer('{"is_error":true,"result":"usage limit reached"}'), e => e.login === false && /límite/.test(e.message));
  assert.throws(() => app.answer('{"status":"ERROR"}'), /no ha podido terminar/);
});

test("adds only new, well formed offers", async () => {
  const app = load([{empresa: "Acme", puesto: "Dev", url: "https://a.example/1"}]);
  const count = await app.add({ofertas: [
    {empresa: "ACME", puesto: "dev"},                                       // already there
    {empresa: "Otra", puesto: "Dev", url: "https://a.example/1"},           // same link
    {empresa: "", puesto: "Dev"},                                           // no company
    {empresa: "Nueva", puesto: "QA", url: "javascript:alert(1)", encaje: 250, cumples: "no es lista", salario: {min: "30000"}},
    {empresa: "Nueva", puesto: "QA"},                                       // repeated in the answer
  ], revisar: [{puesto: "Soporte", url: "https://a.example/2"}]});
  assert.deepEqual([count.n, count.r, count.paths.length], [1, 1, 2]);
  const [offer, review] = app.saved();
  assert.equal(offer.url, "");
  assert.equal(offer.encaje, 100);
  assert.deepEqual(offer.cumples, []);
  assert.deepEqual(offer.salario, {min: 30000, max: null, estimado: false});
  assert.equal(offer.estado, "pendiente");
  assert.equal(review.estado, "nueva");
});

test("survives an answer with the wrong shape", async () => {
  assert.deepEqual(await load().add({ofertas: "ninguna"}), {n: 0, r: 0, paths: []});
});

test("archives closed ads, marks pending ones and keeps unread ones flagged", async () => {
  const url = n => "https://a.example/" + n;
  const docs = {
    "ofertas/a": {url: url(1), estado: "pendiente", sinComprobar: true},
    "ofertas/b": {url: url(2), estado: "pendiente", sinComprobar: true},
    "ofertas/c": {url: url(3), estado: "pendiente", sinComprobar: true},
    "ofertas/d": {url: url(4), estado: "aplicada", sinComprobar: true},   // touched during the check
    "revisar/e": {url: url(5), estado: "nueva", sinComprobar: true},
    "ofertas/old": {url: url(6), estado: "pendiente", anuncioCerrado: true},
  };
  const ctx = vm.createContext({
    offers: [{id: "old", url: url(6)}], est: () => "pendiente",
    api: async () => ({[url(1)]: "abierta", [url(2)]: "cerrada", [url(3)]: "?", [url(4)]: "cerrada", [url(5)]: "cerrada", [url(6)]: "abierta"}),
    store: {data: {docs}, write: async c => Object.assign(docs, c)},
  });
  vm.runInContext(cut("async function checkSaved(", "let checking="), ctx);
  ctx.value = Object.keys(docs).slice(0, 5);
  const closed = JSON.parse(JSON.stringify(await vm.runInContext("checkSaved(value)", ctx)));
  assert.deepEqual(closed, {ofertas: 1, revisar: 1});
  assert.equal(docs["ofertas/a"].sinComprobar, false);
  assert.equal(docs["ofertas/b"].estado, "cerrada");
  assert.equal(docs["ofertas/c"].sinComprobar, true);
  assert.equal(docs["ofertas/d"].estado, "aplicada");
  assert.equal(docs["revisar/e"].estado, "descartada");
  assert.equal(docs["ofertas/old"].anuncioCerrado, false);
});
