"""Сборка автономного index.html без внешних зависимостей."""
import json
from pathlib import Path
from base64 import b64encode

root = Path(__file__).resolve().parent

def read(name):
    return (root / name).read_text(encoding="utf-8")

font = b64encode((root / "vendor/Rubik.ttf").read_bytes()).decode()
css = read("style.css").replace("vendor/Rubik.ttf", "data:font/ttf;base64," + font)
css += "\n/* " + read("vendor/Rubik-OFL.txt") + " */"
html = read("template.html")
html = html.replace('<link rel="stylesheet" href="style.css" />',
                    '<style>\n' + css + '\n</style>')
for name in ("vendor/jsQR.js", "vendor/qrcode.js", "art.js", "model.js", "points.js", "client.js", "excursion.js", "reports.js", "portal.js", "filters.js", "home.js", "app.js"):
    code = read(name)
    if name == "portal.js":
        photos = json.loads(read('photos/credits.json'))
        for photo_id, values in photos.items():
            data = (root / 'photos' / (photo_id + '.webp')).read_bytes()
            values.append('data:image/webp;base64,' + b64encode(data).decode())
        assert '{} // EMBED_GALLERY' in code
        code = code.replace('{} // EMBED_GALLERY', json.dumps(photos, ensure_ascii=False))
    if name == "vendor/jsQR.js":
        code = '/* jsQR 1.4.0\n' + read("vendor/jsQR-LICENSE.txt") + '*/\n' + code
    if name == "vendor/qrcode.js":
        code = '/*\n' + read("vendor/LICENSE.txt") + '*/\n' + code
    html = html.replace(f'<script src="{name}"></script>',
                        '<script>\n' + code + '\n</script>')
(root / "index.html").write_text(html, encoding="utf-8")
