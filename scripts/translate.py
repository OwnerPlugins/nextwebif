# -*- coding: utf-8 -*-
import json, hashlib
from pathlib import Path

_cache_file = Path('.i18n_cache.json')
_cache = json.loads(_cache_file.read_text()) if _cache_file.exists() else {}

# deep-translator non supporta "zh": usiamo i codici giusti
LANG_FIX = {
    "zh": "zh-CN",
    "zh-cn": "zh-CN",
    "zh-tw": "zh-TW",
}

def _key(text, lang):
    return f"{lang}:{hashlib.sha256(text.encode('utf-8')).hexdigest()[:16]}"

def _save():
    _cache_file.write_text(json.dumps(_cache, ensure_ascii=False, indent=2))

def _google_batch(strings, src, dest):
    from deep_translator import GoogleTranslator
    target = LANG_FIX.get(dest.lower(), dest)
    t = GoogleTranslator(source=src, target=target)
    out = []
    for s in strings:
        try:
            out.append(t.translate(s))
        except Exception as e:
            print(f"    warn {target}: {e}")
            out.append(s)
    return out

def translate_batch(strings, src, dest, provider="google"):
    results, missing = {}, []
    for s in strings:
        k = _key(s, dest)
        if k in _cache:
            results[s] = _cache[k]
        else:
            missing.append(s)
    if missing:
        print(f"  {dest}: {len(missing)} nuove stringhe")
        try:
            trs = _google_batch(missing, src, dest)
        except Exception as e:
            print(f"  ERRORE lingua {dest}: {e} -> copio il tedesco")
            trs = list(missing)
        for orig, tr in zip(missing, trs):
            results[orig] = tr
            _cache[_key(orig, dest)] = tr
        _save()
    return results