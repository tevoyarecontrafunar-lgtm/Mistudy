require("regenerator-runtime/runtime"); // required for sleep (https://github.com/babel/babel/issues/9849#issuecomment-487040428)

const Chessground = require('chessground').Chessground;
const Chess = require('chess.js')
import { turn_color, non_turn_color, setup_chess, uci_to_san, cal_to_ucistr, move_to_ucistr } from './modules/chess_utils.js';
import { string_hash } from './modules/hash.js';
import { clear_local_storage, get_option_from_localstorage, load_saved_trees, save_trees_storage } from './modules/localstorage.js';
import { tree_value_add, tree_progress, tree_move_index, tree_children, tree_possible_moves, has_children, tree_value,
         need_hint, update_value, value_sort, tree_get_node, tree_children_filter_sort, tree_get_node_depth,
         tree_get_node_string, tree_size_weighted_random_move, tree_max_num_moves_deep } from './modules/tree_utils.js';
import { generate_move_trees, annotate_pgn } from './modules/tree_from_pgn.js';
import {
    split_pgn_games_robust,
    parse_pgn_to_trees_robust,
    ensure_chapter_tree_validated,
    flip_fen_turn,
    is_cached_trees_healthy,
    legacy_clean_pgn
} from './modules/pgn_v52.js';
import { sleep } from './modules/sleep.js';
import { getRandomIntFromRange } from './modules/random.js';
import { unescape_string } from './modules/security_related.js';
import { ground_init_state, onresize, resize_ground, setup_ground, ground_set_moves,
         ground_undo_last_move, setup_move_handler, setup_click_handler, ground_move,
         create_arrow_from_move, create_pgn_arrow, create_pgn_circle, create_playable_arrow, get_doubled_playable_move_objects } from './modules/ground.js';
import { TextOverlayId, TextOverlayManager } from './modules/overlays.js';
import { set_text, clear_all_text, success_div, info_div, error_div, suggestion_div, warning_div } from './modules/info_boxes.js';
import { array_contains } from './modules/utils.js';
import { sounds } from './modules/sounds.js';
import {
    mark_user_srs_move,
    analyze_chapter_srs,
    compute_study_srs_summary,
    is_smart_review_active,
    pick_next_smart_chapter,
    toggle_smart_review,
    stop_line_playback,
    toggle_line_playback,
    toggle_live_stockfish,
    refresh_live_stockfish_eval,
    register_jump_handler,
    toggle_visual_move_tree,
    render_visual_move_tree_if_open,
    init_split_study_modal,
    setup_keyboard_shortcuts,
    invalidate_chapter_srs_cache
} from './modules/study_extras.js';
import {
    init_tactics_mode_state,
    is_tactics_mode,
    is_tactics_assisted,
    mark_tactics_assisted,
    reset_tactics_attempt,
    resolve_chapter_training_color,
    setup_tactics_controls,
    refresh_tactics_ui_for_chapter,
    toggle_blindfold_mode,
    peek_blindfold_1500ms,
    setup_blindfold_controls,
    reapply_blindfold_after_board_reset,
    arm_blitz_timer_for_turn,
    disarm_blitz_timer,
    toggle_blitz_timer,
    setup_blitz_timer_controls,
    is_sparring_active,
    handle_sparring_move,
    exit_sparring_mode,
    setup_sparring_controls,
    sync_notes_editor_with_current_node,
    flush_pending_notes_if_needed,
    toggle_notes_editor,
    setup_visual_notes_editor,
    record_training_move_stat,
    load_mixed_session_trees,
    update_mixed_banner_ui,
    save_mixed_source_study_progress
} from './modules/study_v4.js';
import {
    hydrate_trees_nags_from_raw_pgn,
    get_v5_depth_limit,
    has_reached_v5_depth_limit,
    init_depth_trainer_controls,
    is_only_key_moves_active,
    is_key_move_node,
    chapter_has_user_key_moves,
    toggle_only_key_moves,
    init_only_key_moves_controls,
    is_alt_move_enabled,
    init_alt_move_controls,
    invalidate_alt_move_index,
    find_alt_move_in_study,
    is_learn_mode_active,
    is_learn_test_phase,
    reset_learn_for_new_chapter,
    on_learn_start_training,
    on_learn_wrong_move,
    on_learn_user_move_correct,
    apply_learn_stage_outcome,
    toggle_learn_mode,
    init_learn_mode_controls,
    sync_pause_chapter_ui,
    init_pause_chapter_controls,
    set_zen_mode,
    toggle_zen_mode,
    init_zen_mode_controls,
    init_quick_utils_and_download
} from './modules/study_v5.js';

if (typeof i18n !== "undefined") {
    window.i18n = i18n;
}
if (typeof study_id !== "undefined") {
    window.study_id = study_id;
}


const mode_free = "free_mode";

const comments_div = "comments";

let combo_count = 0;

/* Suggestions seen during the current session */
let seen_suggestions = [];

// Option to control how quickly the ai plays each move
let move_delay_time_key = "move_delay_time";
let move_delay_time = get_option_from_localstorage(move_delay_time_key, i18n.instant, [i18n.instant, i18n.fast, i18n.medium, i18n.slow]);

// Option to control how and when arrows are displayed
let show_arrows_key = "show_arrows";
let show_arrows = get_option_from_localstorage(show_arrows_key, i18n.arrows_new2x, [i18n.arrows_new2x, i18n.arrows_new5x, i18n.arrows_always, i18n.arrows_hidden]);

// Option to control how and when arrows are displayed
let arrow_type_key = "arrow_type";
let arrow_type = get_option_from_localstorage(arrow_type_key, i18n.arrow_type_both, [i18n.arrow_type_playable, i18n.arrow_type_pgn, i18n.arrow_type_both]);

// When enabled the board waits a few seconds at the end of the line before resetting.
let board_review_key = "board_review";
let board_review = get_option_from_localstorage(board_review_key, i18n.review_fast, [i18n.review_fast, i18n.review_slow]);

// When enabled, will skip to the first branch point in the PGN tree. If the move list is flat then this has no effect.
let key_moves_mode_key = "key_moves_mode";
let key_moves_mode = get_option_from_localstorage(key_moves_mode_key, i18n.key_move_enabled, [i18n.key_move_enabled, i18n.key_move_disabled]);

//  When enabled the comments from the opposite side's responses are also shown.
let show_comments_key = "show_comments";
let show_comments = get_option_from_localstorage(show_comments_key, i18n.comments_when_arrows, [i18n.comments_when_arrows, i18n.comments_always_on, i18n.comments_hidden]);

// Option to control the maximum number of moves being played
const DEPTH_MAX = -1;  // This constant is used to avoid having to calculate the tree depth when max_depth is at the max depth.
let max_depth_key_base = "max_depth_" + study_id + "_";
let max_depth = DEPTH_MAX;

// Generation counter to prevent stale async sleep callbacks from overwriting manual jumps
let training_generation = 0;

// Repeat-from-error tracking per chapter
let last_error_by_chapter = {};
let pending_line_error_access = null;
let repeat_error_auto_key = "repeat_error_auto";
let repeat_error_auto = localStorage.getItem(repeat_error_auto_key) === "true";

function combo_text() {
    return "" + combo_count + "x ";
}

function right_move_text() {
    return combo_text() + i18n.success_right_move;
}

function achievement_end_of_line() {
    let t = localStorage.getItem("achievements_lines_learned") || 0;
    localStorage.setItem("achievements_lines_learned", Number(t) + 1);
    if (typeof achievement_student_test != "undefined") {
        document.dispatchEvent(achievement_student_test);
    }
    if (typeof achievement_student2_test != "undefined") {
        document.dispatchEvent(achievement_student2_test);
    }

}

// "cxb8=Q" => "cxb8="
// "abc" => ""
function san_promotion_prefix(san) {
    return san.substring(0, san.indexOf("=") + 1);
}

// checks if the san would be a possible promotion
// expected result for
//  moves: Array [ "cxb8=N" ]
//  san:   cxb8=Q
// would be "cxb8=Q.
// Returns "" if the san is not a possible promotion
// Used in handle_move to allow for underpromotions
function possible_promotion(moves, san) {
    let target_prefix = san_promotion_prefix(san);

    // this move did not promote
    if (target_prefix == "") {
        return "";
    }
    for (let m of moves) {
        let prefix = san_promotion_prefix(m);
        if (prefix == "") {
            continue;
        }
        if (prefix == target_prefix) {
            return m;
        }
    }
    return "";
}

async function finish_end_of_line_sequence(assisted, my_gen, customMsg = null) {
    achievement_end_of_line();
    if (is_tactics_mode()) {
        const tacMsg = assisted
            ? (i18n.tactics_solved_assisted || "🧩 Ejercicio completado (con ayuda).")
            : (i18n.tactics_solved_clean || "🧩 ¡Ejercicio táctico resuelto!");
        set_text(success_div, right_move_text() + "\n" + tacMsg);
    } else if (customMsg) {
        set_text(success_div, right_move_text() + "\n" + customMsg + " " + i18n.success_end_of_line);
    } else {
        set_text(success_div, right_move_text() + "\n" + i18n.success_end_of_line);
    }
    if (board_review == i18n.review_slow) {
        await sleep(3000);
        if (my_gen !== training_generation) {
            return;
        }
    } else if (window.MIXED_SESSION_MODE || is_tactics_mode()) {
        await sleep(800);
        if (my_gen !== training_generation) {
            return;
        }
    }
    if (repeat_error_auto && pending_line_error_access !== null && is_valid_access_path(pending_line_error_access)) {
        const retry_target = pending_line_error_access;
        pending_line_error_access = null;
        jump_to_access_path(retry_target);
        const move_num = 1 + Math.floor((retry_target.length - 1) / 2);
        set_text(info_div, (i18n.info_repeating_from_error || "Repitiendo desde el error") + " (" + (i18n.move_short || "jug.") + " " + move_num + ").");
    } else if (window.MIXED_SESSION_MODE && trees && trees.length > 0) {
        if (trees.length > 1) {
            select_chapter_by_index((Number(chapter) + 1) % trees.length);
        } else {
            start_training();
        }
    } else if (is_smart_review_active()) {
        if (pending_line_error_access === null) {
            delete last_error_by_chapter[chapter];
        }
        const nextCh = pick_next_smart_chapter(trees, chapter, last_error_by_chapter);
        if (nextCh !== Number(chapter)) {
            select_chapter_by_index(nextCh);
        } else {
            start_training();
        }
    } else if (is_tactics_mode() && trees && trees.length > 1) {
        select_chapter_by_index((Number(chapter) + 1) % trees.length);
    } else {
        start_training();
    }
}

function play_move_silent(san) {
    const prevS = typeof window.sound_enabled !== "undefined" ? window.sound_enabled : true;
    if (typeof window.sound_enabled !== "undefined") window.sound_enabled = false;
    try {
        play_move(san);
    } finally {
        if (typeof window.sound_enabled !== "undefined") window.sound_enabled = prevS;
    }
}

function subtree_has_user_key_move(nodes, sideToMove, targetColor) {
    if (!Array.isArray(nodes) || nodes.length === 0) return false;
    const nextSide = sideToMove === "white" ? "black" : "white";
    for (const n of nodes) {
        if (!n) continue;
        if (sideToMove === targetColor && is_key_move_node(n)) return true;
        if (Array.isArray(n.children) && subtree_has_user_key_move(n.children, nextSide, targetColor)) return true;
    }
    return false;
}

function advance_routine_moves_until_key(silentInfo = false) {
    if (!is_only_key_moves_active() || is_tactics_mode() || is_learn_mode_active()) {
        return "inactive";
    }
    if (!trees || !trees[chapter]) return "inactive";
    if (!chapter_has_user_key_moves(trees[chapter], color)) {
        if (!silentInfo) {
            set_text(info_div, i18n.info_no_key_moves_chapter ||
                "Este capítulo no tiene jugadas clave anotadas (!, !!, !?, comentarios o flechas). Practicando línea normal.");
        }
        return "no_key_moves";
    }

    let steps = 0;
    while (steps < 200) {
        steps += 1;
        if (has_reached_v5_depth_limit(curr_move)) {
            return "end_reached";
        }
        const children = tree_children(curr_move);
        if (!children || children.length === 0) {
            return "end_reached";
        }
        const sideToMove = turn_color(chess);
        const oppSide = sideToMove === "white" ? "black" : "white";

        if (sideToMove === color) {
            if (children.some(is_key_move_node)) {
                return "stopped_at_key";
            }
            const keyLeads = children.filter(c => subtree_has_user_key_move(c.children, oppSide, color));
            const picked = keyLeads.length > 0 ? keyLeads[0].move : children[0].move;
            if (!picked) return "end_reached";
            play_move_silent(picked);
        } else {
            const oppCands = tree_children_filter_sort(curr_move, { filter: has_children });
            if (!oppCands || oppCands.length === 0) {
                return "end_reached";
            }
            const keyLeads = oppCands.filter(c => subtree_has_user_key_move(c.children, oppSide, color));
            const picked = keyLeads.length > 0
                ? keyLeads[Math.floor(Math.random() * keyLeads.length)].move
                : (tree_size_weighted_random_move(oppCands) || oppCands[0].move);
            if (!picked) return "end_reached";
            play_move_silent(picked);
        }
    }
    return "stopped_at_key";
}

async function handle_move(orig, dest) {
    if (is_sparring_active()) {
        handle_sparring_move(orig, dest);
        return;
    }

    try {
        stop_line_playback(true);
        disarm_blitz_timer();
        const my_gen = training_generation;

        clear_all_text();

        overlay_manager.mark_current_overlays_seen();

        total_moves += 1;

        let san = uci_to_san(chess, orig, dest);
        if (!san) {
            ground_undo_last_move();
            setup_move();
            return;
        }

        let possible_moves = tree_possible_moves(curr_move).map(m => m.move);

        let possible_promotion_san = possible_promotion(possible_moves, san);
        // the move automatically promoted to a queen, above we checked if it was
        // also possible to underpromote, if so we returned that san instead
        if (possible_promotion_san != "") {
            san = possible_promotion_san;
        }

        let revealForLearnErr = false;

        if(possible_moves.indexOf(san) != -1) {
            // the move is one of the possible moves in the current position
            const assisted = is_tactics_mode() && is_tactics_assisted();
            if (!assisted) {
                mark_user_srs_move(curr_move, san, true);
                update_value(curr_move, 1, san);
                record_training_move_stat(curr_move, san, true, tree_chapter_name);
            }
            play_move(san);
            combo_count += 1;
            set_text(success_div, right_move_text());
            let reply = ai_move(curr_move);
            let end_of_line = reply == undefined;
            let reachedV5Depth = false;
            if (!end_of_line && has_reached_v5_depth_limit(curr_move)) {
                end_of_line = true;
                reachedV5Depth = true;
            }
            if (!end_of_line && max_depth !== DEPTH_MAX) {
                let curr_node = tree_get_node(curr_move);
                let curr_depth = tree_get_node_depth(curr_node);
                if (key_moves_mode == i18n.key_move_disabled || window.first_variation === null) {
                    end_of_line = curr_depth >= max_depth;
                } else {
                    end_of_line = curr_node.move_index >= window.first_variation && curr_depth >= max_depth;
                }
            }
            const learnRes = on_learn_user_move_correct(end_of_line);
            if (end_of_line || learnRes.outcome === "completed_all") {
                try { sounds.play("success"); } catch (_e) {}
            }

            await sleep(get_move_delay()); // instant play by the ai feels weird
            if (my_gen !== training_generation) {
                return;
            }

            if (learnRes.endStage) {
                if (learnRes.outcome === "advance_stage") {
                    set_text(success_div, right_move_text() + "\n✓ Tramo completado");
                    await sleep(750);
                    if (my_gen !== training_generation) return;
                } else if (learnRes.outcome === "repeat_stage") {
                    set_text(info_div, "Repite el tramo sin errores para avanzar.");
                    await sleep(750);
                    if (my_gen !== training_generation) return;
                } else if (learnRes.outcome === "completed_all") {
                    await sleep(750);
                    if (my_gen !== training_generation) return;
                }
                apply_learn_stage_outcome(learnRes.outcome);
                store_trees();
                update_progress();
                return;
            }

            if (end_of_line) {
                const customMsg = reachedV5Depth ? (i18n.info_depth_reached || "Profundidad objetivo alcanzada.") : null;
                await finish_end_of_line_sequence(assisted, my_gen, customMsg);
            } else {
                play_move(reply);
                advance_pass_or_opponent_moves();
                const remChildren = tree_children(curr_move);
                if (!remChildren || remChildren.length === 0) {
                    const customMsg = has_reached_v5_depth_limit(curr_move)
                        ? (i18n.info_depth_reached || "Profundidad objetivo alcanzada.")
                        : null;
                    await finish_end_of_line_sequence(assisted, my_gen, customMsg);
                    return;
                }
                if (is_only_key_moves_active() && !is_tactics_mode() && !is_learn_mode_active()) {
                    const keyStatus = advance_routine_moves_until_key(true);
                    if (keyStatus === "end_reached") {
                        try { sounds.play("success"); } catch (_e) {}
                        await sleep(600);
                        if (my_gen !== training_generation) return;
                        const customMsg = has_reached_v5_depth_limit(curr_move)
                            ? (i18n.info_depth_reached || "Profundidad objetivo alcanzada.")
                            : null;
                        await finish_end_of_line_sequence(assisted, my_gen, customMsg);
                    }
                }
            }
        } else {
            // Check non-punitive Alt Move / Transposition across chapters or variations of the same study
            if (!is_tactics_mode() && is_alt_move_enabled()) {
                const altMatch = find_alt_move_in_study(chess.fen(), san, Number(chapter), trees, tree_chapter_name);
                if (altMatch) {
                    ground_undo_last_move();
                    const prefix = (i18n && i18n.alt_move_prefix) || "Alternativa válida / transposición en";
                    const suffix = (i18n && i18n.alt_move_warning) || "intenta la línea de este capítulo.";
                    set_text(warning_div, `${prefix} «${altMatch.chName}» — ${suffix}`);
                    setup_move();
                    return;
                }
            }

            // wrong move at the current position: save error position for "Repetir desde el error"
            const err_snapshot = [...curr_move];
            last_error_by_chapter[chapter] = err_snapshot;
            if (pending_line_error_access === null) {
                pending_line_error_access = err_snapshot;
            }
            update_repeat_error_ui();

            mark_user_srs_move(curr_move, null, false);
            record_training_move_stat(curr_move, null, false, tree_chapter_name);
            update_value(curr_move, 0); //retrain all the possible replies
            combo_count = 0; //reset the combo
            on_learn_wrong_move();
            revealForLearnErr = is_learn_test_phase();
            // it is important that chess is set to the right position before
            // calling ground_undo_last_move(); since it used chess.fen() to
            // reset the position to the previous position
            ground_undo_last_move();
            try { sounds.play("error"); } catch (_e) {}
            set_text(error_div, i18n.error_wrong_move);
        }
        store_trees();
        setup_move();
        if (revealForLearnErr) {
            display_arrows(true);
            display_comments(true);
        }
        update_progress();
    } catch (err) {
        console.error("handle_move recovery:", err);
        try {
            ground_undo_last_move();
            setup_move();
        } catch (_e) {}
    }
}

function handle_blitz_timeout() {
    if (!curr_move || is_sparring_active()) return;
    const err_snapshot = [...curr_move];
    last_error_by_chapter[chapter] = err_snapshot;
    if (pending_line_error_access === null) {
        pending_line_error_access = err_snapshot;
    }
    update_repeat_error_ui();
    mark_user_srs_move(curr_move, null, false);
    record_training_move_stat(curr_move, null, false, tree_chapter_name);
    update_value(curr_move, 0);
    combo_count = 0;
    on_learn_wrong_move();
    try { sounds.play("error"); } catch (_e) {}
    clear_all_text();
    const expectedMoves = tree_possible_moves(curr_move).map(m => m.move);
    const hintSuffix = expectedMoves.length > 0 ? ` (${i18n.tactic_best_move || "Jugada"}: ${expectedMoves[0]})` : "";
    set_text(error_div, (i18n.timer_timeout_msg || "⏰ ¡Tiempo agotado!") + hintSuffix);
    store_trees();
    update_progress();
    display_arrows(true);
    display_comments(true);
    ground_set_moves();
}

/**
 * Returns the PGN shapes (circles and arrows) from a move in the PGN file.
 * @param  m  The move.
 * @param  keyword  'cal' for arrows, and 'csl' for circles.
 */
function get_pgn_shapes(m, keyword) {
    if (m.comments != undefined) {
        let commands = m.comments.filter(c => c.commands != undefined).flatMap(c => c.commands);
        return commands.filter(cmd => cmd.key == keyword).flatMap(cmd => cmd.values);
    } else {
        return [];
    }
}

/**
 * Returns true if arrows should be shown.
 */
function give_hints(once) {
    if (once) {
        return true;
    }
    if (is_tactics_mode() || is_learn_test_phase()) {
        return false;
    }
    if (show_arrows == i18n.arrows_always) {
        return true;
    }

    let all_moves = tree_possible_moves(curr_move);
    if (!all_moves || all_moves.length === 0) {
        return true;
    }
    let min = Math.min(...all_moves.map(m => m.value));
    if (show_arrows == i18n.arrows_new2x && min < 2 ||
        show_arrows == i18n.arrows_new5x && min < 5) {
        return true;
    }
    return false;
}

/**
 * Update the hints/arrows on the board, depending on the current setting of the variable show_arrows.
 *
 * Clean playable moves = moves that don't have a corresponding PGN arrow
 * Doubled playable moves = playable moves that DO have a corresponding PGN arrow
 * Clean PGN arrows =  PGN arrows that are not playable
 * Arrow hints = the overlays (speech bubbles) that help the user understand arrows the first time
 *
 * @param  once  Pass true to override any value of variable show_arrows and display hints temporarily.
 */
function display_arrows(once) {
    let shapes = [];
    let all_moves = tree_possible_moves(curr_move);
    let current_move = tree_get_node(curr_move);

    overlay_manager.clear_overlays();
    if (!all_moves || all_moves.length === 0 || !give_hints(once)) {
        ground.setShapes([]);
        return;
    }

    let min = Math.min(...all_moves.map(m => m.value));
    let max = Math.max(...all_moves.map(m => m.value));

    if (arrow_type == i18n.arrow_type_playable) {
        shapes.push(...all_moves.map(m => create_playable_arrow(m, max, min)));

    } else if (arrow_type == i18n.arrow_type_pgn) {
        let all_pgn_circles = get_pgn_shapes(current_move, "csl");
        let all_pgn_arrows = get_pgn_shapes(current_move, "cal");

        shapes.push(...all_pgn_circles.map(a => create_pgn_circle(a)));
        shapes.push(...all_pgn_arrows.map(a => create_pgn_arrow(a)));

        overlay_manager.setup_arrow_overlays(all_moves, all_pgn_arrows, max, min, true);

    } else if (arrow_type = i18n.arrow_type_both) {
        let all_pgn_circles = get_pgn_shapes(current_move, "csl");
        shapes.push(...all_pgn_circles.map(a => create_pgn_circle(a)));

        // Need to distinguish between three types of arrows: clean playable, doubled playable, and clean pgn arrows.
        // More info in method doc.
        let all_pgn_arrows = get_pgn_shapes(current_move, "cal");
        let all_pgn_arrows_uci = all_pgn_arrows.map(cal => cal_to_ucistr(cal));
        let all_playable_moves_uci = all_moves.map(m => move_to_ucistr(m));
        let clean_playable_moves = all_moves.filter(m => !array_contains(all_pgn_arrows_uci, move_to_ucistr(m)));
        let doubled_playable_move_objects = get_doubled_playable_move_objects(all_moves, all_pgn_arrows);
        let clean_pgn_arrows = all_pgn_arrows.filter(cal => !array_contains(all_playable_moves_uci, cal_to_ucistr(cal)));

        shapes.push(...clean_playable_moves.map(m => create_playable_arrow(m, max, min, "blue")));
        shapes.push(...doubled_playable_move_objects.map(x => create_playable_arrow(x.move, max, min, x.color)));
        shapes.push(...clean_pgn_arrows.map(a => create_pgn_arrow(a)));

        overlay_manager.setup_arrow_overlays(all_moves, clean_pgn_arrows, max, min);
    }
    ground.setShapes(shapes.filter(Boolean));
}

function capitalize_first_letter(word) {
    return word.charAt(0).toUpperCase() + word.slice(1);
}

function create_comment(container_div, response_num, move) {
    var comment_div = document.createElement('div');
    comment_div.id = 'comment' + response_num;

    var bold_text_elem = document.createElement('div');
    bold_text_elem.id = comment_div.id + "_bold";
    bold_text_elem.className = "bold";

    var comment_text_elem = document.createElement('div');
    comment_text_elem.id = comment_div.id + "_text";
    comment_text_elem.className = "text";

    comment_div.appendChild(bold_text_elem);
    comment_div.appendChild(comment_text_elem);
    container_div.appendChild(comment_div);

    let response_color = capitalize_first_letter(turn_color(chess));
    let move_color = capitalize_first_letter(non_turn_color(chess));
    let ext_san = tree_get_node_string(move);
    let current_move = response_num == undefined;
    let before_start = current_move && move.move == undefined;
    let first_move = move.move_index == 0;
    let text = unescape_string(move.comments[0].text.trim());
    let bold_text = undefined;

    if (before_start) {
        bold_text = "";
    } else if (current_move) {
        bold_text = move_color + " " + ext_san + ":"
    } else {  // response move
        bold_text = response_color + " " + (!first_move ? i18n.response : "") + " " + ext_san + ":";
    }

    set_text(comment_div.id, text, { bold_text: bold_text });
}

function create_comment_list(container_id, current_move, response_moves) {
    let container_div = document.getElementById(container_id);
    container_div.innerHTML = '';

    if (current_move != undefined) {
        create_comment(container_div, undefined, current_move);
    }

    for (let [i, move] of response_moves.entries()) {
        create_comment(container_div, i, move, true);
    }
}

/*
 * Display comments, either only for the current move, or for the opposite side's responses as well
 * if that option is turned on.
 */
function display_comments(once) {
    let cm = tree_get_node(curr_move);
    let current_move = undefined;
    let response_moves = [];

    if (once || show_comments == i18n.comments_always_on ||
        show_comments == i18n.comments_when_arrows && give_hints(once)) {

        // Get current move if it has a comment
        if (cm.comments != undefined && cm.comments[0] != undefined && cm.comments[0].text != undefined) {
            current_move = cm;
        }
        // Get the reponse moves that has comments
        let children = tree_children(curr_move);
        if (children.length > 0) {
            for (let m of children) {
                if (m.comments != undefined && m.comments[0] != undefined && m.comments[0].text != undefined) {
                    response_moves.push(m);
                }
            }
        }
    }

    create_comment_list("comments", current_move, response_moves);
}

function change_play_stockfish() {
    let fen = chess.fen();
    let link = document.getElementById("play_stockfish");
    let base = link.href.split("#")[0];
    link.href = `${base}#${fen}`;
}

/**
 * Lichess.org has two ways of launching an analysis board. One is through a FEN and the other
 * is through a PGN and a color. The benefit of the PGN version is that it allows the user to
 * step back through the move line and evaluate the position at any of the played moves. If the
 * repertoire doesn't start on move 1, ie it has a FEN code as a starting positionin the PGN
 * file, then using the PGN url doesn't work. So to utilize the possibility of the GN url when
 * we can, we use that url when the repoertoire starts at move 1, or else the FEN url.
 */
function change_analysis_board() {
    let link = document.getElementById("analysis_board");
    // The PGN standard requires a SetUp header when there is another start position
    let starts_midgame = trees[chapter].headers.SetUp != undefined;
    if (starts_midgame) {
        let fen = chess.fen();
        link.href = `https://lichess.org/analysis/${fen}`;
    } else {
        let pgn = encodeURIComponent(chess.pgn());
        let color = turn_color(chess);
        link.href = `https://lichess.org/analysis/pgn/${pgn}?color=${color}`;
    }
}

function setup_move() {
    change_play_stockfish();
    change_analysis_board();
    ground_set_moves(); // the legal moves of the position
    display_arrows(false);  // must come after ground_set_moves(), because it needs the legal_moves
    show_suggestions();  // must come after display_arrows(), beacuse it needs the arrows
    display_comments(false);
    render_visual_move_tree_if_open();
    refresh_live_stockfish_eval();
    sync_notes_editor_with_current_node();
    arm_blitz_timer_for_turn();
}

/*
 * Returns the ai move that should be played for the access position
 */
function ai_move(access) {
    let candidates = tree_children_filter_sort(access, {filter: has_children});
    let m = tree_size_weighted_random_move(candidates);

    // change the last updated value of the node so if other moves exists they will be
    // picked next time instead
    if (m !== undefined) {
        update_value(access, 1, m);
    }
    return m;
}

/*
 * Plays a move in san notation
 * Update chess, ground, access
 */
function play_move(san) {
    if (san === "--") {
        chess.load(flip_fen_turn(chess.fen()));
        ground.set({ fen: chess.fen(), turnColor: turn_color(chess), lastMove: undefined, check: chess.in_check() });
        curr_move.push(tree_move_index(curr_move, "--"));
        return;
    }
    let m = chess.move(san);
    if (!m) return;
    ground_move(m, chess);
    curr_move.push(tree_move_index(curr_move, san));
}

function advance_pass_or_opponent_moves() {
    let guard = 0;
    while (guard < 40) {
        guard += 1;
        const chList = tree_children(curr_move);
        if (!chList || chList.length === 0) break;
        if (chList.length === 1 && chList[0] && chList[0].move === "--") {
            play_move("--");
            continue;
        }
        if (color !== turn_color(chess)) {
            const opp = ai_move(curr_move);
            if (!opp) break;
            play_move(opp);
            continue;
        }
        break;
    }
}

function start_training(forceFromStart = false) {
    if (is_sparring_active()) {
        exit_sparring_mode(null);
    }
    stop_line_playback(true);
    disarm_blitz_timer();
    reset_tactics_attempt();
    training_generation += 1;
    pending_line_error_access = null;

    ensure_chapter_tree_validated(trees, Number(chapter));
    const curTree = trees[chapter];
    if (!curTree) return;
    window.color = resolve_chapter_training_color(curTree, window.study_base_color || color);
    color = window.color;
    refresh_tactics_ui_for_chapter();
    update_mixed_banner_ui(tree_chapter_name);

    if (!forceFromStart && window.MIXED_SESSION_MODE && curTree && curTree._source) {
        const src = curTree._source;
        if (Array.isArray(src.fixed_rel_access) && src.fixed_rel_access.length > 0) {
            const targetPath = [Number(chapter), ...src.fixed_rel_access];
            if (is_valid_access_path(targetPath)) {
                jump_to_access_path(targetPath);
                return;
            }
        } else if (src.start_random) {
            const candidates = collect_playable_user_positions(chapter);
            if (candidates.length > 0) {
                const picked = candidates[Math.floor(Math.random() * candidates.length)];
                jump_to_access_path(picked);
                const moveNum = 1 + Math.floor((picked.length - 1) / 2);
                set_text(info_div, `${i18n.info_random_position || "Posición aleatoria"} (${i18n.move_short || "jug."} ${moveNum}).`);
                return;
            }
        }
    }

    window.curr_move = [Number(chapter)];
    window.first_variation = curTree.first_variation;
    // this fen is the normal chess starting position
    let fen = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    if ("headers" in curTree) {
        fen = curTree.headers.FEN || fen;
    }
    setup_chess(fen);
    ground_init_state(fen);
    reapply_blindfold_after_board_reset();

    if (!curTree.root || curTree.root.length === 0) {
        ground.set({ movable: { dests: new Map() } });
        sync_pause_chapter_ui(trees, chapter);
        update_repeat_error_ui();
        clear_all_text();
        overlay_manager.clear_overlays();
        ground.setShapes([]);
        display_comments(true);
        render_visual_move_tree_if_open();
        refresh_live_stockfish_eval();
        sync_notes_editor_with_current_node();
        ground.redrawAll();
        window.mode = mode_free;
        set_text(info_div, (i18n && i18n.info_notes_only_chapter) ||
            "📖 Capítulo informativo / introducción (sin jugadas entrenables). Usa ▶ para ir al siguiente capítulo.");
        return;
    }

    if (!is_tactics_mode() && !is_learn_mode_active() && !is_only_key_moves_active() && key_moves_mode == i18n.key_move_enabled && window.first_variation !== null) {
        for (let ki = 0; ki < window.first_variation; ++ki) {
            // Moves that are not fully trained are not skipped
            if (tree_children(curr_move)[0].value != 5) { break; }
            let stored_sound = typeof sound_enabled !== "undefined" ? sound_enabled : true;
            if (typeof sound_enabled !== "undefined") sound_enabled = false;
            const nextAi = ai_move(curr_move);
            if (nextAi) play_move(nextAi);
            if (typeof sound_enabled !== "undefined") sound_enabled = stored_sound;
            if (!nextAi) break;
        }
    }
    advance_pass_or_opponent_moves();
    sync_pause_chapter_ui(trees, chapter);
    if (!is_learn_mode_active() && is_only_key_moves_active() && !is_tactics_mode()) {
        advance_routine_moves_until_key(false);
    }
    update_repeat_error_ui();
    setup_move();

    ground.redrawAll();

    window.mode = mode_free;
    if (is_learn_mode_active()) {
        on_learn_start_training();
    }
}

function is_valid_access_path(access) {
    if (!Array.isArray(access) || access.length === 0) return false;
    const ch = Number(access[0]);
    if (ch !== Number(chapter) || !trees || !trees[ch] || !trees[ch].root) return false;
    let nodes = trees[ch].root;
    for (let i = 1; i < access.length; ++i) {
        const idx = access[i];
        if (!nodes || idx < 0 || idx >= nodes.length || !nodes[idx]) {
            return false;
        }
        nodes = nodes[idx].children;
    }
    return Array.isArray(nodes) && nodes.length > 0;
}

function jump_to_access_path(target_access) {
    if (!Array.isArray(target_access) || target_access.length === 0) return;
    const ch = Number(target_access[0]);
    if (!trees || !trees[ch]) return;
    ensure_chapter_tree_validated(trees, ch);

    if (is_sparring_active()) {
        exit_sparring_mode(null);
    }
    disarm_blitz_timer();
    training_generation += 1;
    window.chapter = ch;
    window.color = resolve_chapter_training_color(trees[ch], window.study_base_color || color);
    color = window.color;
    refresh_tactics_ui_for_chapter();
    update_mixed_banner_ui(tree_chapter_name);

    window.curr_move = [ch];
    window.first_variation = trees[ch].first_variation;

    let fen = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    if ("headers" in trees[ch]) {
        fen = trees[ch].headers.FEN || fen;
    }
    setup_chess(fen);
    ground_init_state(fen);
    reapply_blindfold_after_board_reset();

    let stored_sound = typeof sound_enabled !== "undefined" ? sound_enabled : true;
    if (typeof sound_enabled !== "undefined") sound_enabled = false;
    try {
        for (let step = 1; step < target_access.length; ++step) {
            const idx = target_access[step];
            const children = tree_children(window.curr_move);
            if (!children || !children[idx]) break;
            const san = children[idx].move;
            if (san === "--") {
                chess.load(flip_fen_turn(chess.fen()));
                ground.set({ fen: chess.fen(), turnColor: turn_color(chess), lastMove: undefined, check: chess.in_check() });
                window.curr_move.push(idx);
                continue;
            }
            const m = chess.move(san);
            if (!m) break;
            ground_move(m, chess);
            window.curr_move.push(idx);
        }
    } finally {
        if (typeof sound_enabled !== "undefined") sound_enabled = stored_sound;
    }

    sync_pause_chapter_ui(trees, ch);
    update_repeat_error_ui();
    setup_move();
    ground.redrawAll();
    window.mode = mode_free;
}

function update_repeat_error_ui() {
    const link = document.getElementById("repeat_from_error");
    if (link) {
        const baseLabel = i18n.repeat_from_error_label || "Repetir desde el error";
        const saved = last_error_by_chapter[chapter];
        if (saved && is_valid_access_path(saved)) {
            const moveNum = 1 + Math.floor((saved.length - 1) / 2);
            link.innerText = `${baseLabel} (${i18n.move_short || "jug."} ${moveNum})`;
            link.classList.add("repeat_error_has_target");
        } else {
            link.innerText = baseLabel;
            link.classList.remove("repeat_error_has_target");
        }
    }

    const autoPill = document.getElementById("repeat_error_auto_toggle");
    if (autoPill) {
        const yesLabel = i18n.auto_on_label || "auto: sí";
        const noLabel = i18n.auto_off_label || "auto: no";
        autoPill.innerText = repeat_error_auto ? yesLabel : noLabel;
        if (repeat_error_auto) {
            autoPill.classList.add("active");
        } else {
            autoPill.classList.remove("active");
        }
    }
}

function repeat_from_error_clicked(e) {
    if (e) e.preventDefault();
    stop_line_playback(true);
    const saved = last_error_by_chapter[chapter];
    clear_all_text();
    if (saved && is_valid_access_path(saved)) {
        pending_line_error_access = null;
        combo_count = 0;
        jump_to_access_path(saved);
        const moveNum = 1 + Math.floor((saved.length - 1) / 2);
        set_text(info_div, `${i18n.info_repeating_from_error || "Repitiendo desde la posición del error"} (${i18n.move_short || "jug."} ${moveNum}).`);
    } else {
        set_text(info_div, i18n.info_no_error_yet || "Aún no hay errores registrados en esta variante.");
    }
}

function toggle_repeat_error_auto(e) {
    if (e) e.preventDefault();
    repeat_error_auto = !repeat_error_auto;
    localStorage.setItem(repeat_error_auto_key, String(repeat_error_auto));
    update_repeat_error_ui();
}

function same_access_path(a, b) {
    if (!Array.isArray(a) || !Array.isArray(b) || a.length !== b.length) return false;
    for (let i = 0; i < a.length; ++i) {
        if (Number(a[i]) !== Number(b[i])) return false;
    }
    return true;
}

function collect_playable_user_positions(ch_idx) {
    const ch = Number(ch_idx);
    ensure_chapter_tree_validated(trees, ch);
    const tree = trees[ch];
    if (!tree || !tree.root || tree.root.length === 0) return [];

    let start_fen = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    if (tree.headers && tree.headers.FEN) {
        start_fen = tree.headers.FEN;
    }
    const initial_turn = (start_fen.split(" ")[1] === "b") ? "black" : "white";
    const v5Limit = get_v5_depth_limit();
    const results = [];

    function walk(access, ply) {
        const children = tree_children(access);
        if (!children || children.length === 0) return;

        const move_num = 1 + Math.floor(ply / 2);
        if (max_depth !== DEPTH_MAX && move_num > max_depth) {
            return;
        }
        if (v5Limit > 0 && move_num > v5Limit) {
            return;
        }

        const side_to_move = (ply % 2 === 0)
            ? initial_turn
            : (initial_turn === "white" ? "black" : "white");

        const isPassOnly = children.length === 1 && children[0] && children[0].move === "--";
        if (side_to_move === color && !isPassOnly) {
            results.push([...access]);
        }

        for (let i = 0; i < children.length; ++i) {
            access.push(i);
            walk(access, ply + 1);
            access.pop();
        }
    }

    walk([ch], 0);
    return results;
}

function jump_to_random_line_position() {
    if (!trees || !trees[chapter]) return;
    stop_line_playback(true);
    let candidates = collect_playable_user_positions(chapter);
    if (candidates.length === 0) return;

    if (candidates.length > 1) {
        const filtered = candidates.filter(p => !same_access_path(p, curr_move));
        if (filtered.length > 0) {
            candidates = filtered;
        }
    }

    const picked = candidates[Math.floor(Math.random() * candidates.length)];
    pending_line_error_access = null;
    combo_count = 0;
    clear_all_text();
    jump_to_access_path(picked);
    const moveNum = 1 + Math.floor((picked.length - 1) / 2);
    set_text(info_div, `${i18n.info_random_position || "Posición aleatoria de la línea"} (${i18n.move_short || "jug."} ${moveNum}).`);
}

/*
 * Exact PGN game splitter: ignores [...] inside {...} brace comments and ignores [%cal]/[%csl] command tags
 */
const PGN_TAG_HEADER_RE = /^\[\s*[A-Za-z0-9_]+\s+"(?:[^"\\]|\\.)*"\s*\]\s*$/;

function split_pgn_games(rawPgn) {
    return split_pgn_games_robust(rawPgn);
}

function chunk_has_playable_moves(chunk) {
    if (!chunk) return false;
    const lines = chunk.split(/\r?\n/);
    const bodyLines = [];
    let inBrace = false;
    for (const line of lines) {
        const trimmed = line.trim();
        if (!inBrace && PGN_TAG_HEADER_RE.test(trimmed)) {
            continue;
        }
        bodyLines.push(line);
        for (let i = 0; i < line.length; ++i) {
            if (line[i] === "{") inBrace = true;
            else if (line[i] === "}") inBrace = false;
        }
    }
    let body = bodyLines.join("\n");
    // Strip {...} comments and ;... line comments
    body = body.replace(/\{[\s\S]*?\}/g, " ").replace(/;[^\n]*/g, " ");
    // Strip result markers and whitespace
    body = body.replace(/\b(1-0|0-1|1\/2-1\/2|½-½)\b|\*/g, " ").trim();
    return body.length > 0;
}

function serialize_nodes_to_pgn(nodes, ply, needBlackDots) {
    if (!nodes || nodes.length === 0) return "";
    const main = nodes[0];
    const parts = [];
    const moveNum = 1 + Math.floor(ply / 2);
    if (ply % 2 === 0) {
        parts.push(`${moveNum}. ${main.move}`);
    } else if (needBlackDots) {
        parts.push(`${moveNum}... ${main.move}`);
    } else {
        parts.push(main.move);
    }

    if (Array.isArray(main.nags) && main.nags.length > 0) {
        const validNags = main.nags.filter(n => /^\$\d+$/.test(String(n)));
        if (validNags.length > 0) {
            parts.push(validNags.join(" "));
        }
    }

    if (main.comments && main.comments.length > 0) {
        for (const c of main.comments) {
            const cParts = [];
            if (c.text && c.text.trim()) cParts.push(c.text.trim());
            if (c.commands && c.commands.length > 0) {
                for (const cmd of c.commands) {
                    if (cmd.key && cmd.values) {
                        cParts.push(`[%${cmd.key} ${cmd.values.join(",")}]`);
                    }
                }
            }
            if (cParts.length > 0) {
                parts.push(`{ ${cParts.join(" ")} }`);
            }
        }
    }

    let hadRav = false;
    for (let r = 1; r < nodes.length; ++r) {
        const ravStr = serialize_nodes_to_pgn([nodes[r]], ply, true);
        if (ravStr) {
            parts.push(`( ${ravStr} )`);
            hadRav = true;
        }
    }

    if (main.children && main.children.length > 0) {
        const rest = serialize_nodes_to_pgn(main.children, ply + 1, hadRav);
        if (rest) parts.push(rest);
    }
    return parts.join(" ");
}

function format_comment_blocks(commentsArr) {
    if (!Array.isArray(commentsArr) || commentsArr.length === 0) return "";
    const out = [];
    for (const c of commentsArr) {
        if (!c) continue;
        const cParts = [];
        if (c.text && c.text.trim()) cParts.push(c.text.trim());
        if (c.commands && c.commands.length > 0) {
            for (const cmd of c.commands) {
                if (cmd.key && cmd.values && cmd.values.length > 0) {
                    cParts.push(`[%${cmd.key} ${cmd.values.join(",")}]`);
                }
            }
        }
        if (cParts.length > 0) {
            out.push(`{ ${cParts.join(" ")} }`);
        }
    }
    return out.join(" ");
}

function serialize_tree_to_pgn(tree) {
    const lines = [];
    const headers = tree.headers || {};
    const keys = Object.keys(headers);
    if (keys.length === 0) {
        lines.push(`[Event "${i18n.translation_chapter || "Partida"}"]`);
    } else {
        for (const k of keys) {
            lines.push(`[${k} "${String(headers[k]).replace(/"/g, '\\"')}"]`);
        }
    }
    lines.push("");
    const rootComments = format_comment_blocks(tree.comments);
    const startFen = headers.FEN || "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    const startPly = (startFen.split(" ")[1] === "b") ? 1 : 0;
    const movesText = serialize_nodes_to_pgn(tree.root, startPly, startPly === 1);
    const result = headers.Result || "*";
    const bodySegments = [];
    if (rootComments) bodySegments.push(rootComments);
    if (movesText) bodySegments.push(movesText);
    bodySegments.push(result);
    lines.push(bodySegments.join(" "));
    return lines.join("\n");
}

async function save_all_trees_to_disk_pgn() {
    if (window.MIXED_SESSION_MODE || !Array.isArray(trees) || trees.length === 0) return;
    invalidate_alt_move_index();
    const fullPgn = trees.map(serialize_tree_to_pgn).join("\n\n") + "\n";
    const resp = await fetch("/api/study/" + encodeURIComponent(study_id) + "/pgn", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pgn: fullPgn })
    });
    if (!resp.ok) {
        const errTxt = await resp.text();
        throw new Error(errTxt || "Error guardando PGN");
    }
    const cleaner = typeof window.clean_pgn === "function" ? window.clean_pgn : default_clean_pgn;
    window.raw_pgn = fullPgn;
    pgn = cleaner(fullPgn);
    const hashColor = window.study_base_color || color;
    window.curr_study_hash = string_hash(pgn + hashColor) + 3;
    const summary = compute_study_srs_summary(trees);
    await save_trees_storage(study_id, window.curr_study_hash, trees, true, summary);
}

async function ensure_raw_pgn_loaded() {
    if (typeof window.raw_pgn === "string" && window.raw_pgn.trim().length > 0) {
        return window.raw_pgn;
    }
    if (typeof window.pgn_url === "string" && window.pgn_url.length > 0) {
        try {
            const resp = await fetch(window.pgn_url, { cache: "no-store" });
            if (resp.ok) {
                window.raw_pgn = await resp.text();
                return window.raw_pgn;
            }
        } catch (e) {
            console.log("Could not load raw PGN:", e);
        }
    }
    // Fallback: rebuild full raw PGN from all trees
    if (Array.isArray(trees) && trees.length > 0) {
        window.raw_pgn = trees.map(serialize_tree_to_pgn).join("\n\n") + "\n";
        return window.raw_pgn;
    }
    return "";
}

function locate_raw_chunk_for_chapter(rawChunks, chIdx) {
    if (chIdx >= 0 && chIdx < rawChunks.length && rawChunks.length === trees.length) {
        return chIdx;
    }
    const playableIndices = [];
    for (let i = 0; i < rawChunks.length; ++i) {
        if (chunk_has_playable_moves(rawChunks[i])) {
            playableIndices.push(i);
        }
    }
    if (chIdx >= 0 && chIdx < playableIndices.length && playableIndices.length === trees.length) {
        return playableIndices[chIdx];
    }
    // Fallback match by Event header
    const targetEv = trees[chIdx] && trees[chIdx].headers && trees[chIdx].headers.Event;
    if (targetEv) {
        const needle = `[Event "${targetEv}"]`;
        for (let i = 0; i < rawChunks.length; ++i) {
            if (rawChunks[i].includes(needle) && chunk_has_playable_moves(rawChunks[i])) {
                return i;
            }
        }
    }
    if (chIdx >= 0 && chIdx < playableIndices.length) {
        return playableIndices[chIdx];
    }
    return -1;
}

function validate_tree_legality(nodes, currentFen) {
    if (!nodes || nodes.length === 0) return { ok: true };
    for (const node of nodes) {
        if (!node || !node.move) continue;
        const testChess = new Chess(currentFen);
        if (node.move === "--") {
            testChess.load(flip_fen_turn(currentFen));
        } else {
            let mv = testChess.move(node.move) || testChess.move(node.move, { sloppy: true });
            if (!mv && node._rawAlt) {
                mv = testChess.move(node._rawAlt, { sloppy: true });
            }
            if (!mv) {
                return { ok: false, illegalMove: node.move, fen: currentFen };
            }
        }
        if (node.children && node.children.length > 0) {
            const sub = validate_tree_legality(node.children, testChess.fen());
            if (!sub.ok) return sub;
        }
    }
    return { ok: true };
}

function merge_tree_progress(oldNodes, newNodes) {
    if (!Array.isArray(oldNodes) || !Array.isArray(newNodes)) return;
    for (const newNode of newNodes) {
        const match = oldNodes.find(o => o && o.move === newNode.move);
        if (match) {
            newNode.value = match.value;
            newNode.updated = match.updated;
            newNode.srs_streak = match.srs_streak;
            newNode.due = match.due;
            newNode.errors = match.errors;
            newNode.attempts = match.attempts;
            if (match.children && newNode.children) {
                merge_tree_progress(match.children, newNode.children);
            }
        }
    }
}

let active_edit_raw_chunks = null;
let active_edit_raw_index = -1;

async function open_edit_variant_pgn_modal() {
    if (!trees || !trees[chapter]) return;
    const modal = document.getElementById("edit_variant_pgn_modal");
    const textarea = document.getElementById("edit_variant_pgn_textarea");
    const errBox = document.getElementById("edit_variant_pgn_error");
    const subtitle = document.getElementById("edit_variant_pgn_subtitle");
    if (!modal || !textarea) return;

    if (errBox) {
        errBox.classList.add("hidden");
        errBox.innerText = "";
    }
    if (subtitle) {
        subtitle.innerText = tree_chapter_name(chapter);
    }

    const fullRaw = await ensure_raw_pgn_loaded();
    active_edit_raw_chunks = split_pgn_games(fullRaw);
    active_edit_raw_index = locate_raw_chunk_for_chapter(active_edit_raw_chunks, Number(chapter));

    if (active_edit_raw_index >= 0 && active_edit_raw_chunks[active_edit_raw_index]) {
        textarea.value = active_edit_raw_chunks[active_edit_raw_index];
    } else {
        textarea.value = serialize_tree_to_pgn(trees[chapter]);
    }

    modal.style.display = "block";
    textarea.focus();
}

function close_edit_variant_pgn_modal() {
    const modal = document.getElementById("edit_variant_pgn_modal");
    if (modal) {
        modal.style.display = "none";
    }
}

async function save_edited_variant_pgn() {
    const textarea = document.getElementById("edit_variant_pgn_textarea");
    const errBox = document.getElementById("edit_variant_pgn_error");
    const saveBtn = document.getElementById("save_variant_pgn_btn");
    if (!textarea) return;

    const showModalErr = (msg) => {
        if (errBox) {
            errBox.innerText = msg;
            errBox.classList.remove("hidden");
        } else {
            window.alert(msg);
        }
    };

    const editedRaw = textarea.value.trim();
    if (!editedRaw) {
        showModalErr(i18n.err_variant_pgn_empty || "El PGN de la variante no puede estar vacío.");
        return;
    }

    let newTrees = [];
    try {
        newTrees = parse_pgn_to_trees_robust(editedRaw);
    } catch (caught_error) {
        const msg = (i18n.err_variant_pgn_syntax || "Error de sintaxis PGN") + ": " + (caught_error.message || String(caught_error));
        showModalErr(msg);
        return;
    }

    const hasMovesOrNotes = Array.isArray(newTrees) && newTrees.length > 0 && (
        (Array.isArray(newTrees[0].root) && newTrees[0].root.length > 0) ||
        (Array.isArray(newTrees[0].comments) && newTrees[0].comments.length > 0)
    );
    if (!hasMovesOrNotes) {
        showModalErr(i18n.err_variant_pgn_no_moves || "El PGN debe incluir al menos una jugada válida.");
        return;
    }

    for (let ni = 0; ni < newTrees.length; ++ni) {
        const nt = newTrees[ni];
        const startFen = (nt.headers && nt.headers.FEN) || "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
        const check = validate_tree_legality(nt.root, startFen);
        if (!check.ok) {
            showModalErr(`${i18n.err_variant_illegal_move || "Jugada ilegal en la variante"}: "${check.illegalMove}"`);
            return;
        }
        ensure_chapter_tree_validated(newTrees, ni);
    }

    // Preserve spaced-repetition progress on unchanged prefix moves of this variation
    const chIdx = Number(chapter);
    if (trees[chIdx] && trees[chIdx].root && newTrees[0] && newTrees[0].root) {
        merge_tree_progress(trees[chIdx].root, newTrees[0].root);
    }

    let updatedChunks;
    if (Array.isArray(active_edit_raw_chunks) && active_edit_raw_index >= 0 && active_edit_raw_index < active_edit_raw_chunks.length) {
        updatedChunks = [...active_edit_raw_chunks];
        updatedChunks[active_edit_raw_index] = editedRaw;
    } else {
        updatedChunks = trees.map((t, idx) => idx === chIdx ? editedRaw : serialize_tree_to_pgn(t));
    }
    const updatedFullPgn = updatedChunks.join("\n\n") + "\n";

    if (saveBtn) saveBtn.disabled = true;
    try {
        const resp = await fetch("/api/study/" + encodeURIComponent(study_id) + "/pgn", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ pgn: updatedFullPgn })
        });
        if (!resp.ok) {
            const errText = await resp.text();
            showModalErr((i18n.err_variant_save_failed || "No se pudo guardar el PGN en el servidor") + ": " + errText);
            return;
        }
    } catch (netErr) {
        showModalErr((i18n.err_variant_save_failed || "Error al guardar el PGN") + ": " + netErr.message);
        return;
    } finally {
        if (saveBtn) saveBtn.disabled = false;
    }

    // Update in-memory PGN, trees, and persisted progress without losing progress on other chapters
    window.raw_pgn = updatedFullPgn;
    pgn = cleaner(updatedFullPgn);
    const wasPaused = Boolean(trees[chIdx] && trees[chIdx].paused);
    trees.splice(chIdx, 1, ...newTrees);
    if (wasPaused && trees[chIdx]) trees[chIdx].paused = true;
    invalidate_alt_move_index();
    delete last_error_by_chapter[chIdx];
    pending_line_error_access = null;

    const hashColor = window.study_base_color || color;
    window.curr_study_hash = string_hash(pgn + hashColor) + 3;
    const summary = compute_study_srs_summary(trees);
    await save_trees_storage(study_id, window.curr_study_hash, trees, true, summary);

    localStorage.setItem(study_id + "_selected", String(chIdx));
    setup_chapter_select();
    set_options_values_for_max_depth();
    start_training();
    update_progress();
    close_edit_variant_pgn_modal();
    clear_all_text();
    set_text(success_div, i18n.variant_pgn_saved || "PGN de la variante actualizado correctamente.");
}

function default_clean_pgn(raw) {
    let s = String(raw || "");
    s = s.replace(/^\ufeff/, "").replace(/\ufeff/g, "");
    s = s.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
    s = s.replace(/&gt;/g, ">");
    s = s.replace(/&lt;/g, "<");
    s = s.replace(/&quot;/g, '"');
    s = s.replace(/&#39;/g, "'");
    return s;
}

/*
 * Store the trees in window.trees into IndexedDB / portable disk storage (and localStorage when small)
 */
function store_trees(immediate = false) {
    if (window.MIXED_SESSION_MODE) {
        save_mixed_source_study_progress(immediate);
        return;
    }
    if (trees && trees[chapter]) {
        invalidate_chapter_srs_cache(trees[chapter]);
    }
    const summary = compute_study_srs_summary(trees);
    save_trees_storage(study_id, window.curr_study_hash, trees, immediate, summary);
}

// load the trees from persistent storage or generate if they dont exist
async function setup_trees() {
    const cleaner = typeof window.clean_pgn === "function" ? window.clean_pgn : default_clean_pgn;
    if (window.MIXED_SESSION_MODE) {
        window.trees = await load_mixed_session_trees(cleaner);
        return;
    }

    if ((!pgn || pgn.length === 0) && typeof window.pgn_url === "string" && window.pgn_url.length > 0) {
        try {
            const resp = await fetch(window.pgn_url);
            if (resp.ok) {
                const rawText = await resp.text();
                window.raw_pgn = rawText;
                pgn = cleaner(rawText);
            }
        } catch (err) {
            console.log("Failed to fetch PGN from URL:", err);
        }
    }

    const hashColor = window.study_base_color || color;
    let curr_hash = string_hash(pgn + hashColor) + 3; // increase when trees have to be redone
    window.curr_study_hash = curr_hash;

    const rawSource = window.raw_pgn || pgn;
    const legacy_hash = rawSource ? (string_hash(legacy_clean_pgn(rawSource) + hashColor) + 3) : null;

    let cached_trees = await load_saved_trees(study_id, curr_hash, legacy_hash);
    if (cached_trees && Array.isArray(cached_trees) && cached_trees.length > 0) {
        const rawForNags = await ensure_raw_pgn_loaded();
        if (is_cached_trees_healthy(cached_trees, rawForNags)) {
            if (rawForNags && /[!$]/.test(rawForNags)) {
                hydrate_trees_nags_from_raw_pgn(cached_trees, rawForNags, cleaner);
            }
            window.trees = cached_trees;
            return;
        }
    }

    const sourcePgn = (typeof window.raw_pgn === "string" && window.raw_pgn.length > 0) ? window.raw_pgn : pgn;
    let parsed_trees = parse_pgn_to_trees_robust(sourcePgn);

    if (cached_trees && Array.isArray(cached_trees) && cached_trees.length > 0 && parsed_trees.length > 0) {
        // Migrate SRS progress from an older/partial cache into the healed full chapter list
        const byKey = new Map();
        for (const oldT of cached_trees) {
            if (!oldT || !oldT.headers) continue;
            const k = `${oldT.headers.White || ""}||${oldT.headers.Black || ""}||${oldT.headers.Event || ""}`;
            if (!byKey.has(k)) byKey.set(k, oldT);
        }
        for (let i = 0; i < parsed_trees.length; ++i) {
            const nt = parsed_trees[i];
            const k = nt && nt.headers ? `${nt.headers.White || ""}||${nt.headers.Black || ""}||${nt.headers.Event || ""}` : "";
            const oldT = (cached_trees[i] && cached_trees.length === parsed_trees.length) ? cached_trees[i] : byKey.get(k);
            if (oldT) {
                if (oldT.paused) nt.paused = true;
                if (oldT.root && nt.root) merge_tree_progress(oldT.root, nt.root);
            }
        }
    }

    clear_local_storage();
    window.trees = parsed_trees;
    if (parsed_trees.length > 0) {
        await save_trees_storage(study_id, curr_hash, parsed_trees, true);
    }
}

/*
 * Returns the name of the event (with player names for multi-game PGN databases) or Chapter N
 */
function tree_chapter_name(tree_index) {
    const idx = Number(tree_index);
    const t = trees[idx];
    if (!t || !t.headers) {
        return i18n.translation_chapter + " " + (idx + 1);
    }
    const ev = (t.headers.Event && t.headers.Event !== "?") ? t.headers.Event.trim() : "";
    const white = (t.headers.White && t.headers.White !== "?") ? t.headers.White.trim() : "";
    const black = (t.headers.Black && t.headers.Black !== "?") ? t.headers.Black.trim() : "";

    if (white && black) {
        const prefix = trees.length > 1 ? `#${idx + 1} ` : "";
        return ev ? `${prefix}${white} - ${black} (${ev})` : `${prefix}${white} - ${black}`;
    }
    if (ev) {
        return trees.length > 20 ? `#${idx + 1} ${ev}` : ev;
    }
    return i18n.translation_chapter + " " + (idx + 1);
}

let chapter_picker_events_bound = false;

function sync_custom_chapter_picker_header() {
    const currentText = document.getElementById("chapter_picker_current_text");
    const triggerBtn = document.getElementById("chapter_picker_btn");
    const countLabel = document.getElementById("chapter_count_label");
    const prevBtn = document.getElementById("chapter_prev_btn");
    const nextBtn = document.getElementById("chapter_next_btn");

    if (countLabel && trees) {
        const base = countLabel.getAttribute("data-base-label") || countLabel.innerText.split("(")[0].trim();
        countLabel.setAttribute("data-base-label", base);
        countLabel.innerText = `${base} (${trees.length})`;
    }

    if (currentText && trees && trees[chapter]) {
        const title = tree_chapter_name(chapter);
        currentText.innerText = title;
        if (triggerBtn) triggerBtn.title = title;
    }

    if (prevBtn) prevBtn.disabled = Number(chapter) <= 0;
    if (nextBtn) nextBtn.disabled = !trees || Number(chapter) >= trees.length - 1;
}

function close_custom_chapter_dropdown() {
    const dropdown = document.getElementById("chapter_picker_dropdown");
    const triggerBtn = document.getElementById("chapter_picker_btn");
    const searchInput = document.getElementById("chapter_picker_search");
    if (dropdown) dropdown.classList.add("hidden");
    if (triggerBtn) triggerBtn.setAttribute("aria-expanded", "false");
    if (searchInput && document.activeElement === searchInput) {
        searchInput.blur();
    }
}

function select_chapter_by_index(newIdx) {
    if (!trees || trees.length === 0) return;
    let idx = Math.max(0, Math.min(Number(newIdx), trees.length - 1));
    const select = document.getElementById("chapter_select");
    const select_key = study_id + "_selected";
    localStorage.setItem(select_key, idx);
    window.chapter = idx;
    if (select) {
        select.value = String(idx);
    }
    reset_learn_for_new_chapter();
    sync_custom_chapter_picker_header();
    close_custom_chapter_dropdown();
    start_training();
    update_progress();
    set_options_values_for_max_depth();
}

function render_custom_chapter_list(filterQuery = "") {
    const listEl = document.getElementById("chapter_picker_list");
    if (!listEl || !trees) return;
    listEl.innerHTML = "";
    const q = filterQuery.toLowerCase().trim();
    const frag = document.createDocumentFragment();
    const now = Date.now();
    let activeItemEl = null;

    for (let i = 0; i < trees.length; ++i) {
        const name = tree_chapter_name(i);
        if (q !== "" && !name.toLowerCase().includes(q)) {
            continue;
        }
        const item = document.createElement("div");
        item.className = "chapter_picker_item" + (i === Number(chapter) ? " active" : "");
        item.setAttribute("role", "option");

        const titleSpan = document.createElement("span");
        titleSpan.className = "chapter_picker_item_title";
        titleSpan.innerText = name;
        item.appendChild(titleSpan);

        if (trees[i] && trees[i].root && trees[i].root[0]) {
            const st = analyze_chapter_srs(trees[i], now);
            const badgesWrap = document.createElement("span");
            badgesWrap.className = "chapter_picker_badges";

            if (st.paused) {
                const pauseSpan = document.createElement("span");
                pauseSpan.className = "chapter_picker_item_paused";
                pauseSpan.innerText = i18n.paused_badge || "⏸ Pausado";
                badgesWrap.appendChild(pauseSpan);
            } else if (st.isDue) {
                const dueSpan = document.createElement("span");
                dueSpan.className = "chapter_picker_item_due";
                dueSpan.innerText = i18n.srs_today_badge || "📅 Hoy";
                badgesWrap.appendChild(dueSpan);
            }

            const pctSpan = document.createElement("span");
            pctSpan.className = "chapter_picker_item_pct" + (st.pct === 100 && !st.isDue && !st.paused ? " mastered" : "");
            pctSpan.innerText = `${st.pct}%`;
            badgesWrap.appendChild(pctSpan);

            item.appendChild(badgesWrap);
        }

        item.onclick = () => select_chapter_by_index(i);
        if (i === Number(chapter)) {
            activeItemEl = item;
        }
        frag.appendChild(item);
    }

    listEl.appendChild(frag);
    if (activeItemEl) {
        requestAnimationFrame(() => {
            activeItemEl.scrollIntoView({ block: "nearest" });
        });
    }
}

// generate the chapter selection below the game board
// the chapter value is the id for the tree to use
function setup_chapter_select() {
    let select_key = study_id + "_selected";
    let select_id = "chapter_select";
    let select = document.getElementById(select_id);
    if (select) select.innerHTML = "";
    if (!trees || trees.length === 0) {
        window.chapter = 0;
        return;
    }
    let selected = parseInt(localStorage.getItem(select_key) || 0, 10);
    if (isNaN(selected) || selected < 0) selected = 0;
    selected = Math.min(selected, trees.length - 1);
    window.chapter = selected;

    if (select) {
        const frag = document.createDocumentFragment();
        for (let i = 0; i < trees.length; ++i) {
            let option = document.createElement("option");
            option.value = i;
            option.innerText = tree_chapter_name(i);
            if (i === selected) {
                option.selected = true;
            }
            frag.appendChild(option);
        }
        select.appendChild(frag);

        select.onchange = function() {
            let v = parseInt(document.getElementById(select_id).value, 10) || 0;
            select_chapter_by_index(v);
        };
    }

    sync_custom_chapter_picker_header();

    if (!chapter_picker_events_bound) {
        chapter_picker_events_bound = true;
        const triggerBtn = document.getElementById("chapter_picker_btn");
        const dropdown = document.getElementById("chapter_picker_dropdown");
        const searchInput = document.getElementById("chapter_picker_search");
        const wrapper = document.getElementById("chapter_picker_wrapper");
        const prevBtn = document.getElementById("chapter_prev_btn");
        const nextBtn = document.getElementById("chapter_next_btn");

        if (triggerBtn && dropdown) {
            triggerBtn.addEventListener("click", function(e) {
                e.stopPropagation();
                const isHidden = dropdown.classList.contains("hidden");
                if (isHidden) {
                    dropdown.classList.remove("hidden");
                    triggerBtn.setAttribute("aria-expanded", "true");
                    const q = searchInput ? searchInput.value : "";
                    render_custom_chapter_list(q);
                    if (searchInput) {
                        searchInput.focus();
                        searchInput.select();
                    }
                } else {
                    close_custom_chapter_dropdown();
                }
            });
        }

        if (searchInput) {
            searchInput.addEventListener("click", (e) => e.stopPropagation());
            searchInput.addEventListener("input", () => {
                render_custom_chapter_list(searchInput.value);
            });
        }

        if (prevBtn) {
            prevBtn.addEventListener("click", () => {
                if (Number(chapter) > 0) {
                    select_chapter_by_index(Number(chapter) - 1);
                }
            });
        }

        if (nextBtn) {
            nextBtn.addEventListener("click", () => {
                if (trees && Number(chapter) < trees.length - 1) {
                    select_chapter_by_index(Number(chapter) + 1);
                }
            });
        }

        document.addEventListener("click", function(e) {
            if (wrapper && !wrapper.contains(e.target)) {
                close_custom_chapter_dropdown();
            }
        });

        document.addEventListener("keydown", function(e) {
            if (e.key === "Escape" && dropdown && !dropdown.classList.contains("hidden")) {
                e.preventDefault();
                e.stopImmediatePropagation();
                close_custom_chapter_dropdown();
            }
        });
    }
}

/**
 * Check whether a suggestion has been seen before (ever, or just in this session).
 * @param  key  The suggestion key
 * @param  ever  true to check if it has ever been seen, and false for just this session.
 */
function has_seen_suggestion(key, ever) {
    if (ever) {
        let lsKey = study_id + "_suggestions_" + key;
        return localStorage.getItem(lsKey) === "true";
    } else {
        return array_contains(seen_suggestions, key);
    }
}

/**
 * Marks a suggestion as seen, both in localstorage and the current session
 */
function mark_suggestion_seen(key) {
    let lsKey = study_id + "_suggestions_" + key;
    localStorage.setItem(lsKey, true);

    if (!array_contains(seen_suggestions, key)) {
        seen_suggestions.push(key);
    }
}

function show_pgn_arrow_hints() {
    return overlay_manager.has_current_overlay(TextOverlayId.FIRST_PGN_ARROW);
}
function show_neglected_move_hints() {
    return overlay_manager.has_current_overlay(TextOverlayId.FIRST_NEGLECTED_MOVE);
}

/*
 * Show suggestions based on the move number
 */
function show_suggestions() {
    let suggestions = [
        {expr: function(){ return show_pgn_arrow_hints() },           text: i18n.suggestion_first_pgn_arrow, once: false, key: TextOverlayId.FIRST_PGN_ARROW},
        {expr: function(){ return show_neglected_move_hints() },      text: i18n.suggestion_first_neglected_move, once: false, key: TextOverlayId.FIRST_NEGLECTED_MOVE},
        {expr: function(){ return total_moves >= 15 },                text: i18n.suggestion_share, once: true, key: "share"},
        {expr: function(){ return total_moves >= 30 && logged_in },   text: i18n.suggestion_favorite, once: true, key: "favorite"},
        {expr: function(){ return total_moves >= 30 && !logged_in },  text: i18n.suggestion_account, once: false, key: "account"},
        {expr: function(){ return total_moves >= 50 && logged_in },   text: i18n.suggestion_comment, once: true, key: "comment"},
        {expr: function(){ return total_moves >= 100 },               text: i18n.suggestion_100moves, once: false, key: "100moves"},
        {expr: function(){ return total_moves >= 250 },               text: i18n.suggestion_250moves, once: false, key: "250moves"}
    ]
    for (let suggestion of suggestions) {
        let seen = has_seen_suggestion(suggestion.key, suggestion.once);

        if (suggestion.expr() && !seen) {
            set_text(suggestion_div, suggestion.text);
            mark_suggestion_seen(suggestion.key);
            break;  // only show one suggestion at a time
        }
    }
}

function setup_intro() {
    set_text(info_div, i18n.info_intro);

    if (!trees || trees.length === 0) {
        return;
    }
    let max = 0;
    for (let i = 0; i < trees.length; ++i) {
        if (trees[i] && trees[i].root && trees[i].root[0]) {
            const val = tree_value(trees[i].root[0], Math.max);
            if (val > max) max = val;
        }
    }

    if (max == 0 && show_arrows != i18n.arrows_hidden) {
        set_text(suggestion_div, i18n.info_arrows);
    }
}

function turn_on_hints_for_current_move() {
    mark_tactics_assisted();
    display_arrows(true);
    display_comments(true);
}

function toggle_arrows() {
    let span = document.getElementById("arrows_toggle");
    let curr = span.textContent;
    switch (curr) {
        case i18n.arrows_new2x:
            curr = i18n.arrows_new5x;
            break;
        case i18n.arrows_new5x:
            curr = i18n.arrows_always;
            break;
        case i18n.arrows_always:
            curr = i18n.arrows_hidden;
            break;
        case i18n.arrows_hidden:
        default:
            curr = i18n.arrows_new2x;
            break;
    }
    span.textContent = curr;
    show_arrows = curr;
    display_arrows(false);
    display_comments(false);
    localStorage.setItem(show_arrows_key, show_arrows);
}

function toggle_arrow_type() {
    let span = document.getElementById("arrow_type");
    let curr = span.textContent;
    switch (curr) {
        case i18n.arrow_type_playable:
            curr = i18n.arrow_type_pgn;
            break;
        case i18n.arrow_type_pgn:
            curr = i18n.arrow_type_both;
            break;
        case i18n.arrow_type_both:
        default:
            curr = i18n.arrow_type_playable;
            break;
    }
    span.textContent = curr;
    arrow_type = curr;
    display_arrows(false);
    display_comments(false);
    localStorage.setItem(arrow_type_key, arrow_type);
}

function toggle_key_move() {
    let link = document.getElementById("key_move");
    let curr = link.textContent;
    switch (curr) {
        case i18n.key_move_enabled:
            curr = i18n.key_move_disabled;
            link.setAttribute("data-icon", "%");
            break;
        case i18n.key_move_disabled:
        default:
            curr = i18n.key_move_enabled;
            link.setAttribute("data-icon", "$");
            break;
    }
    key_moves_mode = curr;
    link.textContent = curr;
    localStorage.setItem(key_moves_mode_key, key_moves_mode);
}

function toggle_review() {
    let link = document.getElementById("line_review");
    let curr = link.textContent;
    switch (curr) {
        case i18n.review_fast:
            curr = i18n.review_slow;
            break;
        case i18n.review_slow:
        default:
            curr = i18n.review_fast;
            break;
    }
    board_review = curr;
    link.textContent = curr;
    localStorage.setItem(board_review_key, board_review);
}

function toggle_move_delay() {
    let span = document.getElementById("move_delay_time");
    let curr = span.textContent;
    switch (curr) {
        case i18n.instant:
            curr = i18n.fast;
            break;
        case i18n.fast:
            curr = i18n.medium;
            break;
        case i18n.medium:
            curr = i18n.slow;
            break;
        case i18n.slow:
        default:
            curr = i18n.instant;
            break;
    }
    span.textContent = curr;
    move_delay_time = curr;
    localStorage.setItem(move_delay_time_key, move_delay_time);
}


function get_move_delay() {
    let delay = 300;
    switch (move_delay_time) {
        case i18n.instant:
            delay = 300;
            break;
        case i18n.fast:
            delay = getRandomIntFromRange(500, 1500);
            break;
        case i18n.medium:
            delay = getRandomIntFromRange(1500, 3000);
            break;
        case i18n.slow:
            delay = getRandomIntFromRange(5000, 10000);
            break;
        default:
            console.log("Got non supported move delay: ", move_delay_time);
            delay = 300;
    }
    return delay;
}

function toggle_comments() {
    let link = document.getElementById("comments_toggle");
    let curr = link.textContent;
    switch (curr) {
        case i18n.comments_always_on:
            curr = i18n.comments_hidden;
            break;
        case i18n.comments_hidden:
            curr = i18n.comments_when_arrows;
            break;
        case i18n.comments_when_arrows:
        default:
            curr = i18n.comments_always_on;
            break;
        }
    link.textContent = curr;
    show_comments = curr;
    display_comments(false);
    localStorage.setItem(show_comments_key, show_comments);
}

function get_repertoire_depth() {
    let starting_moves = trees[chapter].root;
    let for_white = color == "white";
    return tree_max_num_moves_deep(starting_moves, for_white);
}

/**
 * Update option label with a new max depth.
 */
 function update_max_depth_label(depth, tree_depth) {
    let max_depth_container = document.getElementById("max_depth_container");
    let max_depth_label = document.getElementById("max_depth_label");

    max_depth_label.innerText = depth;
    if (depth == tree_depth) {
        max_depth = DEPTH_MAX;
        max_depth_container.classList.remove("option-highlighted");
    } else {
        max_depth = depth;
        max_depth_container.classList.add("option-highlighted");
    }
}

/**
 * User clicked on the + or - next to the max depth range control.
 */
function inc_or_dec_max_depth(delta) {
    let max_depth_range = document.getElementById("max_depth_range");
    let tree_depth = get_repertoire_depth();
    let depth = parseInt(max_depth_range.value, 10) || tree_depth;

    depth += delta;
    // Make sure it's not lower than 1 or higher than the actual depth of the tree
    depth = delta > 0 ? Math.min(depth, tree_depth) : Math.max(depth, 1);
    max_depth_range.value = depth;

    update_max_depth_label(depth, tree_depth);

    localStorage.setItem(max_depth_key_base + chapter, max_depth);
}

/**
 * User dragged the max depth range/slider control to a new value.
 */
function max_depth_changed() {
    let max_depth_range = document.getElementById("max_depth_range");
    let tree_depth = get_repertoire_depth();
    let depth = parseInt(max_depth_range.value, 10) || tree_depth;

    update_max_depth_label(depth, tree_depth);

    localStorage.setItem(max_depth_key_base + chapter, max_depth);
}

function reset_line() {
    start_training(true);
}

function render_all_chapters_progress_modal() {
    if (!trees || trees.length === 0) return;
    let d = document.getElementById("study_progress");
    if (!d) return;
    d.innerHTML = "";
    const frag = document.createDocumentFragment();

    for (let i = 0; i < trees.length; ++i) {
        if (!trees[i] || !trees[i].root || !trees[i].root[0]) continue;
        let chapter_name = tree_chapter_name(i);
        let progress = tree_progress(trees[i].root[0]);
        let percent = parseInt((progress[0] / progress[1]) * 100, 10) || 0;
        let name = document.createElement("b");
        name.innerText = `${chapter_name} (${percent}%)`;
        frag.appendChild(name);

        let bar = document.createElement("div");
        bar.className = "progress-bar";
        let fill = document.createElement("span");
        fill.className = "progress-bar-fill";
        fill.style.width = `${percent}%`;
        bar.appendChild(fill);
        frag.appendChild(bar);
    }
    d.appendChild(frag);
}

/*
 * Updates the active chapter progress bar immediately; renders the full modal list lazily when opened (or if small)
 */
async function update_progress() {
    if (!trees || trees.length === 0 || !trees[chapter]) {
        return;
    }
    const progressModal = document.getElementById("progress_modal");
    if (trees.length <= 40 || (progressModal && progressModal.style.display === "block")) {
        render_all_chapters_progress_modal();
    }

    let cp = document.getElementById("chapter_progress");
    let percent = 0;
    if (trees[chapter].root && trees[chapter].root[0]) {
        let progress = tree_progress(trees[chapter].root[0]);
        percent = parseInt((progress[0] / progress[1]) * 100, 10) || 0;
    } else if (Array.isArray(trees[chapter].comments) && trees[chapter].comments.length > 0) {
        percent = 100;
    }
    if (cp) {
        cp.innerHTML = `
        <div class="progress-bar" title="${percent}%">
            <span class="progress-bar-fill" style="width: ${percent}%;"></span>
        </div>
        `;
    }
}

function clear_node_srs_recursive(nodes) {
    if (!Array.isArray(nodes)) return;
    for (const n of nodes) {
        if (!n) continue;
        delete n.srs_streak;
        delete n.due;
        if (n.children) clear_node_srs_recursive(n.children);
    }
}

async function setup_progress_reset() {
    let reset = document.getElementById("study_progress_reset");
    if (!reset) return;
    reset.onclick = function() {
        if (window.confirm(i18n.confirm_reset_progress)) {
            for (let c of trees) {
                if (c && c.root && c.root[0]) {
                    tree_value_add(c.root[0], -5);
                    clear_node_srs_recursive(c.root);
                }
                invalidate_chapter_srs_cache(c);
            }
            last_error_by_chapter = {};
            pending_line_error_access = null;
            update_repeat_error_ui();
            store_trees(true);
            render_all_chapters_progress_modal();
            update_progress();
            display_arrows(false);
            display_comments(false);
            render_visual_move_tree_if_open();
        }
    }
}

/**
 * Initiate all option labels on the page.
 */
function set_options_values() {
    let move_delay = document.getElementById("move_delay_time");
    move_delay.innerText = move_delay_time;

    let arrows_toggle = document.getElementById("arrows_toggle");
    arrows_toggle.innerText = show_arrows;

    let arrow_type_toggle = document.getElementById("arrow_type");
    arrow_type_toggle.innerText = arrow_type;

    let line_review = document.getElementById("line_review");
    line_review.innerText = board_review;

    let key_move = document.getElementById("key_move");
    key_move.innerText = key_moves_mode;
    key_move.setAttribute("data-icon", key_moves_mode == i18n.key_move_enabled ? "$" : "%");

    let comments_toggle = document.getElementById("comments_toggle");
    comments_toggle.innerText = show_comments;

    update_repeat_error_ui();
    set_options_values_for_max_depth();
}

function set_options_values_for_max_depth() {
    if (!trees || trees.length === 0) {
        return;
    }
    let max_depth_key = max_depth_key_base + chapter;
    max_depth = get_option_from_localstorage(max_depth_key, DEPTH_MAX, undefined, {validate: Number.isInteger, transform: parseInt});

    let tree_depth = get_repertoire_depth();
    let max_depth_range = document.getElementById("max_depth_range");
    let depth_as_num = max_depth == DEPTH_MAX ? tree_depth : max_depth;
    let depth = Math.min(tree_depth, depth_as_num);
    max_depth_range.max = tree_depth;
    max_depth_range.value = depth;
    max_depth_range.disabled = (tree_depth == 1);

    update_max_depth_label(depth, tree_depth);
}

async function handle_click() {
    // Clearing the overlays here emulates the behaviour of normal arrows in chessground,
    // which disappear when you click on the chess board.
    overlay_manager.clear_overlays();
}

function setup_configs() {
    var click_elems = document.getElementsByClassName("clicking_turns_on_hints");
    Array.from(click_elems).forEach((el) => { el.onclick = turn_on_hints_for_current_move; });

    document.getElementById("hints").onclick = turn_on_hints_for_current_move;
    document.getElementById("arrows_toggle").onclick = toggle_arrows;
    document.getElementById("arrow_type").onclick = toggle_arrow_type;
    document.getElementById("line_review").onclick = toggle_review;
    document.getElementById("move_delay").onclick = toggle_move_delay;
    document.getElementById("key_move").onclick = toggle_key_move;
    document.getElementById("comments_toggle").onclick = toggle_comments;
    document.getElementById("reset_line").onclick = reset_line;
    document.getElementById("max_depth_sub").onclick = () => inc_or_dec_max_depth(-1);
    document.getElementById("max_depth_add").onclick = () => inc_or_dec_max_depth(+1);
    document.getElementById("max_depth_range").onchange = max_depth_changed;
    document.getElementById("max_depth_range").oninput = max_depth_changed;

    const progressBtn = document.getElementById("progress");
    if (progressBtn) {
        progressBtn.addEventListener("click", () => {
            render_all_chapters_progress_modal();
        });
    }

    const repeatErrBtn = document.getElementById("repeat_from_error");
    if (repeatErrBtn) {
        repeatErrBtn.onclick = repeat_from_error_clicked;
    }

    const repeatErrAuto = document.getElementById("repeat_error_auto_toggle");
    if (repeatErrAuto) {
        repeatErrAuto.onclick = toggle_repeat_error_auto;
    }

    const randomPosBtn = document.getElementById("random_line_pos_btn");
    if (randomPosBtn) {
        randomPosBtn.onclick = jump_to_random_line_position;
    }

    const playLineHandler = () => {
        disarm_blitz_timer();
        mark_tactics_assisted();
        toggle_line_playback(jump_to_access_path, display_arrows, display_comments, get_move_delay);
    };

    const playLineBtn = document.getElementById("play_line_btn");
    if (playLineBtn) {
        playLineBtn.onclick = playLineHandler;
    }

    const smartRevBtn = document.getElementById("smart_review_btn");
    if (smartRevBtn) {
        smartRevBtn.onclick = () => toggle_smart_review(trees, chapter, last_error_by_chapter, select_chapter_by_index);
    }

    const liveSfBtn = document.getElementById("toggle_live_stockfish");
    if (liveSfBtn) {
        liveSfBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_live_stockfish();
        };
    }

    const moveTreeBtn = document.getElementById("toggle_move_tree");
    if (moveTreeBtn) {
        moveTreeBtn.onclick = (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggle_visual_move_tree();
        };
    }

    // Stop sidebar tool boxes from triggering "clicking_turns_on_hints" on the parent sidebar
    ["study_sidebar_tools_bar", "study_stockfish_box", "study_move_tree_box"].forEach(boxId => {
        const el = document.getElementById(boxId);
        if (el) {
            el.onclick = (e) => e.stopPropagation();
        }
    });

    const editVarBtn = document.getElementById("edit_variant_pgn_btn");
    if (editVarBtn) {
        editVarBtn.onclick = open_edit_variant_pgn_modal;
    }

    const saveVarBtn = document.getElementById("save_variant_pgn_btn");
    if (saveVarBtn) {
        saveVarBtn.onclick = save_edited_variant_pgn;
    }

    const cancelVarBtn = document.getElementById("cancel_variant_pgn_btn");
    if (cancelVarBtn) {
        cancelVarBtn.onclick = close_edit_variant_pgn_modal;
    }

    const closeVarX = document.getElementById("close_variant_pgn_modal");
    if (closeVarX) {
        closeVarX.onclick = close_edit_variant_pgn_modal;
    }

    // v4 Subsystems Setup
    setup_tactics_controls({
        onRestartChapter: () => start_training(false),
        onPlaySolution: playLineHandler,
        onNextChapter: () => {
            if (trees && trees.length > 0) {
                select_chapter_by_index((Number(chapter) + 1) % trees.length);
            }
        }
    });

    setup_blindfold_controls((from, to) => {
        handle_move(from, to);
    });

    setup_blitz_timer_controls(handle_blitz_timeout);

    setup_sparring_controls(jump_to_access_path);

    setup_visual_notes_editor({
        saveAllTreesToDiskPgn: save_all_trees_to_disk_pgn,
        refreshBoardAnnotations: () => {
            display_arrows(true);
            display_comments(true);
        }
    });

    const mixedNextBtn = document.getElementById("mixed_next_pos_btn");
    if (mixedNextBtn) {
        mixedNextBtn.onclick = () => {
            if (!trees || trees.length === 0) return;
            if (trees.length > 1) {
                select_chapter_by_index((Number(chapter) + 1) % trees.length);
            } else {
                start_training(false);
            }
        };
    }

    init_split_study_modal({
        getChapterName: tree_chapter_name,
        serializeTreeToPgn: serialize_tree_to_pgn,
        getStudyTitle: () => {
            const h1 = document.querySelector("h1");
            return h1 ? h1.innerText.trim() : "Estudio";
        },
        reloadAfterInPlaceSplit: async (finalTrees, fullPgn) => {
            const resp = await fetch("/api/study/" + encodeURIComponent(study_id) + "/pgn", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ pgn: fullPgn })
            });
            if (!resp.ok) {
                const errTxt = await resp.text();
                throw new Error(errTxt || "Error guardando PGN dividido");
            }
            const cleaner = typeof window.clean_pgn === "function" ? window.clean_pgn : default_clean_pgn;
            window.raw_pgn = fullPgn;
            pgn = cleaner(fullPgn);
            window.trees = finalTrees;
            invalidate_alt_move_index();
            last_error_by_chapter = {};
            pending_line_error_access = null;
            const hashColor = window.study_base_color || color;
            window.curr_study_hash = string_hash(pgn + hashColor) + 3;
            const summary = compute_study_srs_summary(finalTrees);
            await save_trees_storage(study_id, window.curr_study_hash, finalTrees, true, summary);
            localStorage.setItem(study_id + "_selected", "0");
            setup_chapter_select();
            set_options_values_for_max_depth();
            start_training();
            update_progress();
            clear_all_text();
            set_text(success_div, (i18n.split_in_place_done || "Estudio separado en capítulos correctamente") + ` (${finalTrees.length}).`);
        }
    });

    const openChapterSearchPicker = () => {
        const dropdown = document.getElementById("chapter_picker_dropdown");
        const triggerBtn = document.getElementById("chapter_picker_btn");
        const searchInput = document.getElementById("chapter_picker_search");
        if (dropdown) {
            dropdown.classList.remove("hidden");
            if (triggerBtn) triggerBtn.setAttribute("aria-expanded", "true");
            render_custom_chapter_list(searchInput ? searchInput.value : "");
            if (searchInput) {
                searchInput.focus();
                searchInput.select();
            }
        }
    };

    init_learn_mode_controls({
        jumpToAccess: jump_to_access_path,
        startTraining: start_training,
        displayArrows: display_arrows,
        displayComments: display_comments,
        getMoveDelay: get_move_delay,
        turnColorFn: turn_color
    });

    init_pause_chapter_controls(() => {
        if (!trees || !trees[chapter]) return;
        trees[chapter].paused = !trees[chapter].paused;
        sync_pause_chapter_ui(trees, chapter);
        store_trees(true);
        const searchInp = document.getElementById("chapter_picker_search");
        render_custom_chapter_list(searchInp ? searchInp.value : "");
    });

    init_zen_mode_controls(resize_ground);

    init_quick_utils_and_download({
        onHint: turn_on_hints_for_current_move,
        onReset: reset_line,
        onSearchChapters: openChapterSearchPicker,
        onOpenShortcuts: () => {
            const m = document.getElementById("shortcuts_modal");
            if (m) m.style.display = "block";
        },
        flushPendingNotes: () => flush_pending_notes_if_needed(save_all_trees_to_disk_pgn)
    });

    setup_keyboard_shortcuts({
        onHints: turn_on_hints_for_current_move,
        onPlayLine: playLineHandler,
        onResetLine: reset_line,
        onRepeatError: () => repeat_from_error_clicked(),
        onRandomPos: jump_to_random_line_position,
        onFlipBoard: () => {
            if (window.ground && typeof window.ground.toggleOrientation === "function") {
                window.ground.toggleOrientation();
            }
        },
        onSmartReview: () => toggle_smart_review(trees, chapter, last_error_by_chapter, select_chapter_by_index),
        onToggleZen: toggle_zen_mode,
        onExitZen: () => set_zen_mode(false),
        onSearchChapters: openChapterSearchPicker,
        onToggleOnlyKeyMoves: () => toggle_only_key_moves(() => start_training(true)),
        onToggleLearnMode: toggle_learn_mode,
        onToggleMoveTree: toggle_visual_move_tree,
        onToggleStockfish: toggle_live_stockfish,
        onToggleBlindfold: toggle_blindfold_mode,
        onPeekBlindfold: peek_blindfold_1500ms,
        onToggleTimer: toggle_blitz_timer,
        onToggleNotes: toggle_notes_editor,
        onPrevChapter: () => {
            if (Number(chapter) > 0) select_chapter_by_index(Number(chapter) - 1);
        },
        onNextChapter: () => {
            if (trees && Number(chapter) < trees.length - 1) select_chapter_by_index(Number(chapter) + 1);
        }
    });
}

window.overlay_manager = new TextOverlayManager();

async function main() {
    if (typeof i18n !== "undefined") window.i18n = i18n;
    if (typeof study_id !== "undefined") window.study_id = study_id;
    init_tactics_mode_state();
    init_depth_trainer_controls(() => start_training(false));
    init_only_key_moves_controls(() => start_training(true));
    init_alt_move_controls();
    register_jump_handler(jump_to_access_path);

    setup_ground();
    setup_chess();
    await setup_trees();
    if (!trees || trees.length === 0) {
        resize_ground();
        return;
    }

    // Check URL deep-link parameters (?ch=X&path=X,0,1...) from Repertoire Auditor or Top Failed Positions
    const urlParams = new URLSearchParams(window.location.search || "");
    const paramCh = urlParams.get("ch");
    const paramPath = urlParams.get("path");
    if (paramCh !== null && !window.MIXED_SESSION_MODE) {
        const chNum = parseInt(paramCh, 10);
        if (!isNaN(chNum) && chNum >= 0 && chNum < trees.length) {
            localStorage.setItem(study_id + "_selected", String(chNum));
        }
    }

    compute_study_srs_summary(trees);
    setup_chapter_select();
    set_options_values();
    setup_move_handler(handle_move);
    setup_click_handler(handle_click);

    window.total_moves = 0;

    resize_ground();

    setup_intro();

    start_training();
    if (paramPath && !window.MIXED_SESSION_MODE) {
        const pathArr = paramPath.split(",").map(s => parseInt(s, 10)).filter(n => !isNaN(n));
        if (pathArr.length > 0 && is_valid_access_path(pathArr)) {
            jump_to_access_path(pathArr);
        }
    }

    setup_configs();
    update_progress();
    setup_progress_reset();
}

window.onresize = onresize;
main();
