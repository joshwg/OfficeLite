// theme.js: light or dark mode for the site's pages and the apps' page.
// It runs in <head>, before the page is drawn, so a dark page never
// flashes light: it sets <html data-theme="light|dark"> from the
// appearance — "auto" (light by day, dark at night, the hours in
// data-night-from / data-night-until), "light" or "dark" — and keeps it
// right as the night comes or another tab changes it.
//
// The mode belongs to the account, with dark mode's document page and
// text colors: the server stores them (PUT /api/appearance) and puts them
// in each page it serves a logged-in user as data-account ("" until they
// choose), data-dark-page and data-dark-text ("" for the default). The
// page keeps a copy in localStorage, which the WebAssembly app reads and
// writes (common/appearance/store_js.go, which calls
// officeweb.setAppearance or officeweb.saveAppearance to store a change),
// and which the login page shows. The Account page also sets the colors. When a tab comes back
// into view it asks the server again, for a change made on another
// computer. With data-ask, a user who never chose is asked once. A
// separate file, not an inline script, so the Content-Security-Policy can
// forbid inline scripts.
(function () {
  "use strict";
  const KEY = "officelite-appearance";
  const PAGE_KEY = "officelite-dark-page";
  const TEXT_KEY = "officelite-dark-text";
  const COLOR = /^#[0-9A-Fa-f]{6}$/;
  const MODES = ["auto", "light", "dark"];
  const script = document.currentScript;
  const nightFrom = parseInt(script.dataset.nightFrom, 10);
  const nightUntil = parseInt(script.dataset.nightUntil, 10);
  const ask = script.hasAttribute("data-ask");
  const signedIn = script.hasAttribute("data-account");
  const API = "/api/appearance";

  // stored is the mode in localStorage, or "" when none was chosen (or
  // the browser refuses localStorage).
  function stored() {
    try {
      const m = localStorage.getItem(KEY);
      return MODES.includes(m) ? m : "";
    } catch (e) {
      return "";
    }
  }

  // storedColor is the dark mode color in localStorage under key,
  // "#RRGGBB", or "" for the default.
  function storedColor(key) {
    try {
      const c = localStorage.getItem(key) || "";
      return COLOR.test(c) ? c.toUpperCase() : "";
    } catch (e) {
      return "";
    }
  }

  // mirrorColors makes the browser's copy of dark mode's colors page and
  // text ("" for the default).
  function mirrorColors(page, text) {
    try {
      localStorage.setItem(PAGE_KEY, COLOR.test(page || "") ? page.toUpperCase() : "");
      localStorage.setItem(TEXT_KEY, COLOR.test(text || "") ? text.toUpperCase() : "");
    } catch (e) { /* this page only */ }
  }

  // isDark reports whether mode is dark now.
  function isDark(mode) {
    if (mode === "dark") return true;
    if (mode === "light") return false;
    const h = new Date().getHours();
    return h >= nightFrom || h < nightUntil;
  }

  // apply sets the page's theme from the stored mode, and the Appearance
  // choice on the Account page, if there is one.
  function apply() {
    const mode = stored() || "auto";
    const root = document.documentElement;
    const theme = isDark(mode) ? "dark" : "light";
    if (root.dataset.theme !== theme) root.dataset.theme = theme;
    document.querySelectorAll('input[name="appearance"]').forEach(function (r) {
      r.checked = r.value === mode;
    });
    // The Account page's dark mode colors.
    const box = document.querySelector("fieldset.dark-colors");
    if (box) {
      const page = box.querySelector('input[name="dark-page"]');
      const text = box.querySelector('input[name="dark-text"]');
      page.value = storedColor(PAGE_KEY) || box.dataset.defaultPage;
      text.value = storedColor(TEXT_KEY) || box.dataset.defaultText;
    }
  }

  // mirror makes the browser's copy mode, or removes it for "" (the
  // account has none yet, so the app asks too).
  function mirror(mode) {
    try {
      if (MODES.includes(mode)) localStorage.setItem(KEY, mode);
      else localStorage.removeItem(KEY);
    } catch (e) { /* this page only */ }
  }

  // setAppearance stores mode — in the account when logged in — and
  // applies it.
  function setAppearance(mode) {
    if (!MODES.includes(mode)) return;
    mirror(mode);
    apply();
    saveAppearance();
  }

  // saveAppearance stores the browser's copy of the setting in the account,
  // when logged in: after the mode changed, or dark mode's colors (which
  // the app writes to localStorage first).
  function saveAppearance() {
    if (!signedIn) return;
    fetch(API, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        mode: stored() || "auto",
        darkPage: storedColor(PAGE_KEY),
        darkText: storedColor(TEXT_KEY),
      }),
    }).then(function (resp) {
      if (!resp.ok) console.warn("appearance not saved: HTTP " + resp.status);
    }, function (err) {
      console.warn("appearance not saved: " + err);
    });
  }

  // refresh takes the account's mode from the server, for a change made
  // on another computer while this tab was in the background.
  function refresh() {
    fetch(API, { cache: "no-store" }).then(function (resp) {
      return resp.ok ? resp.json() : null;
    }).then(function (got) {
      if (!got) return;
      // The app rereads the colors itself (common/gui's watcher).
      mirrorColors(got.darkPage, got.darkText);
      if (MODES.includes(got.mode) && got.mode !== stored()) mirror(got.mode);
      apply();
    }, function () { /* offline: keep what the page has */ });
  }

  // Logged in, the account's mode is the one: the browser's copy follows.
  if (signedIn) {
    mirror(script.dataset.account);
    mirrorColors(script.dataset.darkPage, script.dataset.darkText);
  }

  const ow = (globalThis.officeweb = globalThis.officeweb || {});
  ow.setAppearance = setAppearance;
  ow.saveAppearance = saveAppearance;
  apply();
  // Night comes, or day: look again every minute.
  setInterval(apply, 60 * 1000);
  // Another tab (or the app in one) changed the setting.
  addEventListener("storage", function (e) {
    if (e.key === KEY) apply();
  });
  if (signedIn) {
    document.addEventListener("visibilitychange", function () {
      if (document.visibilityState === "visible") refresh();
    });
  }

  // prompt asks a visitor who never chose how the site should look.
  function prompt() {
    if (stored() || document.querySelector(".appearance-ask")) return;
    const box = document.createElement("div");
    box.className = "appearance-ask";
    box.setAttribute("role", "dialog");
    box.setAttribute("aria-modal", "true");
    box.setAttribute("aria-labelledby", "appearance-ask-title");
    const hours = script.dataset.hours || "at night";
    box.innerHTML =
      '<div class="appearance-panel">' +
      '<h2 id="appearance-ask-title">Light or dark?</h2>' +
      "<p>Choose how OfficeLite looks. Automatic is dark at night (" + hours +
      ") and light during the day. You can change it later on your Account page.</p>" +
      '<div class="buttons">' +
      '<button type="button" data-mode="auto">Automatic</button>' +
      '<button type="button" class="ghost" data-mode="light">Light</button>' +
      '<button type="button" class="ghost" data-mode="dark">Dark</button>' +
      "</div></div>";
    box.addEventListener("click", function (e) {
      const b = e.target.closest("button[data-mode]");
      if (!b) return;
      setAppearance(b.dataset.mode);
      box.remove();
    });
    document.body.appendChild(box);
    box.querySelector("button").focus();
  }

  document.addEventListener("DOMContentLoaded", function () {
    apply();
    // The Account page's Appearance choice.
    document.querySelectorAll('input[name="appearance"]').forEach(function (r) {
      r.addEventListener("change", function () {
        if (r.checked) setAppearance(r.value);
      });
    });
    // Its dark mode colors: a color the same as the default is stored as
    // the default, so a later change of the default reaches it.
    const box = document.querySelector("fieldset.dark-colors");
    if (box) {
      const page = box.querySelector('input[name="dark-page"]');
      const text = box.querySelector('input[name="dark-text"]');
      const own = function (input, def) {
        return input.value.toUpperCase() === def.toUpperCase() ? "" : input.value;
      };
      const save = function () {
        mirrorColors(own(page, box.dataset.defaultPage), own(text, box.dataset.defaultText));
        saveAppearance();
      };
      page.addEventListener("change", save);
      text.addEventListener("change", save);
      box.querySelector("button[data-dark-defaults]").addEventListener("click", function () {
        page.value = box.dataset.defaultPage;
        text.value = box.dataset.defaultText;
        save();
      });
    }
    if (ask) prompt();
  });
})();
