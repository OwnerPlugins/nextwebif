# -*- coding: utf-8 -*-
#!/usr/bin/env python3
import json, sys
from pathlib import Path
from extract import extract_all
from translate import translate_batch

def main():
    cfg = json.loads(Path('i18n.config.json').read_text())
    src = cfg['source_lang']
    out_dir = Path(cfg['output_dir'])
    out_dir.mkdir(parents=True, exist_ok=True)

    print("[1/3] Estrazione stringhe tedesche dai .svelte...")
    strings = extract_all(cfg['extract']['globs'], cfg['extract']['ignore'])
    print(f"      trovate {len(strings)} stringhe uniche")

    # de.json = sorgente di verità (msgid -> msgid)
    (out_dir / f'{src}.json').write_text(
        json.dumps({s: s for s in strings}, ensure_ascii=False, indent=2),
        encoding='utf-8'
    )

    print("[2/3] Traduzione lingue target...")
    src_set = set(strings)
    for lang in cfg['target_langs']:
        target_file = out_dir / f'{lang}.json'
        existing = json.loads(target_file.read_text(encoding='utf-8')) if target_file.exists() else {}

        # da tradurre: chiavi nuove o con valore ancora = tedesco
        to_translate = [s for s in strings if s not in existing or existing[s] == s]
        if to_translate:
            translations = translate_batch(to_translate, src, lang, cfg['provider'])
            existing.update(translations)

        # rimuovi chiavi non più presenti nel sorgente
        existing = {k: v for k, v in existing.items() if k in src_set}

        target_file.write_text(
            json.dumps(existing, ensure_ascii=False, indent=2),
            encoding='utf-8'
        )
        print(f"      {lang}.json: {len(existing)} voci")

    print("[3/3] Fatto. Ricompila con:  make i18n-build")

if __name__ == '__main__':
    main()