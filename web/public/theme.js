const theme = localStorage.getItem("labs-theme");
document.documentElement.dataset.theme =
  theme === "light" || theme === "dark"
    ? theme
    : window.matchMedia("(prefers-color-scheme: light)").matches
      ? "light"
      : "dark";
