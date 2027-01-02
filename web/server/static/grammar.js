// grammar.js runs the optional grammar model in the browser: a small
// language model, downloaded from Hugging Face into the browser's own
// storage when the user turns it on in the settings page (Settings ▸
// Proofing), and run by llama.cpp built for WebAssembly (/client/wllama.js,
// fetched only then). The text it reads never leaves the browser.
//
// The WebAssembly client drives it through globalThis.officewebGrammar
// (common/proof/model_js.go and common/proof/engine/lm_js.go):
//
//   configure(options)  which model to use, and its limits
//   state               supported, why, threads, memoryGB, on, downloaded,
//                       kept (some of it is in storage), downloading,
//                       done (bytes), error
//   onchange            set by the client; called when state changes
//   setOn(on)           the user's choice, kept in localStorage
//   remove()            turns it off and deletes the download
//   engine              load, tokenize, text, prepare, generate, logProb:
//                       each returns a promise
//
// Every document is a tab of its own, and the model takes over 1 GB of
// memory, so one tab at a time runs it for all: the one that holds the Web
// Lock LOCK. The others send it their calls over a BroadcastChannel. When
// that tab closes, the next in line for the lock loads the model, and the
// calls still waiting are sent again.
(function () {
  "use strict";

  const KEY = "officelite.grammarModel"; // localStorage: "on", or absent
  const FOLDER = "grammar-model"; // in the origin's private file system
  const LOCK = "officelite-grammar-model";
  const DOWNLOAD_LOCK = "officelite-grammar-download";

  // PROGRESS_MS is how often a download's progress is reported, and
  // RETRY_MS the wait before a failed piece is asked for again, longer
  // each time.
  const PROGRESS_MS = 250;
  const RETRY_MS = 1000;

  // RELAXED_SIMD is a WebAssembly module of one function that uses a
  // relaxed SIMD instruction (i8x16.relaxed_swizzle), which llama.cpp's
  // build needs: a browser without them says it isn't valid.
  const RELAXED_SIMD = new Uint8Array([
    0, 97, 115, 109, 1, 0, 0, 0, 1, 5, 1, 96, 0, 1, 123, 3, 2, 1, 0, 10, 15, 1, 13, 0, 65, 0, 253, 15, 65, 0, 253, 15,
    253, 128, 2, 11,
  ]);

  let config = null;
  const state = {
    supported: false, why: "", threads: navigator.hardwareConcurrency || 1, memoryGB: navigator.deviceMemory || 0,
    on: false, downloaded: false, kept: false, downloading: false, done: 0, error: "",
  };
  const channel = "BroadcastChannel" in window ? new BroadcastChannel("officelite-grammar") : null;

  // missing says what this browser lacks to run the model, as the end of
  // the sentence "It …", or "" if it lacks nothing.
  function missing() {
    if (!window.isSecureContext) return "needs a secure (https) connection";
    if (!window.crossOriginIsolated || typeof SharedArrayBuffer === "undefined") return "needs a browser that lets a page use several processor threads";
    if (typeof WebAssembly !== "object" || !WebAssembly.validate(RELAXED_SIMD)) {
      return "needs a newer browser: a current Chrome, Edge or Firefox (Safari does not have the fast WebAssembly instructions it uses)";
    }
    if (!navigator.storage || !navigator.storage.getDirectory || !window.FileSystemFileHandle ||
      !("createWritable" in FileSystemFileHandle.prototype)) return "needs a browser that can store large files";
    if (!navigator.locks || !channel) return "needs a newer browser";
    return "";
  }

  // changed tells the client that state is different.
  function changed() {
    if (api.onchange) api.onchange();
  }

  // ---- storage and download ----

  // folder opens the model's folder: one for each version of the model.
  async function folder(create) {
    const root = await navigator.storage.getDirectory();
    const home = await root.getDirectoryHandle(FOLDER, { create });
    return home.getDirectoryHandle(config.sha256, { create });
  }

  // pieceSize is the length of piece i.
  function pieceSize(i) {
    return Math.min(config.chunkBytes, config.size - i * config.chunkBytes);
  }

  // stored returns the pieces that are in storage, by number. A piece is
  // written only after its check, and appears whole or not at all.
  async function stored() {
    const files = new Map();
    let dir;
    try {
      dir = await folder(false);
    } catch (e) {
      if (e.name === "NotFoundError") return files;
      throw e;
    }
    for (let i = 0; i < config.chunks.length; i++) {
      try {
        const f = await (await dir.getFileHandle(String(i))).getFile();
        if (f.size === pieceSize(i)) files.set(i, f);
      } catch (e) {
        if (e.name !== "NotFoundError") throw e;
      }
    }
    return files;
  }

  // fetchPiece downloads piece i, checks it and returns its bytes. add is
  // told of the bytes as they come.
  async function fetchPiece(i, signal, add) {
    const from = i * config.chunkBytes, size = pieceSize(i);
    const resp = await fetch(config.url, {
      headers: { Range: "bytes=" + from + "-" + (from + size - 1) },
      credentials: "omit", referrerPolicy: "no-referrer", cache: "no-store", signal,
    });
    if (resp.status !== 206) throw new Error("Hugging Face answered " + resp.status);
    const bytes = new Uint8Array(size);
    let got = 0;
    try {
      const reader = resp.body.getReader();
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        if (got + value.length > size) throw new Error("a piece of the file is too long");
        bytes.set(value, got);
        got += value.length;
        add(value.length);
      }
      if (got !== size) throw new Error("a piece of the file is incomplete");
      const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
      const hex = Array.from(hash, (b) => b.toString(16).padStart(2, "0")).join("");
      if (hex !== config.chunks[i]) throw new Error("the file is not the expected one");
      return bytes;
    } catch (e) {
      add(-got);
      throw e;
    }
  }

  let stopDownload = null; // an AbortController while this tab downloads

  // download fetches the pieces that are not in storage yet.
  async function download() {
    if (stopDownload) return;
    const stop = new AbortController();
    stopDownload = stop;
    Object.assign(state, { downloading: true, done: 0, error: "" });
    changed();
    try {
      await navigator.locks.request(DOWNLOAD_LOCK, { signal: stop.signal }, async function () {
        const have = await stored(); // another tab may have finished it
        const wanted = [];
        for (let i = 0; i < config.chunks.length; i++) {
          if (have.has(i)) state.done += pieceSize(i);
          else wanted.push(i);
        }
        if (wanted.length) await fetchPieces(wanted, stop);
      });
      stop.signal.throwIfAborted();
      state.downloaded = true;
      channel.postMessage({ type: "stored" });
    } catch (e) {
      if (!stop.signal.aborted || stop.signal.reason !== "off") {
        const why = stop.signal.aborted ? stop.signal.reason : e;
        state.error = String((why && why.message) || why);
      }
    } finally {
      if (stopDownload === stop) {
        stopDownload = null;
        state.downloading = false;
      }
      changed();
    }
    if (state.on && state.downloaded) queueForLock();
    else if (state.on && !state.error && !stopDownload) download(); // turned off and on again meanwhile
  }

  // fetchPieces downloads the pieces numbered in wanted, a few at a time.
  async function fetchPieces(wanted, stop) {
    const need = wanted.reduce((n, i) => n + pieceSize(i), 0);
    const room = await navigator.storage.estimate();
    if (room.quota && room.quota - room.usage < need) {
      throw new Error("the browser has only " + Math.round((room.quota - room.usage) / 1e6) + " MB of storage left for this site");
    }
    // Asks the browser not to clear it when the disk fills up. Firefox
    // puts the question to the user, so the download doesn't wait for it.
    if (navigator.storage.persist) navigator.storage.persist().catch(() => false);
    const dir = await folder(true);
    let last = 0;
    function add(n) {
      state.done += n;
      if (performance.now() - last > PROGRESS_MS) {
        last = performance.now();
        changed();
      }
    }
    async function worker() {
      while (wanted.length) {
        const i = wanted.shift();
        for (let tries = 1; ; tries++) {
          stop.signal.throwIfAborted();
          try {
            const bytes = await fetchPiece(i, stop.signal, add);
            const out = await (await dir.getFileHandle(String(i), { create: true })).createWritable();
            await out.write(bytes);
            await out.close(); // only now is the file there
            state.kept = true;
            break;
          } catch (e) {
            if (stop.signal.aborted || tries >= config.tries || e.name === "QuotaExceededError") throw e;
            await new Promise((r) => setTimeout(r, RETRY_MS * tries));
          }
        }
      }
    }
    const workers = Array.from({ length: config.connections }, worker);
    try {
      await Promise.all(workers);
    } catch (e) {
      stop.abort(e); // the others need not go on
      await Promise.allSettled(workers);
      throw e;
    }
    // The versions before this one.
    const home = await (await navigator.storage.getDirectory()).getDirectoryHandle(FOLDER);
    for await (const name of home.keys()) {
      if (name !== config.sha256) await home.removeEntry(name, { recursive: true });
    }
  }

  // ---- running the model, in the tab that holds the lock ----

  let host = null; // the loaded model, in that tab

  // startHost loads the model and returns its methods.
  async function startHost() {
    const files = await stored();
    if (files.size !== config.chunks.length) throw new Error("the download is not complete");
    const { Wllama, LoggerWithoutDebug } = await import("/client/wllama.js");
    const model = new Wllama({ default: "/client/wllama.wasm" }, { suppressNativeLog: true, logger: LoggerWithoutDebug });
    model.setCompat(null); // never its slower build, which it would fetch from elsewhere
    const pieces = config.chunks.map((_, i) => files.get(i));
    const threads = Math.max(1, Math.min(config.maxThreads, Math.floor(state.threads / 2)));
    try {
      await model.loadModel([new Blob(pieces)], {
        n_ctx: config.contextTokens, n_batch: config.contextTokens, n_ubatch: 512, n_parallel: 1, n_threads: threads,
        n_gpu_layers: 0, rpc_workers: 0, warmup: false, ctx_shift: false,
      });
    } catch (e) {
      await model.exit().catch(() => {});
      throw e;
    }

    // The state after a prompt's fixed start, put back before each
    // sentence, so that the start is read once.
    let prefixKey = "", prefixState = null;
    async function toPrefix(prefix) {
      const key = prefix.join();
      if (key !== prefixKey) {
        prefixKey = "";
        await model.createCompletion({ prompt: prefix, max_tokens: 0, n_predict: 0, temperature: 0, cache_prompt: true });
        prefixState = await model.saveSlotState(0);
        prefixKey = key;
      }
      await model.restoreSlotState(prefixState, 0);
    }

    // complete goes on from prefix + tail with the likeliest tokens and
    // returns each with its log-probability.
    async function complete(prefix, tail, max, more) {
      const room = config.contextTokens - prefix.length - tail.length;
      if (room < 1) throw new Error("the sentence is too long for the grammar model");
      await toPrefix(prefix);
      const r = await model.createCompletion(Object.assign({
        prompt: prefix.concat(tail), max_tokens: Math.min(max, room), temperature: 0, cache_prompt: true, logprobs: 1, n_probs: 1,
      }, more));
      const lp = r.choices[0].logprobs;
      return (lp && lp.content) || [];
    }

    const methods = {
      load: async () => model.getEOT() >= 0 ? model.getEOT() : model.getEOS(),
      tokenize: (text, bos, special) => model.tokenize(text, { addSpecial: bos, parseSpecial: special }),
      text: (ids) => model.detokenize(ids),
      prepare: async (prefix) => { await toPrefix(prefix); },
      generate: async function (prefix, tail, max) {
        const out = (await complete(prefix, tail, max)).map((t) => t.id);
        const end = out.length && model.isTokenEOG(out[out.length - 1]) ? out.pop() : -1;
        return { out, end };
      },
      // The engine scores only what it writes, so a grammar of exactly
      // the answer's tokens has it write the answer. The scores are the
      // model's own, from before the grammar. The end token is not
      // in the grammar: at its end, only an end token may come.
      logProb: async function (prefix, tail, answer) {
        const words = answer.slice(0, -1);
        const got = await complete(prefix, tail, answer.length, { grammar: "root ::= " + words.map((t) => "<[" + t + "]>").join(" ") });
        if (got.length !== answer.length || words.some((t, i) => got[i].id !== t)) {
          throw new Error("the grammar model could not score a sentence");
        }
        return got.reduce((sum, t) => sum + t.logprob, 0);
      },
    };
    let last = Promise.resolve();
    return {
      // run calls a method after those before it: they share one state.
      run: function (method, args) {
        const r = last.then(() => methods[method](...args));
        last = r.catch(() => {});
        return r.catch(function (e) {
          // A fault in the WebAssembly code: it cannot go on.
          if (e && e.name === "RuntimeError" || e && e.constructor && e.constructor.name === "WllamaRuntimeError") throw broken(e.message);
          throw e;
        });
      },
      stop: () => model.exit(),
    };
  }

  // broken is an error after which the model cannot be used.
  function broken(message) {
    return Object.assign(new Error(message), { broken: true });
  }

  let failedHere = false; // this tab has the lock, and could not load the model
  let leaving = null; // called to give the lock up, or to stop waiting for it

  // queueForLock waits for the lock, then loads the model and serves every
  // tab until it is turned off.
  function queueForLock() {
    if (leaving) return;
    const stop = new AbortController();
    const off = new Promise((resolve) => stop.signal.addEventListener("abort", resolve));
    leaving = () => stop.abort();
    navigator.locks.request(LOCK, { signal: stop.signal }, async function () {
      let mine;
      try {
        mine = await startHost();
      } catch (e) {
        const why = String((e && e.message) || e);
        channel.postMessage({ type: "failed", why });
        failAll(why);
        failedHere = true;
        await off; // so that the other tabs do not each try it too
        failedHere = false;
        return;
      }
      if (!stop.signal.aborted) {
        host = mine;
        channel.postMessage({ type: "ready" });
        for (const call of waiting.values()) serve(call);
        await off;
        host = null;
      }
      await mine.stop().catch(() => {});
    }).catch(function (e) {
      if (!stop.signal.aborted) failAll(String((e && e.message) || e));
    });
  }

  // ---- calls ----

  const waiting = new Map(); // this tab's calls without an answer, by id
  let failure = ""; // why the model could not be loaded

  // call has the tab with the model run a method.
  function call(method, args) {
    if (!state.on) return Promise.reject(new Error("the grammar model is off"));
    if (failure) return Promise.reject(broken(failure));
    return new Promise(function (resolve, reject) {
      const c = { type: "call", id: crypto.randomUUID(), method, args, resolve, reject };
      waiting.set(c.id, c);
      if (host) serve(c);
      else send(c);
    });
  }

  // send asks the tab with the model; if there is none yet, the call is
  // sent again when one is ready.
  function send(c) {
    channel.postMessage({ type: "call", id: c.id, method: c.method, args: c.args });
  }

  // serve runs one of this tab's own calls here.
  function serve(c) {
    host.run(c.method, c.args).then((v) => settle(c.id, v, null), (e) => settle(c.id, null, e));
  }

  // settle answers a call of this tab's.
  function settle(id, value, error) {
    const c = waiting.get(id);
    if (!c) return;
    waiting.delete(id);
    if (error) c.reject(error);
    else c.resolve(value);
  }

  // failAll gives up on the model until it is turned on again.
  function failAll(why) {
    failure = why;
    for (const id of [...waiting.keys()]) settle(id, null, broken(why));
  }

  if (channel) channel.onmessage = function (e) {
    const m = e.data;
    switch (m.type) {
      case "call":
        if (failedHere) channel.postMessage({ type: "answer", id: m.id, error: failure, broken: true });
        if (!host) return;
        host.run(m.method, m.args).then(
          (value) => channel.postMessage({ type: "answer", id: m.id, value }),
          (err) => channel.postMessage({ type: "answer", id: m.id, error: String((err && err.message) || err), broken: !!(err && err.broken) }));
        return;
      case "answer":
        settle(m.id, m.value, m.error === undefined ? null : m.broken ? broken(m.error) : new Error(m.error));
        return;
      case "ready":
        failure = "";
        for (const c of waiting.values()) send(c);
        return;
      case "failed":
        if (state.on) failAll(m.why);
        return;
      case "stored": // another tab finished the download or deleted it
      case "removed":
        refresh();
        return;
    }
  };

  // ---- the user's choice ----

  // refresh takes up what storage says: the choice and the download.
  async function refresh() {
    if (!config || !state.supported) return;
    const on = localStorage.getItem(KEY) === "on";
    const have = (await stored()).size, complete = have === config.chunks.length;
    if (state.on && !on) turnOff();
    state.on = on;
    state.kept = have > 0;
    if (!stopDownload) state.downloaded = complete;
    changed();
    if (on && complete) queueForLock();
    // One tab's download is enough: the others wait for its lock.
    else if (on) download();
  }

  // turnOff stops the model and any download in this tab.
  function turnOff() {
    state.on = false;
    state.error = "";
    if (stopDownload) stopDownload.abort("off");
    if (leaving) leaving();
    leaving = null;
    for (const id of [...waiting.keys()]) settle(id, null, new Error("the grammar model was turned off"));
    failure = "";
  }

  // Another tab turned it on or off.
  window.addEventListener("storage", function (e) {
    if (e.key === KEY || e.key === null) refresh().catch(report);
  });

  // report shows a failure of the browser's storage in the settings page.
  function report(e) {
    state.error = String((e && e.message) || e);
    changed();
  }

  const api = {
    state,
    onchange: null,
    configure: function (options) {
      config = options;
      state.why = missing();
      state.supported = state.why === "";
      refresh().catch(report);
    },
    setOn: function (on) {
      if (on && !state.supported) return;
      if (on) localStorage.setItem(KEY, "on");
      else localStorage.removeItem(KEY);
      state.error = "";
      refresh().catch(report);
    },
    remove: async function () {
      localStorage.removeItem(KEY);
      turnOff();
      state.downloaded = state.kept = false;
      changed();
      try {
        await navigator.locks.request(LOCK, async function () { // once no tab reads it
          const root = await navigator.storage.getDirectory();
          await root.removeEntry(FOLDER, { recursive: true });
        });
      } catch (e) {
        if (e.name !== "NotFoundError") report(e);
      }
      channel.postMessage({ type: "removed" });
    },
    engine: Object.fromEntries(["load", "tokenize", "text", "prepare", "generate", "logProb"].map(
      (m) => [m, (...args) => call(m, args)])),
  };
  globalThis.officewebGrammar = api;
})();
