# -*- coding: utf-8 -*-
import json, hashlib, time
from pathlib import Path

_cache_file = Path('.i18n_cache.json')
_cache = json.loads(_cache_file.read_text()) if _cache_file.exists() else {}

LANG_FIX = {
    "zh": "zh-CN",
    "zh-cn": "zh-CN",
    "zh-tw": "zh-TW",
}

def _key(text, lang):
    return f"{lang}:{hashlib.sha256(text.encode('utf-8')).hexdigest()[:16]}"

def _save():
    _cache_file.write_text(json.dumps(_cache, ensure_ascii=False, indent=2))

def _translate_batch_with_retry(texts, src, dest, max_retries=5):
    from deep_translator import GoogleTranslator
    target = LANG_FIX.get(dest.lower(), dest)
    tr = GoogleTranslator(source=src, target=target)
    delay = 1.0
    last_err = None
    for attempt in range(1, max_retries + 1):
        try:
            # translate_batch raggruppa più stringhe in una sola richiesta HTTP
            return tr.translate_batch(texts, max_chars=4500)
        except Exception as e:
            last_err = e
            msg = str(e).lower()
            if "too many" in msg or "429" in msg or "server error" in msg:
                print(f"    rate limit {target}, attendo {delay:.1f}s (tentativo {attempt})")
                time.sleep(delay)
                delay *= 2
            else:
                print(f"    errore {target}: {e}")
                time.sleep(delay)
                delay *= 2
    raise last_err

def translate_batch(strings, src, dest, provider="google"):
    results, missing = {}, []
    for s in strings:
        k = _key(s, dest)
        if k in _cache:
            results[s] = _cache[k]
        else:
            missing.append(s)

    if not missing:
        return results

    print(f"  {dest}: {len(missing)} nuove stringhe (batch)")
    chunk_size = 20  # stringhe per chiamata
    for i in range(0, len(missing), chunk_size):
        chunk = missing[i:i + chunk_size]
        try:
            translated = _translate_batch_with_retry(chunk, src, dest)
        except Exception as e:
            print(f"  ERRORE lingua {dest}: {e} -> copio il tedesco")
            translated = list(chunk)

        if not translated or len(translated) != len(chunk):
            translated = list(chunk)

        for orig, tr in zip(chunk, translated):
            tr = (tr or orig).strip()
            results[orig] = tr
            _cache[_key(orig, dest)] = tr
        _save()

        # pausa tra i batch: Google permette ~5 req/s, teniamo 0.5s
        if i + chunk_size < len(missing):
            time.sleep(0.6)

    return results