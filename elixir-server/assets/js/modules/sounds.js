const SOUND_EVENTS = ["move", "capture", "success", "error"];
const SOUND_CFG_KEY = "listudy_sound_cfg";

class Sounds {
    constructor() {
        const ground_sources = {
            move: "/sounds/standard/Move.mp3",
            capture: "/sounds/standard/Capture.mp3"
        };
        const other_sources = {
            success: "/sounds/other/success.mp3",
            error: "/sounds/other/error.mp3"
        };
        this.sounds = new Map();
        for (const key in ground_sources) {
            const a = new Audio(ground_sources[key]);
            a.preload = "auto";
            this.sounds.set(key, a);
        }
        for (const key in other_sources) {
            const a = new Audio(other_sources[key]);
            a.preload = "auto";
            this.sounds.set(key, a);
        }
        this._syncListeners = [];
    }

    _readAllConfig() {
        const defaultVol = typeof window !== "undefined" && window.sound_volume !== undefined
            ? Number(window.sound_volume)
            : 0.7;
        const safeVol = isNaN(defaultVol) ? 0.7 : Math.max(0, Math.min(1, defaultVol));
        let parsed = {};
        try {
            parsed = JSON.parse(localStorage.getItem(SOUND_CFG_KEY) || "{}") || {};
        } catch (_e) {
            parsed = {};
        }
        const out = {};
        for (const k of SOUND_EVENTS) {
            const entry = parsed[k] && typeof parsed[k] === "object" ? parsed[k] : {};
            const en = entry.enabled !== undefined ? Boolean(entry.enabled) : true;
            const vol = entry.volume !== undefined && !isNaN(Number(entry.volume))
                ? Math.max(0, Math.min(1, Number(entry.volume)))
                : safeVol;
            out[k] = { enabled: en, volume: vol };
        }
        return out;
    }

    getEventConfig(sound) {
        const all = this._readAllConfig();
        return all[sound] || { enabled: true, volume: 0.7 };
    }

    setEventConfig(sound, enabled, volume) {
        if (!SOUND_EVENTS.includes(sound)) return;
        const all = this._readAllConfig();
        const cur = all[sound] || { enabled: true, volume: 0.7 };
        all[sound] = {
            enabled: enabled !== undefined ? Boolean(enabled) : cur.enabled,
            volume: volume !== undefined && !isNaN(Number(volume))
                ? Math.max(0, Math.min(1, Number(volume)))
                : cur.volume
        };
        localStorage.setItem(SOUND_CFG_KEY, JSON.stringify(all));
        this._notifySync();
    }

    onConfigChange(fn) {
        if (typeof fn === "function") this._syncListeners.push(fn);
    }

    _notifySync() {
        for (const fn of this._syncListeners) {
            try { fn(); } catch (_e) {}
        }
    }

    play(sound, opts = {}) {
        const force = Boolean(opts && opts.force);
        if (!force && typeof sound_enabled !== "undefined" && sound_enabled === false) {
            return;
        }
        const cfg = this.getEventConfig(sound);
        if (!force && !cfg.enabled) {
            return;
        }
        let s = this.sounds.get(sound);
        if (s === undefined) return;
        const vol = force && cfg.volume === 0 ? 0.5 : cfg.volume;
        try {
            s = s.cloneNode();
            s.volume = Math.max(0, Math.min(1, Number(vol)));
            const p = s.play();
            if (p && typeof p.catch === "function") {
                p.catch(() => {});
            }
        } catch (_e) {}
    }
}

const sounds = new Sounds();
export { sounds, SOUND_EVENTS };
