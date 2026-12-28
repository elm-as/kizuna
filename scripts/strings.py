"""Génère les textes Android (strings.xml) et iOS (Localizable.xcstrings) depuis scripts/strings.txt."""
import json, re
from pathlib import Path

root = Path(__file__).resolve().parent.parent
rows = [l.split("|") for l in (root / "scripts/strings.txt").read_text("utf8").splitlines() if l and not l.startswith("#")]
assert all(len(r) == 3 for r in rows), "chaque ligne doit avoir trois colonnes"
assert len({r[0] for r in rows}) == len(rows), "clé en double"
marks = lambda s: sorted(re.findall(r"%\d\$[ds]", s))
for key, fr, en in rows:
    assert marks(fr) == marks(en), f"{key} : paramètres différents entre les langues"

for folder, col in (("values", 2), ("values-fr", 1)):
    esc = lambda s: s.replace("&", "&amp;").replace("<", "&lt;").replace("'", "\\'")
    body = "".join(f'    <string name="{r[0]}">{esc(r[col])}</string>\n' for r in rows)
    (root / f"android/core/ui/src/main/res/{folder}/strings.xml").write_text(f'<?xml version="1.0" encoding="utf-8"?>\n<resources>\n{body}</resources>\n', "utf8", newline="\n")

ios = lambda s: re.sub(r"%(\d)\$d", r"%\1$lld", s).replace("$s", "$@")
unit = lambda s: {"stringUnit": {"state": "translated", "value": ios(s)}}
catalog = {"sourceLanguage": "en", "version": "1.0", "strings": {k: {"extractionState": "manual", "localizations": {"en": unit(en), "fr": unit(fr)}} for k, fr, en in rows}}
(root / "ios/KizunaKit/Sources/DesignSystem/Resources/Localizable.xcstrings").write_text(json.dumps(catalog, ensure_ascii=False, indent=2, sort_keys=True) + "\n", "utf8", newline="\n")
print(f"{len(rows)} textes")
