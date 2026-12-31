// The page's size from the keyboard, and from Ctrl with the wheel: between 70% and 200%, in the steps of a
// browser. It is kept, as the window is built again after a setup or a change of server. Tauri's own shortcut goes
// from 20% to 1000%, where nothing can be read. Plain script: the shell runs it before the page.
(function (w) {
  var T = w.__TAURI_INTERNALS__;
  if (!T || !T.invoke) return;
  var STEPS = [0.7, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2];
  var KEY = "smithy.zoom";
  var mac = /Mac/.test(w.navigator.platform);
  var at = 3;
  var turned = 0;
  var shown = 3;
  var busy = false;

  // One change at a time, and then the last one asked for: with a key held down they arrive in any order.
  function show() {
    if (busy || shown === at) return;
    busy = true;
    shown = at;
    var next = function () {
      busy = false;
      show();
    };
    T.invoke("plugin:webview|set_webview_zoom", { value: STEPS[at] }).then(next, next);
  }

  function set(i) {
    i = Math.max(0, Math.min(STEPS.length - 1, i));
    if (i === at) return;
    at = i;
    try {
      w.localStorage.setItem(KEY, String(STEPS[i]));
    } catch (e) {
      // This window only.
    }
    show();
  }

  try {
    var was = STEPS.indexOf(Number(w.localStorage.getItem(KEY)));
    if (was >= 0) set(was);
  } catch (e) {
    // It starts at its own size.
  }

  w.addEventListener("keydown", function (e) {
    if (!(mac ? e.metaKey : e.ctrlKey) || e.altKey) return;
    if (e.key === "-" || e.key === "_") set(at - 1);
    else if (e.key === "=" || e.key === "+") set(at + 1);
    else if (e.key === "0") set(3);
    else return;
    e.preventDefault();
  });
  // One step for each turn of the wheel, not for each event it sends.
  w.addEventListener(
    "wheel",
    function (e) {
      if (!e.ctrlKey) return;
      e.preventDefault();
      if (!e.deltaY || e.timeStamp - turned < 120) return;
      turned = e.timeStamp;
      set(at + (e.deltaY < 0 ? 1 : -1));
    },
    { passive: false },
  );
})(window);
