"""Dessine les images de Kizuna (scripts/dessins) et les range dans l'application Android.

Tout est tracé par notre code : aucune image extérieure, donc aucun droit à gérer.
Usage : python scripts/dessins.py [scène ...]   (il faut Edge ou Chrome)
"""
import base64, re, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

root = Path(__file__).resolve().parent.parent
page = (root / "scripts/dessins/page.html").as_uri()
out = root / "android/core/ui/src/main/res/drawable-nodpi"
candidates = [shutil.which(n) for n in ("msedge", "google-chrome", "chromium", "chrome")] + [
    r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe", r"C:\Program Files\Google\Chrome\Application\chrome.exe",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"]
browser = next((c for c in candidates if c and Path(c).exists()), None)
if not browser:
    sys.exit("Edge ou Chrome introuvable")

masks = [f"masque_{m}" for m in ("ronin", "kitsune", "oni", "tengu", "neko", "ryu", "karasu", "tanuki")]
groups = [["defi", "duel", "rapide", "regard"], ["juste", "faux"], ["versus", "victoire"], ["defaite", "couverture"], masks,
          ["son_don", "son_gan", "icone_accueil", "icone_duels", "icone_classement", "icone_profil", "icone_app"]]
if sys.argv[1:]:
    groups = [[n] for n in sys.argv[1:]]


def draw(names):
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as profile:
        dom = subprocess.run([browser, "--headless=new", "--disable-gpu", "--allow-file-access-from-files", f"--user-data-dir={profile}",
                              "--virtual-time-budget=20000", "--dump-dom", f"{page}?s={','.join(names)}"], capture_output=True, timeout=110).stdout.decode("utf8", "replace")
    found = dict(re.findall(r'<textarea id="(\w+)">data:image/webp;base64,([^<]+)</textarea>', dom))
    missing = set(names) - set(found)
    if missing:
        raise RuntimeError(f"scènes non dessinées : {', '.join(sorted(missing))}")
    return {n: base64.b64decode(d) for n, d in found.items()}


out.mkdir(parents=True, exist_ok=True)
total = 0
with ThreadPoolExecutor(3) as pool:
    for images in pool.map(draw, groups):
        for name, data in images.items():
            (out / f"{name}.webp").write_bytes(data)
            total += len(data)
            print(f"{name:16} {len(data) // 1024} Ko")
print(f"total {total // 1024} Ko")
