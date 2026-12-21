import "../css/app.scss"
import "phoenix_html"

import "./components/modal.js"
import "./components/sound_settings.js"
import "./components/achievements.js"
import "./components/hamburger.js"
import "./components/chessboard_settings.js"
import "./components/support.js"
import "./components/theme_settings.js"

let toggle = document.getElementById("toggle_dark_mode");
if (toggle != null) {
    toggle.onclick = function(e) {
        if (e) e.preventDefault();
        let cur = localStorage.getItem("data-theme") || "dark";
        let next = (cur === "light" || cur === "sepia") ? "dark" : "light";
        if (typeof window.applyListudyTheme === "function") {
            window.applyListudyTheme(next);
        } else {
            localStorage.setItem("data-theme", next);
            document.documentElement.setAttribute("data-theme", next);
        }
    };
}
