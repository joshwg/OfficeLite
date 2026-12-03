// clipboard.js lets Ctrl+V (⌘V) paste without the Clipboard permission.
// Gio's WebAssembly backend pastes only by navigator.clipboard.readText(),
// and it throws away the browser's own paste event. readText needs the
// page to hold the "clipboard-read" permission, or the browser to ask for
// it, so wherever that was refused or never asked for, Ctrl+V did
// nothing. The paste event that Ctrl+V sets off carries the text with no
// permission at all; so readText is replaced here with one that answers
// with that event's text, and asks the real Clipboard only when no paste
// event comes (the Paste button and menu items). When the browser refuses
// that, it shows a Paste box where the browser's own paste works (Ctrl+V,
// or touch and hold, then Paste) and answers with what is pasted there.
//
// Ctrl+X and Ctrl+C also set off the browser's own cut and copy in Gio's
// hidden text box, and Gio passed the native cut on to the app as typing
// that deleted from the caret to the end of the paragraph, on top of the
// app's own cut of the selection. The app cuts and copies by itself (and
// writes the Clipboard), so those native ones are cancelled here.
// Load it before the client starts.
(function () {
  "use strict";
  const clip = navigator.clipboard;
  if (!clip || typeof clip.readText !== "function") return;
  const readText = clip.readText.bind(clip);

  // WAIT_MS is how long a read waits for the paste event of the key that
  // asked for it, which may come just before or just after the read.
  const WAIT_MS = 150;

  let pasted = null; // {text, at} from the latest paste event, until read
  let waiting = null; // the waiting read's resolve(text)

  // inApp reports whether event e is in the app's own hidden text box (not
  // a page dialog's text box).
  function inApp(e) {
    const t = e.target;
    return !globalThis.officewebModalOpen && t && t.tagName === "TEXTAREA" &&
      !!t.parentElement && !!t.parentElement.querySelector(":scope > canvas");
  }

  // The native cut and copy: the app does its own.
  function cancel(e) {
    if (inApp(e)) e.preventDefault();
  }
  document.addEventListener("cut", cancel, true);
  document.addEventListener("copy", cancel, true);

  // A paste into the app.
  document.addEventListener("paste", function (e) {
    if (!inApp(e)) return;
    const text = e.clipboardData ? e.clipboardData.getData("text/plain") : "";
    if (waiting) {
      const done = waiting;
      waiting = null;
      done(text);
      return;
    }
    pasted = { text: text, at: performance.now() };
  }, true);

  clip.readText = function () {
    if (pasted && performance.now() - pasted.at < WAIT_MS) {
      const text = pasted.text;
      pasted = null;
      return Promise.resolve(text);
    }
    pasted = null;
    return new Promise(function (resolve) {
      let taken = false;
      const timer = setTimeout(function () {
        if (waiting === take) waiting = null;
        if (taken) return;
        readText().then(resolve, function () {
          pasteBox().then(resolve);
        });
      }, WAIT_MS);
      // take resolves the read with a paste event's text.
      function take(text) {
        taken = true;
        clearTimeout(timer);
        resolve(text);
      }
      waiting = take;
    });
  };

  // pasteBox asks for the paste in a box of its own, for when the browser
  // won't let the page read the Clipboard: there the browser's own paste
  // (Ctrl+V, or on a touch screen touch and hold, then Paste) works. It
  // resolves with the pasted text, or "" when cancelled.
  function pasteBox() {
    return new Promise(function (resolve) {
      const back = document.createElement("div");
      back.className = "fd-back";
      const box = document.createElement("div");
      box.className = "fd paste-box";
      box.setAttribute("role", "dialog");
      box.setAttribute("aria-modal", "true");
      const title = document.createElement("h2");
      title.textContent = "Paste";
      const hint = document.createElement("p");
      hint.className = "hint";
      hint.textContent = "The browser asks for the paste here: " +
        (navigator.maxTouchPoints > 0 ? "touch and hold the box, then choose Paste." : "press Ctrl+V (⌘V on a Mac).");
      const area = document.createElement("textarea");
      area.rows = 3;
      area.setAttribute("aria-label", "Paste here");
      const buttons = document.createElement("div");
      buttons.className = "fd-buttons";
      const cancel = document.createElement("button");
      cancel.type = "button";
      cancel.className = "ghost";
      cancel.textContent = "Cancel";
      buttons.appendChild(cancel);
      box.append(title, hint, area, buttons);
      back.appendChild(box);

      let done = false;
      // close takes the box away and resolves with text.
      function close(text) {
        if (done) return;
        done = true;
        back.remove();
        globalThis.officewebModalOpen = false;
        resolve(text);
      }
      area.addEventListener("paste", function (e) {
        e.preventDefault();
        close(e.clipboardData ? e.clipboardData.getData("text/plain") : "");
      });
      cancel.addEventListener("click", function () { close(""); });
      back.addEventListener("keydown", function (e) {
        e.stopPropagation(); // keys belong to the box, not the app
        if (e.key === "Escape") close("");
      });
      globalThis.officewebModalOpen = true; // the app leaves the focus here
      document.body.appendChild(back);
      area.focus();
    });
  }
})();
