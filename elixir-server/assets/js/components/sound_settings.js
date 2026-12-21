import { sounds } from './../modules/sounds.js';

const sound_volume_key = "sound_volume";
const sound_enabled_key = "sound_enabled";
window.sound_volume = localStorage.getItem(sound_volume_key);
if (window.sound_volume === null) window.sound_volume = 0.7;
localStorage.setItem(sound_volume_key, window.sound_volume);

const rawEnabled = localStorage.getItem(sound_enabled_key);
window.sound_enabled = rawEnabled === "false" ? false : true;
localStorage.setItem(sound_enabled_key, window.sound_enabled);

const enable_input = document.getElementById("sound_enable");
const volume_input = document.getElementById("sound_volume");

if (enable_input != null) {
    enable_input.checked = Boolean(window.sound_enabled);
    enable_input.addEventListener("change", () => {
        window.sound_enabled = enable_input.checked;
        localStorage.setItem(sound_enabled_key, window.sound_enabled);
    });
}
if (volume_input != null) {
    volume_input.value = window.sound_volume;
    volume_input.addEventListener("change", () => {
        window.sound_volume = volume_input.value;
        localStorage.setItem(sound_volume_key, window.sound_volume);
        const v = Number(volume_input.value);
        for (const ev of ["move", "capture", "success", "error"]) {
            const cfg = sounds.getEventConfig(ev);
            sounds.setEventConfig(ev, cfg.enabled, v);
        }
    });
}

const test_buttons = [
    ["sound_move", "move"],
    ["sound_capture", "capture"],
    ["sound_success", "success"],
    ["sound_error", "error"]
];
for (const b of test_buttons) {
    const el = document.getElementById(b[0]);
    if (el != null) {
        el.addEventListener("click", () => {
            sounds.play(b[1], { force: true });
        });
    }
}
