// @ts-nocheck
// Runtime DOM translator for NextWebif.
// Legge navigator.language, scarica /locale/<lang>.json, sostituisce il testo.

const SUPPORTED = ['en','it','fr','es','pt','nl','pl','ru','tr','ar','zh-CN','ja','ko','sv'];
let dict = {};
const done = new WeakSet();

function detectLang() {
  const nav = (navigator.language || 'de').toLowerCase();
  const base = nav.split('-')[0];
  if (base === 'zh') return 'zh-CN';
  return SUPPORTED.includes(base) ? base : 'de';
}

async function loadDict(lang) {
  if (lang === 'de') return {};
  try {
    const r = await fetch(`/locale/${lang}.json`, { cache: 'force-cache' });
    return r.ok ? await r.json() : {};
  } catch { return {}; }
}

function processNode(node) {
  if (done.has(node)) return;
  if (node.nodeType === 3) {
    const raw = node.nodeValue;
    const key = raw.trim();
    if (!key) return;
    const repl = dict[key];
    if (repl && repl !== key) {
      const pre = raw.match(/^\s*/)[0];
      const post = raw.match(/\s*$/)[0];
      node.nodeValue = pre + repl + post;
      done.add(node);
    }
  } else if (node.nodeType === 1) {
    for (const attr of ['placeholder','title','aria-label','alt']) {
      const v = node.getAttribute && node.getAttribute(attr);
      if (v && dict[v.trim()]) {
        node.setAttribute(attr, dict[v.trim()]);
        done.add(node);
      }
    }
  }
}

function walk(root) {
  if (!root || done.has(root)) return;
  processNode(root);
  if (root.childNodes) for (const c of root.childNodes) walk(c);
}

function start() {
  const lang = detectLang();
  if (lang === 'de') return;
  loadDict(lang).then(d => {
    dict = d;
    if (!Object.keys(dict).length) return;
    walk(document.body);
    const mo = new MutationObserver(muts => {
      for (const m of muts) {
        if (m.type === 'characterData') processNode(m.target);
        else if (m.type === 'childList') m.addedNodes.forEach(walk);
        else if (m.type === 'attributes') processNode(m.target);
      }
    });
    mo.observe(document.body, {
      childList: true, subtree: true, characterData: true,
      attributes: true, attributeFilter: ['placeholder','title','aria-label','alt']
    });
  });
}

if (document.readyState === 'loading')
  document.addEventListener('DOMContentLoaded', start);
else
  start();