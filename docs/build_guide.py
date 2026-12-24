# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
# Assembles the self-contained white paper (images + fonts inlined).
import base64, io, re, sys, os
from PIL import Image
root = os.path.dirname(os.path.abspath(__file__))
shots = sys.argv[1]  # folder with the screenshots named in guide.src.html
src = open(os.path.join(root, 'guide.src.html'), encoding='utf-8').read()
def img(m):
    name = m.group(1)
    im = Image.open(os.path.join(shots, name + '.png')).convert('RGB')
    im.thumbnail((1800, 1800))
    b = io.BytesIO(); im.save(b, 'WEBP', quality=80, method=6)  # ~45% smaller than JPEG at equal quality
    return '<img alt="%s" src="data:image/webp;base64,%s">' % (name, base64.b64encode(b.getvalue()).decode())
src = re.sub(r'\{\{img:([\w-]+)\}\}', img, src)
# the white paper must stand alone (zip / PDF): inline the shared tokens
tokens = open(os.path.join(root, '..', 'web', 'tokens.css'), encoding='utf-8').read()
src = src.replace('<link rel="stylesheet" href="tokens.css">', '<style>\n' + tokens + '\n</style>')
for f in ['inter.woff2', 'jbmono-400.woff2', 'jbmono-600.woff2']:
    data = base64.b64encode(open(os.path.join(root, '..', 'web', 'fonts', f), 'rb').read()).decode()
    src = src.replace('url(fonts/%s)' % f, 'url(data:font/woff2;base64,%s)' % data)
open(os.path.join(root, '..', 'web', 'guide.html'), 'w', encoding='utf-8').write(src)
print('guide.html', len(src)//1024, 'KB')
