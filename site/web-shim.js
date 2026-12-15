/* Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0
   EVTX Log Viewer – browser edition bootstrap.

   The desktop EXE is a Go web server on 127.0.0.1. The browser edition runs the
   same Go code compiled to WebAssembly (app.wasm) inside this page instead:

   • an in-memory file system stands in for the disk (Go's runtime calls the
     global `fs` object for every file operation);
   • fetch(), XMLHttpRequest and EventSource requests to /api/… are answered by
     the Go handlers in this page, never sent over the network;
   • files the user adds are read into memory here and opened in place.

   Nothing the user opens is uploaded anywhere: there is no server behind this
   site, only static files. Closing or reloading the tab discards everything. */
(() => {
  "use strict";
  window.__EVTX_WEB = true;

  /* ---------------------------------------------------------------- memfs */
  const S_IFDIR = 0o040000, S_IFREG = 0o100000;
  const C = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };
  const nodes = new Map([["/", { dir: true, mtime: Date.now() }]]);
  const fds = new Map();
  let nextFd = 10, outBuf = "";
  const dec = new TextDecoder();
  const fail = code => { const e = new Error(code); e.code = code; return e; };
  const norm = p => {
    const out = [];
    for (const seg of String(p).split("/")) {
      if (!seg || seg === ".") continue;
      if (seg === "..") out.pop(); else out.push(seg);
    }
    return "/" + out.join("/");
  };
  const parent = p => p.slice(0, p.lastIndexOf("/")) || "/";
  const stat = n => ({
    dev: 1, ino: 0, mode: n.dir ? S_IFDIR | 0o755 : S_IFREG | 0o644, nlink: 1, uid: 0, gid: 0, rdev: 0,
    size: n.dir ? 0 : n.size, blksize: 4096, blocks: n.dir ? 0 : Math.ceil(n.size / 512),
    atimeMs: n.mtime, mtimeMs: n.mtime, ctimeMs: n.mtime, isDirectory: () => !!n.dir,
  });
  const grow = (n, need) => {
    if (n.data.length >= need) return;
    const d = new Uint8Array(Math.max(need, n.data.length * 2, 1 << 16));
    d.set(n.data.subarray(0, n.size));
    n.data = d;
  };
  const ok = cb => cb(null);
  const fs = {
    constants: C,
    writeSync(fd, buf) { // stdout / stderr from Go
      outBuf += dec.decode(buf);
      const nl = outBuf.lastIndexOf("\n");
      if (nl !== -1) { console.log(outBuf.slice(0, nl)); outBuf = outBuf.slice(nl + 1); }
      return buf.length;
    },
    write(fd, buf, off, len, pos, cb) {
      if (fd === 1 || fd === 2) return cb(null, fs.writeSync(fd, buf.subarray(off, off + len)));
      const f = fds.get(fd);
      if (!f) return cb(fail("EBADF"));
      const n = f.node, seq = pos === null || pos === undefined;
      const p = seq ? (f.append ? n.size : f.pos) : pos;
      grow(n, p + len);
      n.data.set(buf.subarray(off, off + len), p);
      n.size = Math.max(n.size, p + len);
      n.mtime = Date.now();
      if (seq) f.pos = p + len;
      cb(null, len);
    },
    read(fd, buf, off, len, pos, cb) {
      const f = fds.get(fd);
      if (!f) return cb(fail("EBADF"));
      const n = f.node;
      if (n.dir) return cb(fail("EISDIR"));
      const seq = pos === null || pos === undefined, p = seq ? f.pos : pos;
      const k = Math.max(0, Math.min(len, n.size - p));
      if (k > 0) buf.set(n.data.subarray(p, p + k), off);
      if (seq) f.pos = p + k;
      cb(null, k);
    },
    open(path, flags, mode, cb) {
      path = norm(path);
      let n = nodes.get(path);
      if (n && (flags & C.O_CREAT) && (flags & C.O_EXCL)) return cb(fail("EEXIST"));
      if (!n) {
        if (!(flags & C.O_CREAT)) return cb(fail("ENOENT"));
        const pd = nodes.get(parent(path));
        if (!pd || !pd.dir) return cb(fail("ENOENT"));
        n = { data: new Uint8Array(0), size: 0, mtime: Date.now() };
        nodes.set(path, n);
      }
      if (n.dir && (flags & 3)) return cb(fail("EISDIR"));
      if (!n.dir && (flags & C.O_TRUNC)) { n.data = new Uint8Array(0); n.size = 0; }
      const fd = nextFd++;
      fds.set(fd, { node: n, pos: 0, append: !!(flags & C.O_APPEND) });
      cb(null, fd);
    },
    close(fd, cb) { fds.delete(fd); cb(null); },
    fstat(fd, cb) { const f = fds.get(fd); f ? cb(null, stat(f.node)) : cb(fail("EBADF")); },
    stat(p, cb) { const n = nodes.get(norm(p)); n ? cb(null, stat(n)) : cb(fail("ENOENT")); },
    lstat(p, cb) { fs.stat(p, cb); },
    mkdir(p, perm, cb) {
      p = norm(p);
      if (nodes.has(p)) return cb(fail("EEXIST"));
      const pd = nodes.get(parent(p));
      if (!pd || !pd.dir) return cb(fail("ENOENT"));
      nodes.set(p, { dir: true, mtime: Date.now() });
      cb(null);
    },
    readdir(p, cb) {
      p = norm(p);
      const n = nodes.get(p);
      if (!n) return cb(fail("ENOENT"));
      if (!n.dir) return cb(fail("ENOTDIR"));
      const pre = p === "/" ? "/" : p + "/", out = [];
      for (const k of nodes.keys()) if (k !== p && k.startsWith(pre) && !k.slice(pre.length).includes("/")) out.push(k.slice(pre.length));
      cb(null, out);
    },
    unlink(p, cb) {
      p = norm(p);
      const n = nodes.get(p);
      if (!n) return cb(fail("ENOENT"));
      if (n.dir) return cb(fail("EISDIR"));
      nodes.delete(p); // open descriptors keep their node until closed
      cb(null);
    },
    rmdir(p, cb) {
      p = norm(p);
      const n = nodes.get(p);
      if (!n) return cb(fail("ENOENT"));
      if (!n.dir) return cb(fail("ENOTDIR"));
      for (const k of nodes.keys()) if (k.startsWith(p + "/")) return cb(fail("ENOTEMPTY"));
      nodes.delete(p);
      cb(null);
    },
    rename(a, b, cb) {
      a = norm(a); b = norm(b);
      const n = nodes.get(a);
      if (!n) return cb(fail("ENOENT"));
      nodes.delete(a); nodes.set(b, n);
      cb(null);
    },
    ftruncate(fd, len, cb) {
      const f = fds.get(fd);
      if (!f) return cb(fail("EBADF"));
      const n = f.node;
      if (len > n.size) { grow(n, len); n.data.fill(0, n.size, len); }
      n.size = len;
      cb(null);
    },
    truncate(p, len, cb) {
      fs.open(p, C.O_RDWR, 0, (e, fd) => e ? cb(e) : fs.ftruncate(fd, len, e2 => { fds.delete(fd); cb(e2); }));
    },
    fsync: (fd, cb) => ok(cb), chmod: (p, m, cb) => ok(cb), fchmod: (fd, m, cb) => ok(cb),
    chown: (p, u, g, cb) => ok(cb), fchown: (fd, u, g, cb) => ok(cb), lchown: (p, u, g, cb) => ok(cb),
    utimes: (p, a, m, cb) => ok(cb),
    link: (p, l, cb) => cb(fail("ENOSYS")), symlink: (p, l, cb) => cb(fail("ENOSYS")), readlink: (p, cb) => cb(fail("ENOSYS")),
  };
  globalThis.fs = fs;
  // Place a file the user picked straight into memfs (no copy through Go).
  const putFile = (path, data) => { nodes.set(norm(path), { data, size: data.length, mtime: Date.now() }); };

  /* ---------------------------------------------------------------- Go runtime */
  let started = false;
  const ready = new Promise((resolve, reject) => {
    window.__evtxReady = resolve;
    window.__evtxFailed = msg => reject(new Error(msg));
    const s = document.createElement("script");
    s.src = "wasm_exec.js";
    s.onerror = () => reject(new Error("could not load wasm_exec.js"));
    s.onload = async () => {
      try {
        const go = new Go();
        let inst;
        try { inst = await WebAssembly.instantiateStreaming(fetchReal("app.wasm"), go.importObject); }
        catch { inst = await WebAssembly.instantiate(await (await fetchReal("app.wasm")).arrayBuffer(), go.importObject); }
        started = true;
        go.run(inst.instance).then(() => window.__evtxFailed("stopped"));
      } catch (e) { reject(e); }
    };
    document.head.appendChild(s);
  });
  ready.catch(e => console.error("EVTX Log Viewer:", e));

  /* ---------------------------------------------------------------- request routing */
  const fetchReal = window.fetch.bind(window);
  const apiPath = u => {
    try { const x = new URL(u, location.href); return x.origin === location.origin && x.pathname.startsWith("/api/") ? x : null; }
    catch { return null; }
  };
  async function serve(method, url, headers, body) {
    await ready;
    const r = await window.__evtxServe(method, url.pathname + url.search, headers, body);
    const nobody = [101, 204, 205, 304].includes(r.status);
    return new Response(nobody ? null : r.body, { status: r.status, headers: r.headers });
  }

  window.fetch = async (input, init) => {
    const req = new Request(input, init);
    const u = apiPath(req.url);
    if (!u) return fetchReal(input, init);
    const headers = {};
    req.headers.forEach((v, k) => { headers[k] = v; });
    const body = req.method === "GET" || req.method === "HEAD" ? null : new Uint8Array(await req.arrayBuffer());
    return serve(req.method, u, headers, body);
  };

  // app.js uses XMLHttpRequest only to upload files (for progress events).
  const RealXHR = window.XMLHttpRequest;
  class ShimXHR {
    constructor() { this.upload = {}; this.readyState = 0; this.status = 0; this.statusText = ""; this.responseText = ""; this._h = {}; }
    open(method, url) { this._m = method; this._u = url; this.readyState = 1; }
    setRequestHeader(k, v) { this._h[k] = v; }
    abort() {}
    _progress(loaded, total) { try { this.upload.onprogress && this.upload.onprogress({ lengthComputable: true, loaded, total }); } catch {} }
    async send(body) {
      try {
        const u = apiPath(this._u);
        if (u && u.pathname === "/api/upload" && body instanceof Blob) {
          const name = u.searchParams.get("name") || body.name || "upload.evtx";
          const ext = ((/\.[A-Za-z0-9]{1,8}$/.exec(name) || [""])[0]).toLowerCase();
          const data = new Uint8Array(body.size);
          const reader = body.stream().getReader();
          let off = 0;
          this._progress(0, body.size);
          for (;;) {
            const { done, value } = await reader.read();
            if (done) break;
            data.set(value, off); off += value.length;
            this._progress(off, body.size);
          }
          await ready;
          const path = `/tmp/evtx/upload-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}${ext}`;
          putFile(path, data);
          const params = new URLSearchParams(u.search); params.delete("name");
          this.responseText = await window.__evtxAddFile(path, name, params.toString());
          this.status = 200;
        } else {
          const r = await window.fetch(this._u, { method: this._m, headers: this._h, body });
          this.status = r.status; this.statusText = r.statusText; this.responseText = await r.text();
        }
      } catch (e) {
        this.status = 400;
        this.responseText = JSON.stringify({ error: e && e.message ? e.message : String(e) });
        if (e instanceof RangeError) this.responseText = JSON.stringify({ error: "This file is too large to open in the browser. Use the desktop edition for very large logs." });
      }
      this.readyState = 4;
      try { this.onload && this.onload(); } catch (e) { console.error(e); }
    }
  }
  window.XMLHttpRequest = function () { return new ShimXHR(); };
  window.XMLHttpRequest.prototype = ShimXHR.prototype;
  window.__RealXMLHttpRequest = RealXHR;

  // The EXE uses an event stream to notice when the last tab closes. The page
  // is the whole app here, so the stream is not needed.
  const RealES = window.EventSource;
  window.EventSource = function (url, opts) {
    if (apiPath(url)) return { close() {}, addEventListener() {}, onopen: null, onerror: null, onmessage: null, readyState: 1 };
    return new RealES(url, opts);
  };

  window.__evtxStarted = () => started;
})();
