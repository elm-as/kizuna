"""Dessine les images de Kizuna (scripts/dessins) et les range dans les applications Android et iOS.

Tout est tracé par notre code : aucune image extérieure, donc aucun droit à gérer.
Usage : python scripts/dessins.py [scène ...]   (il faut Edge ou Chrome)
"""
import base64, re, shutil, struct, subprocess, sys, tempfile, zlib
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

root = Path(__file__).resolve().parent.parent
page = (root / "scripts/dessins/page.html").as_uri()
android = root / "android/core/ui/src/main/res/drawable-nodpi"
ios = root / "ios/KizunaKit/Sources/DesignSystem/Resources/Dessins"
ios_icon = root / "ios/App/Assets.xcassets/AppIcon.appiconset/icon.png"
candidates = [shutil.which(n) for n in ("msedge", "google-chrome", "chromium", "chrome")] + [
    r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe", r"C:\Program Files\Google\Chrome\Application\chrome.exe",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"]
browser = next((c for c in candidates if c and Path(c).exists()), None)
if not browser:
    sys.exit("Edge ou Chrome introuvable")

masks = [f"masque_{m}" for m in ("ronin", "kitsune", "oni", "tengu", "neko", "ryu", "karasu", "tanuki")]
groups = [["defi", "duel", "rapide", "regard"], ["juste", "faux"], ["versus", "victoire"], ["defaite", "couverture"], masks,
          ["son_don", "son_gan", "icone_accueil", "icone_duels", "icone_classement", "icone_profil", "icone_app"], ["icone_ios"]]
if sys.argv[1:]:
    groups = [[n] for n in sys.argv[1:]]


def draw(names):
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as profile:
        dom = subprocess.run([browser, "--headless=new", "--disable-gpu", "--allow-file-access-from-files", f"--user-data-dir={profile}",
                              "--virtual-time-budget=20000", "--dump-dom", f"{page}?s={','.join(names)}"], capture_output=True, timeout=110).stdout.decode("utf8", "replace")
    found = dict(re.findall(r'<textarea id="(\w+)">data:image/(?:webp|rgb);base64,([^<]+)</textarea>', dom))
    missing = set(names) - set(found)
    if missing:
        raise RuntimeError(f"scènes non dessinées : {', '.join(sorted(missing))}")
    return {n: base64.b64decode(d) for n, d in found.items()}


def png(rgb, side):
    """PNG carré sans transparence, exigé par l'App Store."""
    chunk = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = b"".join(b"\0" + rgb[y * side * 3:(y + 1) * side * 3] for y in range(side))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", side, side, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows, 9)) + chunk(b"IEND", b"")


android.mkdir(parents=True, exist_ok=True)
ios.mkdir(parents=True, exist_ok=True)
total = 0
with ThreadPoolExecutor(3) as pool:
    for images in pool.map(draw, groups):
        for name, data in images.items():
            if name == "icone_ios":
                data = png(data, 1024)
                ios_icon.write_bytes(data)
            else:
                (android / f"{name}.webp").write_bytes(data)
                if name != "icone_app":
                    (ios / f"{name}.webp").write_bytes(data)
            total += len(data)
            print(f"{name:16} {len(data) // 1024} Ko")
print(f"total {total // 1024} Ko")
