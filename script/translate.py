# -*- coding: utf-8 -*-
import json, hashlib, time
from pathlib import Path

_cache_file = Path('.i18n_cache.json')
_cache = json.loads(_cache_file.read_text()) if _cache_file.exists() else {}

def _key(text, lang):
    return f"{lang}:{hashlib.sha256(text.encode('utf-8')).hexdigest()[:16]}"

def _save():
    _cache_file.write_text(json.dumps(_cache, ensure_ascii=False, indent=2))

def _google_batch(strings, src, dest):
    try:
        from deep_translator import GoogleTranslator
        t = GoogleTranslator(source=src, target=dest)
        out = []
        for s in strings:
            try:
                out.append(t.translate(s))
            except Exception:
                out.append(s)
        return out
    except ImportError:
        raise RuntimeError("manca deep_translator: pip3 install deep-translator")

def translate_batch(strings, src, dest, provider="google"):
    results, missing = {}, []
    for s in strings:
        k = _key(s, dest)
        if k in _cache:
            results[s] = _cache[k]
        else:
            missing.append(s)
    if missing:
        print(f"  {dest}: {len(missing)} nuove stringhe (chiamata API)")
        trs = _google_batch(missing, src, dest)
        for orig, tr in zip(missing, trs):
            results[orig] = tr
            _cache[_key(orig, dest)] = tr
        _save()
    return results