#!/usr/bin/env python3
"""Lists UI strings (German keys passed to T()) that a language file is missing.

    python3 scripts/i18n-check.py          # all languages
    python3 scripts/i18n-check.py en tr    # selected ones
"""
import glob, json, os, re, sys

root = os.path.join(os.path.dirname(__file__), '..', 'src')
keys = []
files = glob.glob(f'{root}/**/*.svelte', recursive=True) + glob.glob(f'{root}/lib/*.ts')
for f in sorted(files):
    s = open(f, encoding='utf-8').read()
    for m in re.finditer(r"\b(?:T|tr)\(\s*'((?:[^'\\]|\\.)*)'", s):
        k = m.group(1).replace("\\'", "'")
        if k not in keys:
            keys.append(k)
    for m in re.finditer(r"\bT\(\s*\w[^)]*?\?\s*'((?:[^'\\]|\\.)*)'\s*:\s*'((?:[^'\\]|\\.)*)'", s):
        keys += [k for k in m.groups() if k not in keys]
# labels kept in arrays and translated where they are shown
for f, pat in [('routes/+layout.svelte', r"(?:label|short|title): '([^']+)'"),
               ('lib/components/Player.svelte', r"(?:label|hint): '([^']+)'"),
               ('routes/settings/+page.svelte', r"(?:title|text): '([^']+)'")]:
    for m in re.finditer(pat, open(os.path.join(root, f), encoding='utf-8').read()):
        if m.group(1) not in keys:
            keys.append(m.group(1))

langs = sys.argv[1:] or sorted(os.path.basename(p)[:-5] for p in glob.glob(f'{root}/lib/i18n/*.json'))
bad = 0
for lang in langs:
    d = json.load(open(f'{root}/lib/i18n/{lang}.json', encoding='utf-8'))
    missing = [k for k in keys if k not in d]
    unused = [k for k in d if k not in keys]
    print(f'{lang}: {len(keys) - len(missing)}/{len(keys)} translated, {len(unused)} unused')
    for k in missing:
        print('  missing:', k)
    bad += len(missing)
sys.exit(1 if bad else 0)
