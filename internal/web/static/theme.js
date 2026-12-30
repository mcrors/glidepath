// Light and dark mode. The layout loads this file in <head> with no defer,
// so a saved choice applies before the page paints. With no saved choice,
// the page follows the system setting.
(function () {
  var key = "glidepath-theme";
  var root = document.documentElement;

  try {
    var saved = localStorage.getItem(key);
    if (saved === "light" || saved === "dark") {
      root.setAttribute("data-theme", saved);
    }
  } catch (e) {
    // No storage, for example in a private window: follow the system.
  }

  // toggleTheme switches between light and dark mode and saves the choice.
  window.glidepathToggleTheme = function () {
    var current = root.getAttribute("data-theme");
    if (!current) {
      current = window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    }
    var next = current === "dark" ? "light" : "dark";
    root.setAttribute("data-theme", next);
    try {
      localStorage.setItem(key, next);
    } catch (e) {
      // The switch still works for this page.
    }
  };
})();
