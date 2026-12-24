(function () {
  var theme = "auto";
  try {
    var saved = localStorage.getItem("meta-home-theme");
    if (saved === "light" || saved === "dark" || saved === "auto") theme = saved;
  } catch (error) {
    theme = "auto";
  }
  document.documentElement.setAttribute("data-theme", theme);
})();
