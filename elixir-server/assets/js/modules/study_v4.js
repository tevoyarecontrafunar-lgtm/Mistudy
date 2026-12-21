const Chess = require("chess.js");
import { turn_color, san_to_uci, uci_to_san, setup_chess } from "./chess_utils.js";
import { string_hash } from "./hash.js";
import { load_saved_trees, save_trees_storage } from "./localstorage.js";
import { tree_children, tree_possible_moves, tree_get_node, tree_progress } from "./tree_utils.js";
import { generate_move_trees, annotate_pgn } from "./tree_from_pgn.js";
import { parse_pgn_to_trees_robust, is_cached_trees_healthy, legacy_clean_pgn } from "./pgn_v52.js";
import { ground_move, ground_set_moves, ground_init_state, ground_undo_last_move } from "./ground.js";
import { set_text, clear_all_text, info_div, success_div, error_div } from "./info_boxes.js";
import { sounds } from "./sounds.js";
import { compute_study_srs_summary, stop_line_playback } from "./study_extras.js";

const DEFAULT_START_FEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";

// ============================================================================
// 1. TACTICS MODE ([FEN "..."] PGN PUZZLES)
// ============================================================================

let tactics_mode_active = false;
let tactics_first_move_opp = false;
let tactics_puzzle_assisted = false;

export function init_tactics_mode_state() {
    const lsKey = "tactics_mode_" + (window.study_id || "default");
    const saved = localStorage.getItem(lsKey);
    if (window.is_tactics_study) {
        tactics_mode_active = saved === null ? true : saved === "true";
    } else {
        tactics_mode_active = saved === "true";
    }
    sync_tactics_ui();
}

export function is_tactics_mode() {
    if (window.MIXED_SESSION_MODE && window.trees && window.trees[window.chapter] && window.trees[window.chapter]._source) {
        if (window.trees[window.chapter]._source.is_tactics) return true;
    }
    return tactics_mode_active;
}

export function is_tactics_first_move_opponent() {
    return tactics_first_move_opp;
}

export function is_tactics_assisted() {
    return tactics_puzzle_assisted;
}

export function mark_tactics_assisted() {
    if (is_tactics_mode()) {
        tactics_puzzle_assisted = true;
    }
}

export function reset_tactics_attempt() {
    tactics_puzzle_assisted = false;
}

export function resolve_chapter_training_color(tree, defaultBaseColor) {
    if (!tree) return defaultBaseColor || "white";
    const src = tree._source;
    const baseCol = (src && src.study_color) ? src.study_color : (defaultBaseColor || "white");
    const useTactics = (src && src.is_tactics) || tactics_mode_active;
    if (!useTactics) {
        return baseCol;
    }
    const fen = (tree.headers && tree.headers.FEN) || DEFAULT_START_FEN;
    const fenSide = (fen.split(" ")[1] === "b") ? "black" : "white";
    if (tactics_first_move_opp && tree.root && tree.root[0] && tree.root[0].children && tree.root[0].children.length > 0) {
        return fenSide === "white" ? "black" : "white";
    }
    return fenSide;
}

function sync_tactics_ui() {
    const btn = document.getElementById("toggle_tactics_mode_btn");
    const bar = document.getElementById("study_tactics_bar");
    const firstBtn = document.getElementById("tactics_first_move_btn");
    const active = is_tactics_mode();
    if (btn) btn.classList.toggle("active", active);
    if (bar) bar.classList.toggle("hidden", !active);
    if (firstBtn) {
        const selfLbl = (window.i18n && window.i18n.tactics_first_self) || "1ª jug: Tú";
        const oppLbl = (window.i18n && window.i18n.tactics_first_opp) || "1ª jug: Rival";
        firstBtn.innerText = tactics_first_move_opp ? oppLbl : selfLbl;
        firstBtn.classList.toggle("active", tactics_first_move_opp);
    }
}

export function setup_tactics_controls(deps) {
    // deps: { onRestartChapter, onPlaySolution, onNextChapter }
    const toggleBtn = document.getElementById("toggle_tactics_mode_btn");
    const hintBtn = document.getElementById("tactics_hint_btn");
    const solBtn = document.getElementById("tactics_solution_btn");
    const firstBtn = document.getElementById("tactics_first_move_btn");
    const nextBtn = document.getElementById("tactics_next_btn");

    if (toggleBtn) {
        toggleBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            tactics_mode_active = !tactics_mode_active;
            localStorage.setItem("tactics_mode_" + (window.study_id || "default"), String(tactics_mode_active));
            sync_tactics_ui();
            if (deps.onRestartChapter) deps.onRestartChapter();
        };
    }

    if (firstBtn) {
        firstBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            tactics_first_move_opp = !tactics_first_move_opp;
            sync_tactics_ui();
            if (deps.onRestartChapter) deps.onRestartChapter();
        };
    }

    if (hintBtn) {
        hintBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            tactics_puzzle_assisted = true;
            const possible = tree_possible_moves(window.curr_move);
            if (possible && possible.length > 0 && window.chess && window.ground) {
                try {
                    const ft = san_to_uci(window.chess, possible[0].move);
                    window.ground.setShapes([{ orig: ft.from, brush: "yellow" }]);
                } catch (_e) {}
            }
        };
    }

    if (solBtn) {
        solBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            tactics_puzzle_assisted = true;
            if (deps.onPlaySolution) deps.onPlaySolution();
        };
    }

    if (nextBtn) {
        nextBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (deps.onNextChapter) deps.onNextChapter();
        };
    }

    const bar = document.getElementById("study_tactics_bar");
    if (bar) bar.onclick = (e) => e.stopPropagation();
}

export function refresh_tactics_ui_for_chapter() {
    sync_tactics_ui();
}

// ============================================================================
// 2. BLINDFOLD MODE ("JUGAR A CIEGAS" + PEEK 1.5s + SAN/COORDINATE INPUT)
// ============================================================================

let blindfold_active = false;
let blindfold_submode = "last"; // "last" | "empty"
let blindfold_peek_timer = null;

function apply_blindfold_dom() {
    const cg = document.getElementById("chessground");
    const btn = document.getElementById("toggle_blindfold_btn");
    const bar = document.getElementById("study_blindfold_bar");

    if (btn) btn.classList.toggle("active", blindfold_active);
    if (bar) bar.classList.toggle("hidden", !blindfold_active);
    if (!cg) return;

    cg.classList.remove("blindfold_last", "blindfold_empty");
    if (blindfold_active) {
        cg.classList.add(blindfold_submode === "empty" ? "blindfold_empty" : "blindfold_last");
    }
}

export function toggle_blindfold_mode() {
    blindfold_active = !blindfold_active;
    if (blindfold_peek_timer) {
        clearTimeout(blindfold_peek_timer);
        blindfold_peek_timer = null;
    }
    const cg = document.getElementById("chessground");
    if (cg) cg.classList.remove("blindfold_peeking");
    apply_blindfold_dom();
    if (blindfold_active) {
        const inp = document.getElementById("blindfold_san_input");
        if (inp) inp.focus();
    }
}

export function peek_blindfold_1500ms() {
    if (!blindfold_active) return;
    const cg = document.getElementById("chessground");
    if (!cg) return;
    if (blindfold_peek_timer) clearTimeout(blindfold_peek_timer);
    cg.classList.add("blindfold_peeking");
    blindfold_peek_timer = setTimeout(() => {
        cg.classList.remove("blindfold_peeking");
        blindfold_peek_timer = null;
    }, 1500);
}

function normalize_spanish_or_english_san(raw) {
    let s = String(raw || "").trim();
    if (!s) return "";
    s = s.replace(/0-0-0/g, "O-O-O").replace(/0-0/g, "O-O").replace(/o-o-o/gi, "O-O-O").replace(/o-o/gi, "O-O");
    return s;
}

function spanish_san_to_english(s) {
    // Spanish piece letters: C=Knight(N), A=Bishop(B), T=Rook(R), D=Queen(Q), R=King(K)
    const map = { C: "N", A: "B", T: "R", D: "Q", R: "K" };
    let out = s;
    if (out.length >= 2 && map[out[0]]) {
        out = map[out[0]] + out.slice(1);
    }
    // Promotion e.g. e8=D or exd8=C
    out = out.replace(/=([CATDR])\b/, (_, p) => "=" + (map[p] || p));
    return out;
}

export function parse_and_submit_blindfold_move(rawInput, playOrigDestFn) {
    const cleaned = normalize_spanish_or_english_san(rawInput);
    if (!cleaned || !window.chess) return false;

    const legalVerbose = window.chess.moves({ verbose: true });
    const stripChecks = (x) => x.replace(/[+#!?]+$/g, "");

    let matched = null;
    const candidatesToTry = [cleaned, spanish_san_to_english(cleaned)];

    // 1. Exact SAN match (with or without +/#)
    for (const cand of candidatesToTry) {
        matched = legalVerbose.find(m => m.san === cand || stripChecks(m.san) === stripChecks(cand));
        if (matched) break;
    }

    // 2. Coordinate UCI match (e.g. e2e4, e2-e4, g1f3, e7e8q)
    if (!matched) {
        const uciClean = cleaned.replace(/[-x:\s]/gi, "").toLowerCase();
        if (/^[a-h][1-8][a-h][1-8][qrbncatd]?$/.test(uciClean)) {
            const from = uciClean.slice(0, 2);
            const to = uciClean.slice(2, 4);
            matched = legalVerbose.find(m => m.from === from && m.to === to);
        }
    }

    // 3. Case-insensitive fallback (avoiding b-pawn vs Bishop ambiguity unless unambiguous)
    if (!matched) {
        for (const cand of candidatesToTry) {
            const low = stripChecks(cand).toLowerCase();
            matched = legalVerbose.find(m => stripChecks(m.san).toLowerCase() === low);
            if (matched) break;
        }
    }

    if (!matched) {
        const msg = ((window.i18n && window.i18n.blindfold_illegal_san) || "Jugada ilegal en esta posición:") + ` "${cleaned}"`;
        set_text(error_div, msg);
        return false;
    }

    playOrigDestFn(matched.from, matched.to);
    return true;
}

export function setup_blindfold_controls(playOrigDestFn) {
    const toggleBtn = document.getElementById("toggle_blindfold_btn");
    const subSelect = document.getElementById("blindfold_submode");
    const peekBtn = document.getElementById("blindfold_peek_btn");
    const sanInput = document.getElementById("blindfold_san_input");
    const sanSubmit = document.getElementById("blindfold_san_submit");
    const bar = document.getElementById("study_blindfold_bar");

    if (bar) bar.onclick = (e) => e.stopPropagation();
    if (toggleBtn) {
        toggleBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_blindfold_mode();
        };
    }
    if (subSelect) {
        subSelect.onchange = () => {
            blindfold_submode = subSelect.value === "empty" ? "empty" : "last";
            apply_blindfold_dom();
        };
    }
    if (peekBtn) {
        peekBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            peek_blindfold_1500ms();
        };
    }
    const doSubmit = () => {
        if (!sanInput) return;
        const val = sanInput.value.trim();
        if (!val) return;
        if (parse_and_submit_blindfold_move(val, playOrigDestFn)) {
            sanInput.value = "";
        }
        sanInput.focus();
    };
    if (sanSubmit) {
        sanSubmit.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            doSubmit();
        };
    }
    if (sanInput) {
        sanInput.addEventListener("keydown", (e) => {
            if (e.key === "Enter") {
                e.preventDefault();
                e.stopPropagation();
                doSubmit();
            }
        });
    }
}

export function reapply_blindfold_after_board_reset() {
    apply_blindfold_dom();
}

// ============================================================================
// 3. CONFIGURABLE BLITZ MOVE TIMER ("TEMPORIZADOR POR JUGADA")
// ============================================================================

let blitz_enabled = false;
let blitz_paused = false;
let blitz_limit_sec = 10;
let blitz_remaining_ms = 10000;
let blitz_armed = false;
let blitz_interval_id = null;
let blitz_timeout_cb = null;

function sync_blitz_select_dom() {
    const sel = document.getElementById("blitz_trainer_select");
    if (!sel) return;
    if (!blitz_enabled) {
        sel.value = "0";
        return;
    }
    const secStr = String(blitz_limit_sec);
    const std = ["5", "10", "15", "30"];
    if (std.includes(secStr)) {
        sel.value = secStr;
    } else {
        let opt = sel.querySelector('option[data-custom="1"]');
        if (!opt) {
            opt = document.createElement("option");
            opt.setAttribute("data-custom", "1");
            sel.appendChild(opt);
        }
        opt.value = secStr;
        opt.innerText = `⏱ ${secStr}s`;
        sel.value = secStr;
    }
}

function render_blitz_timer_dom() {
    const countdownEl = document.getElementById("blitz_timer_countdown");
    const fillEl = document.getElementById("blitz_timer_fill");
    const pauseBtn = document.getElementById("blitz_timer_pause_btn");
    const boardWrap = document.getElementById("board_blitz_bar_wrap");
    const boardFill = document.getElementById("board_blitz_bar_fill");
    const boardLabel = document.getElementById("board_blitz_bar_label");

    const totalMs = Math.max(1000, blitz_limit_sec * 1000);
    const remSec = Math.max(0, blitz_remaining_ms / 1000);
    const pct = Math.max(0, Math.min(100, (blitz_remaining_ms / totalMs) * 100));

    if (countdownEl) {
        countdownEl.innerText = `${remSec.toFixed(1)}s`;
        countdownEl.classList.toggle("timer_danger", pct <= 25);
    }
    if (fillEl) {
        fillEl.style.width = `${pct}%`;
        fillEl.classList.toggle("warn", pct > 25 && pct <= 55);
        fillEl.classList.toggle("danger", pct <= 25);
    }
    if (pauseBtn) {
        pauseBtn.innerText = blitz_paused ? "▶" : "⏸";
    }
    if (boardWrap) {
        boardWrap.classList.toggle("hidden", !blitz_enabled);
    }
    if (boardFill) {
        boardFill.style.width = `${pct}%`;
        boardFill.classList.toggle("warn", pct > 25 && pct <= 55);
        boardFill.classList.toggle("danger", pct <= 25);
    }
    if (boardLabel) {
        boardLabel.innerText = `${remSec.toFixed(1)}s`;
        boardLabel.classList.toggle("timer_danger", pct <= 25);
    }
}

function ensure_blitz_loop() {
    if (blitz_interval_id) return;
    let lastTick = Date.now();
    blitz_interval_id = setInterval(() => {
        const now = Date.now();
        const dt = now - lastTick;
        lastTick = now;
        if (!blitz_enabled || blitz_paused || !blitz_armed || sparring_active) return;

        blitz_remaining_ms = Math.max(0, blitz_remaining_ms - dt);
        render_blitz_timer_dom();

        if (blitz_remaining_ms <= 0) {
            blitz_armed = false;
            if (blitz_timeout_cb) blitz_timeout_cb();
        }
    }, 100);
}

export function arm_blitz_timer_for_turn() {
    blitz_remaining_ms = Math.max(1, blitz_limit_sec) * 1000;
    const children = window.curr_move ? tree_children(window.curr_move) : [];
    blitz_armed = Boolean(blitz_enabled && !sparring_active && children && children.length > 0);
    render_blitz_timer_dom();
}

export function disarm_blitz_timer() {
    blitz_armed = false;
}

export function toggle_blitz_timer() {
    blitz_enabled = !blitz_enabled;
    const btn = document.getElementById("toggle_blitz_timer_btn");
    const bar = document.getElementById("study_timer_bar");
    if (btn) btn.classList.toggle("active", blitz_enabled);
    if (bar) bar.classList.toggle("hidden", !blitz_enabled);

    if (blitz_enabled) {
        blitz_paused = false;
        ensure_blitz_loop();
        arm_blitz_timer_for_turn();
    } else {
        blitz_armed = false;
        render_blitz_timer_dom();
    }
    sync_blitz_select_dom();
}

export function setup_blitz_timer_controls(onTimeoutFn) {
    blitz_timeout_cb = onTimeoutFn;
    const savedSec = parseFloat(localStorage.getItem("listudy_blitz_sec") || "10");
    if (!isNaN(savedSec) && savedSec >= 1 && savedSec <= 600) {
        blitz_limit_sec = savedSec;
    }
    blitz_remaining_ms = blitz_limit_sec * 1000;

    const toggleBtn = document.getElementById("toggle_blitz_timer_btn");
    const bar = document.getElementById("study_timer_bar");
    const customInp = document.getElementById("blitz_timer_custom_sec");
    const pauseBtn = document.getElementById("blitz_timer_pause_btn");
    const blitzSel = document.getElementById("blitz_trainer_select");
    const presets = document.querySelectorAll(".blitz_preset_pill");

    if (bar) bar.onclick = (e) => e.stopPropagation();
    if (customInp) customInp.value = String(blitz_limit_sec);

    const applyNewLimit = (sec) => {
        const clean = Math.max(1, Math.min(600, Number(sec) || 10));
        blitz_limit_sec = clean;
        localStorage.setItem("listudy_blitz_sec", String(clean));
        if (customInp) customInp.value = String(clean);
        presets.forEach(p => p.classList.toggle("active", Number(p.getAttribute("data-sec")) === clean));
        arm_blitz_timer_for_turn();
        sync_blitz_select_dom();
    };

    presets.forEach(p => {
        p.classList.toggle("active", Number(p.getAttribute("data-sec")) === blitz_limit_sec);
        p.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            applyNewLimit(Number(p.getAttribute("data-sec")));
        };
    });

    if (customInp) {
        customInp.onchange = () => applyNewLimit(parseFloat(customInp.value));
    }

    if (pauseBtn) {
        pauseBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            blitz_paused = !blitz_paused;
            render_blitz_timer_dom();
        };
    }

    if (toggleBtn) {
        toggleBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_blitz_timer();
        };
    }

    if (blitzSel) {
        blitzSel.onchange = () => {
            const val = parseFloat(blitzSel.value);
            if (isNaN(val) || val <= 0) {
                if (blitz_enabled) toggle_blitz_timer();
                else sync_blitz_select_dom();
            } else {
                applyNewLimit(val);
                if (!blitz_enabled) {
                    toggle_blitz_timer();
                }
            }
        };
    }

    render_blitz_timer_dom();
    sync_blitz_select_dom();
}

// ============================================================================
// 4. CONTINUE VS STOCKFISH MIDDLEGAME SPARRING ("SEGUIR VS STOCKFISH")
// ============================================================================

let sparring_active = false;
let sparring_worker = null;
let sparring_base_fen = DEFAULT_START_FEN;
let sparring_base_access = null;
let sparring_player_color = "white";

export function is_sparring_active() {
    return sparring_active;
}

function get_sparring_elo_cfg() {
    const sel = document.getElementById("sparring_elo_select");
    const elo = sel ? parseInt(sel.value, 10) : 1700;
    switch (elo) {
        case 1100: return { skill: 1, depth: 3, movetime: 0 };
        case 1400: return { skill: 5, depth: 5, movetime: 0 };
        case 1700: return { skill: 10, depth: 8, movetime: 0 };
        case 2000: return { skill: 15, depth: 11, movetime: 0 };
        case 2300: return { skill: 18, depth: 14, movetime: 0 };
        default:   return { skill: 20, depth: 0, movetime: 850 };
    }
}

function set_sparring_status(txt) {
    const el = document.getElementById("sparring_status_text");
    if (el) el.innerText = txt;
}

function ensure_sparring_worker() {
    if (sparring_worker) return sparring_worker;
    const wasmOk = typeof WebAssembly === "object" &&
        WebAssembly.validate(Uint8Array.of(0x0, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00));
    sparring_worker = new Worker(wasmOk ? "/stockfish/js/stockfish.wasm.js" : "/stockfish/js/stockfish.js");
    sparring_worker.onmessage = (e) => {
        const line = typeof e.data === "string" ? e.data : "";
        if (!sparring_active || !line.startsWith("bestmove ")) return;
        const best = line.split(/\s+/)[1];
        if (!best || best === "(none)" || best.length < 4 || !window.chess) return;

        const from = best.slice(0, 2);
        const to = best.slice(2, 4);
        const promo = best.length >= 5 ? best[4].toLowerCase() : "q";
        const mv = window.chess.move({ from, to, promotion: promo });
        if (!mv) return;
        ground_move(mv, window.chess);
        ground_set_moves();
        check_sparring_game_status(mv.san);
    };
    sparring_worker.postMessage("uci");
    return sparring_worker;
}

function check_sparring_game_status(lastSan = "") {
    if (!window.chess) return false;
    if (window.chess.game_over()) {
        let reason = "1/2-1/2";
        if (window.chess.in_checkmate()) {
            reason = turn_color(window.chess) === "white" ? "0-1 (Mate)" : "1-0 (Mate)";
        }
        const prefix = (window.i18n && window.i18n.sf_game_over) || "Partida finalizada:";
        set_sparring_status(`${prefix} ${reason}`);
        return true;
    }
    set_sparring_status(lastSan ? `Stockfish: ${lastSan} — Tu turno` : "Tu turno en el medio juego");
    return false;
}

function request_sparring_ai_reply() {
    if (!sparring_active || !window.chess || window.chess.game_over()) return;
    const worker = ensure_sparring_worker();
    const cfg = get_sparring_elo_cfg();
    set_sparring_status("Stockfish pensando...");
    worker.postMessage("stop");
    worker.postMessage(`setoption name Skill Level value ${cfg.skill}`);
    worker.postMessage(`position fen ${window.chess.fen()}`);
    if (cfg.depth > 0) {
        worker.postMessage(`go depth ${cfg.depth}`);
    } else {
        worker.postMessage(`go movetime ${cfg.movetime}`);
    }
}

export function start_sparring_from_current_position() {
    if (!window.chess || !window.ground) return;
    stop_line_playback(true);
    disarm_blitz_timer();

    sparring_active = true;
    sparring_base_fen = window.chess.fen();
    sparring_base_access = window.curr_move ? [...window.curr_move] : [Number(window.chapter || 0)];
    sparring_player_color = window.color || "white";

    const box = document.getElementById("study_sparring_box");
    const btn = document.getElementById("continue_vs_sf_btn");
    if (box) box.classList.remove("hidden");
    if (btn) btn.classList.add("active_tool");

    window.ground.setShapes([]);
    ground_set_moves();
    clear_all_text();

    if (!check_sparring_game_status()) {
        if (turn_color(window.chess) !== sparring_player_color) {
            request_sparring_ai_reply();
        }
    }
}

export function handle_sparring_move(orig, dest) {
    if (!sparring_active || !window.chess) return;
    let mv = window.chess.move({ from: orig, to: dest, promotion: "q" });
    if (!mv) {
        ground_undo_last_move();
        ground_set_moves();
        return;
    }
    ground_move(mv, window.chess);
    ground_set_moves();
    if (!check_sparring_game_status()) {
        request_sparring_ai_reply();
    }
}

export function exit_sparring_mode(jumpToAccessFn) {
    if (!sparring_active) return;
    sparring_active = false;
    if (sparring_worker) {
        try { sparring_worker.postMessage("stop"); } catch (_e) {}
    }
    const box = document.getElementById("study_sparring_box");
    const btn = document.getElementById("continue_vs_sf_btn");
    if (box) box.classList.add("hidden");
    if (btn) btn.classList.remove("active_tool");

    if (jumpToAccessFn && sparring_base_access) {
        jumpToAccessFn(sparring_base_access);
    }
}

export function setup_sparring_controls(jumpToAccessFn) {
    const startBtn = document.getElementById("continue_vs_sf_btn");
    const undoBtn = document.getElementById("sparring_undo_btn");
    const resetBtn = document.getElementById("sparring_reset_btn");
    const exitBtn = document.getElementById("sparring_exit_btn");
    const box = document.getElementById("study_sparring_box");

    if (box) box.onclick = (e) => e.stopPropagation();

    if (startBtn) {
        startBtn.onclick = (e) => {
            e.preventDefault();
            if (sparring_active) {
                exit_sparring_mode(jumpToAccessFn);
            } else {
                start_sparring_from_current_position();
            }
        };
    }

    if (undoBtn) {
        undoBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (!sparring_active || !window.chess) return;
            if (sparring_worker) sparring_worker.postMessage("stop");
            const hist = window.chess.history();
            if (hist.length >= 2) {
                window.chess.undo();
                window.chess.undo();
            } else if (hist.length === 1) {
                window.chess.undo();
            }
            window.ground.set({ fen: window.chess.fen(), turnColor: turn_color(window.chess) });
            reapply_blindfold_after_board_reset();
            ground_set_moves();
            check_sparring_game_status();
        };
    }

    if (resetBtn) {
        resetBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (!sparring_active) return;
            if (sparring_worker) sparring_worker.postMessage("stop");
            setup_chess(sparring_base_fen);
            ground_init_state(sparring_base_fen);
            reapply_blindfold_after_board_reset();
            ground_set_moves();
            if (!check_sparring_game_status() && turn_color(window.chess) !== sparring_player_color) {
                request_sparring_ai_reply();
            }
        };
    }

    if (exitBtn) {
        exitBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            exit_sparring_mode(jumpToAccessFn);
        };
    }
}

// ============================================================================
// 5. VISUAL NOTES & ARROWS EDITOR ("EDITOR VISUAL DE NOTAS Y FLECHAS")
// ============================================================================

let notes_editor_open = false;
let active_brush_color = "green"; // "green" | "red" | "blue" | "yellow"
let suppress_shape_sync = false;
let notes_dirty = false;

const BRUSH_TO_CAL_LETTER = {
    green: "G", pgn_green: "G",
    red: "R", pgn_red: "R",
    blue: "B", pgn_blue: "B",
    yellow: "Y", pgn_yellow: "Y"
};

function get_current_target_comments_holder() {
    if (!window.trees || !window.curr_move) return null;
    const ch = Number(window.curr_move[0]);
    const tr = window.trees[ch];
    if (!tr) return null;
    if (window.curr_move.length <= 1) {
        return { isRoot: true, holder: tr, label: (window.i18n && window.i18n.tree_start_label) || "[Inicio]" };
    }
    const node = tree_get_node(window.curr_move);
    if (!node) return null;
    const ply = window.curr_move.length - 2;
    const moveNum = 1 + Math.floor(ply / 2);
    const lbl = ply % 2 === 0 ? `${moveNum}. ${node.move}` : `${moveNum}... ${node.move}`;
    return { isRoot: false, holder: node, label: lbl };
}

function read_holder_annotation(holder) {
    const res = { text: "", cal: [], csl: [] };
    if (!holder || !Array.isArray(holder.comments)) return res;
    const texts = [];
    for (const c of holder.comments) {
        if (!c) continue;
        if (c.text && c.text.trim()) texts.push(c.text.trim());
        if (Array.isArray(c.commands)) {
            for (const cmd of c.commands) {
                if (cmd.key === "cal" && Array.isArray(cmd.values)) res.cal.push(...cmd.values);
                if (cmd.key === "csl" && Array.isArray(cmd.values)) res.csl.push(...cmd.values);
            }
        }
    }
    res.text = texts.join("\n");
    return res;
}

function write_holder_annotation(holder, text, calArr, cslArr) {
    if (!holder) return;
    const cleanText = String(text || "").replace(/[{}]/g, "").trim();
    const commands = [];
    if (calArr && calArr.length > 0) commands.push({ key: "cal", values: Array.from(new Set(calArr)) });
    if (cslArr && cslArr.length > 0) commands.push({ key: "csl", values: Array.from(new Set(cslArr)) });

    if (!cleanText && commands.length === 0) {
        holder.comments = [];
        return;
    }
    const commentObj = {};
    if (cleanText) commentObj.text = cleanText;
    if (commands.length > 0) commentObj.commands = commands;
    holder.comments = [commentObj];
}

export function sync_notes_editor_with_current_node() {
    const lblEl = document.getElementById("notes_move_label");
    const txtEl = document.getElementById("notes_comment_input");
    const statusEl = document.getElementById("notes_status_msg");
    if (!lblEl || !txtEl) return;

    const target = get_current_target_comments_holder();
    if (!target) return;
    const ann = read_holder_annotation(target.holder);
    lblEl.innerText = target.label;
    txtEl.value = ann.text;
    notes_dirty = false;
    if (statusEl) statusEl.innerText = "";
}

export async function flush_pending_notes_if_needed(saveAllTreesToDiskPgnFn) {
    if (!notes_dirty || window.MIXED_SESSION_MODE || typeof saveAllTreesToDiskPgnFn !== "function") {
        return;
    }
    const target = get_current_target_comments_holder();
    const txtEl = document.getElementById("notes_comment_input");
    const statusEl = document.getElementById("notes_status_msg");
    if (target) {
        const curAnn = read_holder_annotation(target.holder);
        const newText = txtEl ? txtEl.value : curAnn.text;
        write_holder_annotation(target.holder, newText, curAnn.cal, curAnn.csl);
    }
    await saveAllTreesToDiskPgnFn();
    notes_dirty = false;
    if (statusEl) statusEl.innerText = "✓ Guardado";
}

export function toggle_notes_editor() {
    if (window.MIXED_SESSION_MODE) return;
    notes_editor_open = !notes_editor_open;
    const btn = document.getElementById("toggle_notes_editor_btn");
    const box = document.getElementById("study_notes_editor_box");
    if (btn) btn.classList.toggle("active", notes_editor_open);
    if (box) box.classList.toggle("hidden", !notes_editor_open);
    if (notes_editor_open) {
        sync_notes_editor_with_current_node();
    }
}

export function setup_visual_notes_editor(deps) {
    // deps: { saveAllTreesToDiskPgn, refreshBoardAnnotations }
    if (window.MIXED_SESSION_MODE) return;

    const toggleBtn = document.getElementById("toggle_notes_editor_btn");
    const box = document.getElementById("study_notes_editor_box");
    const clearBtn = document.getElementById("notes_clear_shapes_btn");
    const saveBtn = document.getElementById("notes_save_btn");
    const txtEl = document.getElementById("notes_comment_input");
    const statusEl = document.getElementById("notes_status_msg");
    const brushBtns = document.querySelectorAll(".notes_brush_pill");

    if (box) box.onclick = (e) => e.stopPropagation();
    if (toggleBtn) {
        toggleBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_notes_editor();
        };
    }

    if (txtEl) {
        txtEl.addEventListener("input", () => {
            notes_dirty = true;
            if (statusEl) statusEl.innerText = "● Pendiente guardar PGN";
        });
    }

    brushBtns.forEach(b => {
        b.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            active_brush_color = b.getAttribute("data-brush-color") || "green";
            brushBtns.forEach(x => x.classList.toggle("active", x === b));
        };
    });

    // Override plain right-click brush color on #chessground with active palette color
    const cg = document.getElementById("chessground");
    if (cg) {
        cg.addEventListener("mousedown", (e) => {
            if (e.button === 2 && !e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) {
                setTimeout(() => {
                    if (window.ground && window.ground.state && window.ground.state.drawable && window.ground.state.drawable.current) {
                        window.ground.state.drawable.current.brush = active_brush_color;
                    }
                }, 0);
            }
        });
    }

    window.on_ground_shapes_changed = (shapes) => {
        if (suppress_shape_sync || sparring_active) return;
        const target = get_current_target_comments_holder();
        if (!target) return;

        const cal = [];
        const csl = [];
        for (const s of (shapes || [])) {
            const letter = BRUSH_TO_CAL_LETTER[s.brush];
            if (!letter || !s.orig) continue;
            if (s.dest && s.dest !== s.orig) {
                cal.push(`${letter}${s.orig}${s.dest}`);
            } else {
                csl.push(`${letter}${s.orig}`);
            }
        }

        const curAnn = read_holder_annotation(target.holder);
        const currentText = (notes_editor_open && txtEl) ? txtEl.value : curAnn.text;
        write_holder_annotation(target.holder, currentText, cal, csl);
        notes_dirty = true;
        if (statusEl) statusEl.innerText = "● Pendiente guardar PGN";
    };

    if (clearBtn) {
        clearBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            const target = get_current_target_comments_holder();
            if (!target) return;
            const currentText = txtEl ? txtEl.value : "";
            write_holder_annotation(target.holder, currentText, [], []);
            notes_dirty = true;
            suppress_shape_sync = true;
            try {
                if (deps.refreshBoardAnnotations) deps.refreshBoardAnnotations();
            } finally {
                suppress_shape_sync = false;
            }
            if (statusEl) statusEl.innerText = "● Flechas borradas (pulsa Guardar)";
        };
    }

    if (saveBtn) {
        saveBtn.onclick = async (e) => {
            e.preventDefault();
            e.stopPropagation();
            const target = get_current_target_comments_holder();
            if (!target) return;
            const curAnn = read_holder_annotation(target.holder);
            const newText = txtEl ? txtEl.value : curAnn.text;
            write_holder_annotation(target.holder, newText, curAnn.cal, curAnn.csl);

            saveBtn.disabled = true;
            try {
                if (deps.saveAllTreesToDiskPgn) {
                    await deps.saveAllTreesToDiskPgn();
                }
                notes_dirty = false;
                if (deps.refreshBoardAnnotations) {
                    deps.refreshBoardAnnotations();
                }
                const okMsg = (window.i18n && window.i18n.notes_saved_msg) || "✓ Guardado en PGN.";
                if (statusEl) statusEl.innerText = "✓ Guardado";
                set_text(success_div, okMsg);
            } catch (err) {
                set_text(error_div, "Error: " + err.message);
            } finally {
                saveBtn.disabled = false;
            }
        };
    }
}

// ============================================================================
// 6. PERSISTENT STATS & ERROR TRACKING ("ESTADISTICAS Y TOP 10 FALLOS")
// ============================================================================

export function record_training_move_stat(access, sanPlayedOrNull, isCorrect, chapterNameFn) {
    if (!Array.isArray(access) || access.length === 0 || !window.trees) return;
    const ch = Number(access[0]);
    const tr = window.trees[ch];
    if (!tr) return;

    const children = tree_children(access);
    if (Array.isArray(children)) {
        if (isCorrect && sanPlayedOrNull) {
            const node = children.find(c => c && c.move === sanPlayedOrNull);
            if (node) node.attempts = (node.attempts || 0) + 1;
        } else if (!isCorrect) {
            for (const node of children) {
                if (node) {
                    node.attempts = (node.attempts || 0) + 1;
                    node.errors = (node.errors || 0) + 1;
                    node.last_err_at = Date.now();
                }
            }
        }
    }

    if (typeof window.incrementDailyGoalCounter === "function") {
        try { window.incrementDailyGoalCounter(); } catch (_e) {}
    }

    if (!window.LISTUDY_PORTABLE) return;

    const src = tr._source;
    const realStudyId = src ? src.study_id : window.study_id;
    const realStudySlug = src ? src.study_slug : (window.study_slug || window.study_id);
    const realStudyTitle = src ? src.study_title : (window.study_title_meta || "");
    const realEco = src ? (src.eco_code || "") : (window.study_eco_code || "");
    const realChIdx = src ? src.orig_chapter_idx : ch;
    const relAccess = [realChIdx, ...access.slice(1)];

    const ply = access.length - 1;
    const moveNum = 1 + Math.floor(ply / 2);
    const expectedSan = Array.isArray(children) ? children.map(c => c.move).join(" / ") : "";
    const hist = window.chess ? window.chess.history() : [];
    const trailParts = [];
    for (let i = 0; i < hist.length; ++i) {
        const mn = 1 + Math.floor(i / 2);
        trailParts.push(i % 2 === 0 ? `${mn}.${hist[i]}` : hist[i]);
    }

    const payload = {
        study_id: realStudyId,
        study_slug: realStudySlug,
        study_title: realStudyTitle,
        eco_code: realEco,
        chapter_idx: realChIdx,
        chapter_name: chapterNameFn ? chapterNameFn(ch) : `Cap. ${realChIdx + 1}`,
        access_path: relAccess.join(","),
        move_num: moveNum,
        expected_san: expectedSan,
        move_trail: trailParts.slice(-10).join(" "),
        fen: window.chess ? window.chess.fen() : "",
        correct: Boolean(isCorrect)
    };

    fetch("/api/stats/record", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
    }).catch(() => {});
}

// ============================================================================
// 7. CONTINUOUS MIXED REVIEW ("🎲 REPASAR AL AZAR" & "🎯 REPASAR SELECCION")
// ============================================================================

function shuffleArray(arr) {
    for (let i = arr.length - 1; i > 0; --i) {
        const j = Math.floor(Math.random() * (i + 1));
        [arr[i], arr[j]] = [arr[j], arr[i]];
    }
    return arr;
}

function isTreePracticed(tree) {
    if (!tree || !tree.root || !tree.root[0]) return false;
    const prog = tree_progress(tree.root[0]);
    if (prog[0] > 0) return true;
    let seen = false;
    function walk(nodes) {
        if (!Array.isArray(nodes) || seen) return;
        for (const n of nodes) {
            if (!n) continue;
            if ((n.value && n.value > 0) || n.due || n.attempts || n.errors) {
                seen = true;
                return;
            }
            if (n.children) walk(n.children);
        }
    }
    walk(tree.root);
    return seen;
}

export async function load_mixed_session_trees(cleanPgnFn) {
    const mode = window.MIXED_SESSION_KIND || "random";
    const loc = window.LISTUDY_LOCALE || "es";

    const catResp = await fetch(`/api/studies/catalog?include_pgn=1&locale=${encodeURIComponent(loc)}`, { cache: "no-store" });
    const catData = await catResp.json();
    const catalogStudies = (catData && catData.studies) || [];

    // Parse/load full saved trees per study
    const loadedStudiesMap = {};
    for (const st of catalogStudies) {
        if (!st.pgn || !st.pgn.trim()) continue;
        const cleaned = cleanPgnFn(st.pgn);
        const hash = string_hash(cleaned + st.color) + 3;
        const legacyHash = string_hash(legacy_clean_pgn(st.pgn) + st.color) + 3;
        let studyTrees = await load_saved_trees(st.id, hash, legacyHash);
        if (!studyTrees || !is_cached_trees_healthy(studyTrees, st.pgn)) {
            try {
                studyTrees = parse_pgn_to_trees_robust(st.pgn);
            } catch (_e) {
                studyTrees = [];
            }
        }
        if (studyTrees.length > 0) {
            loadedStudiesMap[st.id] = { meta: st, hash, trees: studyTrees };
        }
    }

    const mixedTrees = [];

    if (mode === "top_errors") {
        const dashResp = await fetch(`/api/stats/dashboard?locale=${encodeURIComponent(loc)}`, { cache: "no-store" });
        const dash = await dashResp.json();
        const topFailed = (dash && dash.top_failed) || [];
        for (const fp of topFailed) {
            const bundle = loadedStudiesMap[fp.study_id];
            if (!bundle || !bundle.trees[fp.chapter_idx]) continue;
            const origTree = bundle.trees[fp.chapter_idx];
            const pathNums = String(fp.access_path || "").split(",").map(x => parseInt(x, 10)).filter(x => !isNaN(x));
            // Wrap shallow reference to same root nodes so mutations persist back to bundle.trees!
            const wrapped = Object.assign({}, origTree, {
                _source: {
                    study_id: bundle.meta.id,
                    study_slug: bundle.meta.slug,
                    study_title: bundle.meta.title,
                    study_color: bundle.meta.color,
                    is_tactics: bundle.meta.is_tactics,
                    eco_code: bundle.meta.eco_code,
                    orig_chapter_idx: fp.chapter_idx,
                    orig_hash: bundle.hash,
                    bundle_ref: bundle,
                    start_random: false,
                    fixed_rel_access: pathNums.slice(1)
                }
            });
            mixedTrees.push(wrapped);
        }
    } else if (mode === "custom") {
        let cfg = null;
        try {
            cfg = JSON.parse(localStorage.getItem("listudy_custom_review_config") || "null");
        } catch (_e) {}
        const items = (cfg && Array.isArray(cfg.items)) ? cfg.items : [];
        const startRandom = !cfg || cfg.start_mode !== "begin";
        for (const it of items) {
            const bundle = loadedStudiesMap[it.study_id];
            if (!bundle || !bundle.trees[it.chapter_idx]) continue;
            const origTree = bundle.trees[it.chapter_idx];
            const wrapped = Object.assign({}, origTree, {
                _source: {
                    study_id: bundle.meta.id,
                    study_slug: bundle.meta.slug,
                    study_title: bundle.meta.title,
                    study_color: bundle.meta.color,
                    is_tactics: bundle.meta.is_tactics,
                    eco_code: bundle.meta.eco_code,
                    orig_chapter_idx: it.chapter_idx,
                    orig_hash: bundle.hash,
                    bundle_ref: bundle,
                    start_random: startRandom
                }
            });
            mixedTrees.push(wrapped);
        }
        if (!cfg || cfg.order_mode !== "seq") {
            shuffleArray(mixedTrees);
        }
    } else {
        // Default: "random" — ALL chapters practiced at least once across all studies (excluding paused)
        for (const studyId of Object.keys(loadedStudiesMap)) {
            const bundle = loadedStudiesMap[studyId];
            for (let chIdx = 0; chIdx < bundle.trees.length; ++chIdx) {
                const origTree = bundle.trees[chIdx];
                const catCh = bundle.meta.chapters && bundle.meta.chapters[chIdx];
                if (origTree.paused || (catCh && catCh.paused) || !origTree.root || origTree.root.length === 0) continue;
                if (isTreePracticed(origTree) || (catCh && catCh.practiced)) {
                    const wrapped = Object.assign({}, origTree, {
                        _source: {
                            study_id: bundle.meta.id,
                            study_slug: bundle.meta.slug,
                            study_title: bundle.meta.title,
                            study_color: bundle.meta.color,
                            is_tactics: bundle.meta.is_tactics,
                            eco_code: bundle.meta.eco_code,
                            orig_chapter_idx: chIdx,
                            orig_hash: bundle.hash,
                            bundle_ref: bundle,
                            start_random: true
                        }
                    });
                    mixedTrees.push(wrapped);
                }
            }
        }
        shuffleArray(mixedTrees);
    }

    if (mixedTrees.length === 0) {
        const emptyNotice = document.getElementById("mixed_empty_notice");
        if (emptyNotice) emptyNotice.classList.remove("hidden");
    }

    return mixedTrees;
}

export function update_mixed_banner_ui(chapterNameFn) {
    if (!window.MIXED_SESSION_MODE || !window.trees || !window.trees[window.chapter]) return;
    const tr = window.trees[window.chapter];
    const src = tr._source;
    if (!src) return;

    const titleEl = document.getElementById("mixed_source_title");
    const metaEl = document.getElementById("mixed_source_meta");
    if (titleEl) titleEl.innerText = src.study_title;
    if (metaEl) {
        const chTitle = chapterNameFn ? chapterNameFn(window.chapter) : `Cap. ${src.orig_chapter_idx + 1}`;
        const sideBadge = src.is_tactics ? "🧩 Táctica" : (window.color === "black" ? "⚫ Negras" : "⚪ Blancas");
        metaEl.innerText = `— ${chTitle} (${sideBadge} • ${Number(window.chapter) + 1}/${window.trees.length})`;
    }
}

export function save_mixed_source_study_progress(immediate = false) {
    if (!window.MIXED_SESSION_MODE || !window.trees || !window.trees[window.chapter]) return;
    const tr = window.trees[window.chapter];
    const src = tr._source;
    if (!src || !src.bundle_ref) return;

    const bundle = src.bundle_ref;
    const summary = compute_study_srs_summary(bundle.trees);
    // Re-restore mixed session summary badges after computing source study summary
    compute_study_srs_summary(window.trees);
    save_trees_storage(src.study_id, src.orig_hash, bundle.trees, immediate, summary);
}
