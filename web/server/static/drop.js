// drop.js opens files dragged from the user's computer onto an app page
// (WordLite or ExcelLite). It reads each one and hands the names and
// contents to the WebAssembly client (globalThis.officewebDropFiles, set
// by common/gui/filedrop_js.go), which opens them as File ▸ Open ▸ Browse
// does: into this tab while it holds an untouched new file, otherwise in
// a new tab of the right app. Without it the browser would leave the app
// to show the file. Drags inside the page (a cloud file moved in the
// Open dialog) carry no files and are left to serverfs.js; while one of
// its dialog boxes is open, or before the client has started, a drop
// does nothing.
(function () {
  "use strict";

  // external reports whether drag event e carries files from outside the
  // page.
  function external(e) {
    return !!e.dataTransfer && Array.prototype.includes.call(e.dataTransfer.types, "Files");
  }

  // taking reports whether the client takes dropped files now.
  function taking() {
    return typeof globalThis.officewebDropFiles === "function" && !globalThis.officewebModalOpen;
  }

  // depth counts dragenter less dragleave, which fire for every element
  // crossed, so the outline goes when the drag leaves the page.
  let depth = 0;

  // outline shows (or hides) that a drop here opens the file.
  function outline(on) {
    document.body.classList.toggle("drop-over", on);
  }

  document.addEventListener("dragenter", function (e) {
    if (!external(e)) return;
    depth++;
    outline(taking());
  });
  document.addEventListener("dragleave", function (e) {
    if (!external(e)) return;
    depth = Math.max(0, depth - 1);
    if (depth === 0) outline(false);
  });
  document.addEventListener("dragover", function (e) {
    if (!external(e)) return;
    e.preventDefault(); // the browser's own would replace the app with the file
    e.dataTransfer.dropEffect = taking() ? "copy" : "none";
  });
  document.addEventListener("drop", function (e) {
    if (!external(e)) return;
    e.preventDefault();
    depth = 0;
    outline(false);
    if (!taking()) return;
    // A folder has no contents to read: its data is null, and the client
    // names it among the files it can't open.
    const reads = Array.from(e.dataTransfer.files, function (f) {
      return f.arrayBuffer().then(
        function (buf) { return { name: f.name, data: new Uint8Array(buf) }; },
        function () { return { name: f.name, data: null }; });
    });
    Promise.all(reads).then(function (files) {
      if (files.length > 0) globalThis.officewebDropFiles(files);
    });
  });
})();
