# Third-Party Notices

**EVTX Log Viewer** includes or links with the third-party components below. Each is used under its own licence, and their authors are credited here as those licences require. None of these components sends data anywhere.

| Component | Used for | Licence | Copyright |
|---|---|---|---|
| Go programming language, standard library and runtime | The EXE itself: HTTP server, file and zip handling, cryptography | BSD 3-Clause (below) | Copyright 2009 The Go Authors |
| Inter typeface | Interface text | SIL Open Font License 1.1 | Copyright 2016 The Inter Project Authors (github.com/rsms/inter) |
| JetBrains Mono typeface | Monospaced text (times, IDs, XML) | SIL Open Font License 1.1 | Copyright 2020 The JetBrains Mono Project Authors (github.com/JetBrains/JetBrainsMono) |
| QR Code Generator for JavaScript (`vendor/qrcode.js`, v1.4.4) | Drawing the UPI QR code on the Support page, locally | MIT (below) | Copyright (c) 2009 Kazuhiko Arase |
| Hairline drawing engine (`vendor/hairline.js`) | The line figure on the start page, drawn locally | MIT (below) | Copyright (c) 2026 Lucas Marques (github.com/lucasmarkes/hairline) |

**Windows Event Log API** (`wevtapi.dll`): on Windows, the app calls this system library, which is part of Microsoft Windows, to read logs and render messages. The library is **not** distributed with the app.

*Microsoft* and *Windows* are trademarks of the Microsoft group of companies. EVTX Log Viewer is not affiliated with or endorsed by Microsoft.

## Go: BSD 3-Clause License

```
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

## QR Code Generator for JavaScript: MIT License

Copyright (c) 2009 Kazuhiko Arase

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

The word "QR Code" is a registered trademark of DENSO WAVE INCORPORATED.

## Hairline: MIT License

Copyright (c) 2026 Lucas Marques

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Inter and JetBrains Mono: SIL Open Font License 1.1

The full licence texts are included with the app source as `web/fonts/OFL-Inter.txt` and `web/fonts/OFL-JetBrainsMono.txt`. The fonts may be used, embedded and redistributed with software. They may not be sold on their own, and modified versions must not use the reserved font names.
