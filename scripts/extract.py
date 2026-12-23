# -*- coding: utf-8 -*-
import re, glob
from pathlib import Path

ATTR_RE = re.compile(
    r'\b(?:placeholder|title|aria-label|aria-description|alt)\s*=\s*["\']([^"\']+)["\']'
)
TEXT_RE = re.compile(r'>([^<>{}]+)<', re.S)  # re.S = include newline!
SCRIPT_RE = re.compile(r'<script[\s\S]*?</script>')
STYLE_RE = re.compile(r'<style[\s\S]*?</style>')
QUOTED_RE = re.compile(r'''["'`]([^"'`\n]{3,200})["'`]''')

HAS_LETTER_RE = re.compile(r'[A-Za-zÄÖÜäöüß]')
ONLY_SYMBOLS_RE = re.compile(r'^[\d\s.,:;!?/()\-+%&×•·→←—–]+$')

SKIP_SUB = (
    "://", "=>", "===", "!==", "&&", "||", "console.", "import ", "export ",
    "function ", "return ", "querySelector", "addEventListener", "classList",
    "$lib/", "#lib/", "./", "../", "@lucide", "rgb(", "hsl(", "var(", "data:image",
)
ACRONYMS = {
    "GET", "POST", "PUT", "DELETE", "JSON", "HTTP", "HTTPS", "SSH", "TCP", "UDP",
    "LAN", "WAN", "VPN", "IP", "MAC", "DNS", "DHCP", "API", "URL", "URI", "UUID",
    "ID", "OK", "EPG", "TV", "HDD", "USB", "CPU", "RAM", "OS", "GUI", "UI",
    "UTF", "AES", "MPEG", "AAC", "MP3", "AC3", "FFMPEG", "TS", "HLS", "DVR",
    "PID", "SID", "NID", "TID", "SAT", "DVB", "CI", "CAM", "OSCAM", "NFS",
    "CIFS", "SMB", "FAT", "NTFS", "SSD", "HDMI", "AV", "RF", "IR", "RC", "LED",
    "PWR", "WLAN", "WIFI", "SDR", "HD", "UHD", "4K", "8K", "SD", "PIP",
}

def looks_like_ui_text(s: str) -> bool:
    s = s.strip()
    if len(s) < 2 or len(s) > 250:
        return False
    if ONLY_SYMBOLS_RE.match(s):
        return False
    if not HAS_LETTER_RE.search(s):
        return False
    if s in ACRONYMS or (s.isupper() and len(s) <= 10 and " " not in s):
        return False
    low = s.lower()
    for bad in SKIP_SUB:
        if bad in s or bad in low:
            return False
    if s.startswith(("/", "#", "$", "{", "}", "[", "]")):
        return False
    # chiavi tecniche tipo "w-full", "text-sm", "items-center"
    if " " not in s and "-" in s and s == s.lower():
        return False
    # singola parola minuscola senza umlaut: spesso codice
    if " " not in s and s == s.lower() and not re.search(r'[äöüß]', s):
        return False
    return True

def extract_from_file(path):
    strings = set()
    try:
        content = Path(path).read_text(encoding='utf-8', errors='replace')
    except Exception as e:
        print(f"  warn: {path}: {e}")
        return strings

    html = STYLE_RE.sub('', content)

    # 1) attributi
    for m in ATTR_RE.finditer(html):
        s = m.group(1).strip()
        if looks_like_ui_text(s):
            strings.add(s)

    # 2) testo tra tag (senza <script>)
    html_ns = SCRIPT_RE.sub('', html)
    for m in TEXT_RE.finditer(html_ns):
        # normalizza spazi interni
        s = re.sub(r'\s+', ' ', m.group(1)).strip()
        if looks_like_ui_text(s):
            strings.add(s)

    # 3) stringhe dentro <script> (le UI spesso sono in array/oggetti JS)
    for sm in SCRIPT_RE.finditer(html):
        script = sm.group(0)
        for qm in QUOTED_RE.finditer(script):
            s = qm.group(1).strip()
            if "${" in s:
                continue
            if looks_like_ui_text(s):
                strings.add(s)

    return strings

def extract_all(globs, ignore):
    all_strings = set()
    for g in globs:
        for path in glob.glob(g, recursive=True):
            if any(x in path for x in ignore):
                continue
            all_strings |= extract_from_file(path)
    return sorted(all_strings, key=lambda x: x.lower())