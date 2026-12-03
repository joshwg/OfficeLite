// phone.js warns, at the top of the site's pages, that OfficeLite doesn't
// work on a phone: the apps refuse screens whose shorter side is under
// data-min-screen CSS pixels (web.AppMinScreenShortSide; static/app.js),
// so a phone's user learns it before logging in rather than after. It is
// the device's screen, not the window, so a narrow window on a computer
// isn't warned. A separate file, not an inline script, so the
// Content-Security-Policy can forbid inline scripts.
(function () {
  "use strict";
  const minScreen = Number(document.currentScript.dataset.minScreen) || 0;
  if (Math.min(screen.width, screen.height) >= minScreen) return;
  document.addEventListener("DOMContentLoaded", function () {
    const main = document.querySelector("main");
    if (!main) return;
    const p = document.createElement("p");
    p.className = "err";
    p.id = "phone-warning";
    p.setAttribute("role", "alert");
    p.textContent = "OfficeLite doesn't work on phones: its screen is too small for WordLite and ExcelLite. Open it on a computer or a tablet.";
    main.prepend(p);
  });
})();
