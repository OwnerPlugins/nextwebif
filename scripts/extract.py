# -*- coding: utf-8 -*-
import re, glob
from pathlib import Path

ATTR_RE = re.compile(
    r'\b(?:placeholder|title|aria-label|aria-description|alt)\s*=\s*"([^"]+)"'
)
TEXT_RE = re.compile(r'>([^<>{}\n]+)<')
HAS_LETTER_RE = re.compile(r'[A-Za-zÄÖÜäöüß]')
ONLY_NUMBERS_RE = re.compile(r'^[\d\s.,:;!?/()\-+%]+$')

def extract_from_file(path):
    strings = set()
    content = Path(path).read_text(encoding='utf-8', errors='replace')
    content = re.sub(r'<script[\s\S]*?</script>', '', content)
    content = re.sub(r'<style[\s\S]*?</style>', '', content)
    for m in ATTR_RE.finditer(content):
        s = m.group(1).strip()
        if s and not s.startswith('{') and len(s) > 1:
            strings.add(s)
    for m in TEXT_RE.finditer(content):
        s = m.group(1).strip()
        if not s or ONLY_NUMBERS_RE.match(s):
            continue
        if '://' in s or s.startswith('http'):
            continue
        if not HAS_LETTER_RE.search(s):
            continue
        strings.add(s)
    return strings

def extract_all(globs, ignore):
    all_strings = set()
    for g in globs:
        for path in glob.glob(g, recursive=True):
            if any(x in path for x in ignore):
                continue
            try:
                all_strings |= extract_from_file(path)
            except Exception as e:
                print(f"  warn: {path}: {e}")
    return sorted(all_strings)