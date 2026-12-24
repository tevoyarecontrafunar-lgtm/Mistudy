package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
)

type LayoutData struct {
	Locale          string
	AltLocale       string
	CurrentPath     string
	Title           string
	FlashInfo       string
	FlashError      string
	D               Dict
	Body            template.HTML
	V55Boards       []V55Asset
	V55Pieces       []V55Asset
	V55BoardIDsJSON template.JS
	V55PieceIDsJSON template.JS
}

var layoutTmpl = template.Must(template.New("layout").Parse(`<!DOCTYPE html>
<html class="blue cburnett" lang="{{.Locale}}">
  <head>
    <meta charset="utf-8"/>
    <meta http-equiv="X-UA-Compatible" content="IE=edge"/>
    <meta name="viewport" content="width=device-width, initial-scale=1.0"/>
    <title>{{.Title}} — Listudy Portable v5.5</title>
    <link rel="stylesheet" href="/css/app.css?v=5.5.0"/>
    <link rel="stylesheet" href="/css/chessground.css?v=5.5.0"/>
    <link rel="stylesheet" href="/css/themes_v55.css?v=5.5.0"/>
    <script>
      window.LISTUDY_PORTABLE = true;
      window.LISTUDY_LOCALE = "{{.Locale}}";

      (function() {
        function hexToRgb(hex) {
          let h = String(hex || "").replace("#", "").trim();
          if (h.length === 3) h = h[0]+h[0]+h[1]+h[1]+h[2]+h[2];
          if (!/^[0-9a-fA-F]{6}$/.test(h)) return { r: 22, g: 22, b: 37 };
          return {
            r: parseInt(h.slice(0, 2), 16),
            g: parseInt(h.slice(2, 4), 16),
            b: parseInt(h.slice(4, 6), 16)
          };
        }
        function rgbToHex(r, g, b) {
          const clamp = (n) => Math.max(0, Math.min(255, Math.round(n)));
          return "#" + [clamp(r), clamp(g), clamp(b)].map(x => x.toString(16).padStart(2, "0")).join("");
        }
        function relLuminance(rgb) {
          const chan = (c) => {
            const s = c / 255;
            return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
          };
          return 0.2126 * chan(rgb.r) + 0.7152 * chan(rgb.g) + 0.0722 * chan(rgb.b);
        }
        function clearCustomVars(root) {
          [
            "--bg-primary", "--bg-surface", "--text-primary", "--text-strong",
            "--text-heading", "--border-color", "--bg-color", "--bg-highlight-color",
            "--font-color", "--font-highlight-color", "--heading-color", "--secondary-color",
            "--drop-shadow-color"
          ].forEach(k => root.style.removeProperty(k));
        }

        window.applyListudyTheme = function(preset, customHex) {
          const root = document.documentElement;
          const p = preset || localStorage.getItem("data-theme") || "dark";
          localStorage.setItem("data-theme", p);

          if (p === "custom") {
            const hex = customHex || localStorage.getItem("listudy_custom_bg") || "#161625";
            localStorage.setItem("listudy_custom_bg", hex);
            const rgb = hexToRgb(hex);
            const lum = relLuminance(rgb);
            const isDark = lum < 0.42;
            const delta = isDark ? 24 : -18;
            const borderDelta = isDark ? 68 : -68;
            const surface = rgbToHex(rgb.r + delta, rgb.g + delta, rgb.b + delta);
            const border = rgbToHex(rgb.r + borderDelta, rgb.g + borderDelta, rgb.b + borderDelta);
            const textMain = isDark ? "#e8ecf4" : "#1e2430";
            const textStrong = isDark ? "#ffffff" : "#0b0f17";
            const heading = isDark ? "#b8c4e0" : "#1a202c";
            const shadow = isDark ? "rgba(0,0,0,0.45)" : "rgba(0,0,0,0.16)";

            root.setAttribute("data-theme", isDark ? "dark" : "light");
            root.setAttribute("data-theme-preset", "custom");
            root.style.setProperty("--bg-primary", hex);
            root.style.setProperty("--bg-surface", surface);
            root.style.setProperty("--text-primary", textMain);
            root.style.setProperty("--text-strong", textStrong);
            root.style.setProperty("--text-heading", heading);
            root.style.setProperty("--border-color", border);
            root.style.setProperty("--bg-color", hex);
            root.style.setProperty("--bg-highlight-color", surface);
            root.style.setProperty("--font-color", textMain);
            root.style.setProperty("--font-highlight-color", textStrong);
            root.style.setProperty("--heading-color", heading);
            root.style.setProperty("--secondary-color", border);
            root.style.setProperty("--drop-shadow-color", shadow);
          } else {
            clearCustomVars(root);
            root.setAttribute("data-theme", p);
            root.setAttribute("data-theme-preset", p);
          }
        };

        const ALL_BOARDS = ["blue", "brown", "green", "ic", "tournament_green", "slate_board", "walnut", "glass_board"].concat({{.V55BoardIDsJSON}});
        const ALL_PIECES = ["cburnett", "merida", "chessnut", "pirouetti", "pixel", "shapes", "letter", "alpha", "neo", "classic_cc", "glass", "glass_3d"].concat({{.V55PieceIDsJSON}});

        window.applyBoardAndPieces = function(boardTheme, pieceSet) {
          const root = document.documentElement;
          const b = ALL_BOARDS.includes(boardTheme) ? boardTheme : (localStorage.getItem("chessground_background") || "blue");
          const p = ALL_PIECES.includes(pieceSet) ? pieceSet : (localStorage.getItem("chessground_piece") || "cburnett");
          localStorage.setItem("chessground_background", b);
          localStorage.setItem("chessground_piece", p);
          ALL_BOARDS.forEach(cls => root.classList.remove(cls));
          ALL_PIECES.forEach(cls => root.classList.remove(cls));
          root.classList.add(b, p);
        };

        const savedTheme = localStorage.getItem("data-theme") || "dark";
        const savedCustom = localStorage.getItem("listudy_custom_bg") || "#161625";
        window.applyListudyTheme(savedTheme, savedCustom);
        window.applyBoardAndPieces(
          localStorage.getItem("chessground_background") || "blue",
          localStorage.getItem("chessground_piece") || "cburnett"
        );
      })();
    </script>
    <script defer type="text/javascript" src="/js/app.js?v=5.5.0"></script>
    <link rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png">
    <link rel="icon" type="image/png" sizes="32x32" href="/favicon-32x32.png">
    <link rel="icon" type="image/png" sizes="16x16" href="/favicon-16x16.png">
    <style>
      .portable-badge {
        display: inline-block;
        padding: 4px 10px;
        border-radius: 4px;
        font-size: 0.85em;
        background: var(--bg-highlight-color);
        border: 1px solid var(--primary-color, #33c3f0);
        margin-bottom: 1em;
      }
      .study-meta-badge {
        display: inline-block;
        font-size: 0.85em;
        opacity: 0.88;
        margin-right: 12px;
      }
      .study-due-hot {
        color: #ffb74d;
        font-weight: 700;
        opacity: 1;
      }
      .chapter-filter-input {
        margin-bottom: 6px !important;
        padding: 4px 8px !important;
        height: 30px !important;
        width: 100%;
        box-sizing: border-box;
      }
      .split_preview_box {
        white-space: pre-wrap;
      }
      .eco-vol-tabs {
        display: flex;
        flex-wrap: wrap;
        gap: 8px;
        margin: 1em 0;
      }
      .eco-vol-tab {
        height: 36px;
        line-height: 34px;
        padding: 0 14px;
        margin-bottom: 0 !important;
        border-radius: 18px;
        background: var(--bg-highlight-color);
        color: var(--font-color);
        border: 1px solid var(--secondary-color);
        cursor: pointer;
        text-transform: none;
        letter-spacing: normal;
        font-size: 1.3rem;
      }
      .eco-vol-tab.active, .eco-vol-tab:hover {
        border-color: #33c3f0;
        color: #33c3f0;
        font-weight: 700;
      }
      .eco-vol-section {
        margin-bottom: 2em;
      }
      .eco-code-card {
        background: var(--bg-highlight-color);
        border: 1px solid var(--secondary-color);
        border-radius: 6px;
        padding: 10px 14px;
        margin-bottom: 8px;
      }
      .eco-code-header {
        display: flex;
        flex-wrap: wrap;
        justify-content: space-between;
        align-items: center;
        gap: 8px;
      }
      .eco-code-badge {
        display: inline-block;
        font-family: Consolas, Monaco, monospace;
        font-weight: 700;
        padding: 2px 8px;
        border-radius: 4px;
        background: rgba(51, 195, 240, 0.18);
        color: #33c3f0;
        margin-right: 8px;
      }
      .eco-sample-pgn {
        font-family: Consolas, Monaco, monospace;
        font-size: 0.88em;
        opacity: 0.78;
        margin-top: 3px;
      }
      .eco-actions {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 10px;
        font-size: 0.9em;
      }
      .eco-study-count-badge {
        padding: 2px 9px;
        border-radius: 12px;
        background: rgba(76, 175, 80, 0.2);
        border: 1px solid #4caf50;
        color: #81c784;
        font-weight: 600;
        text-decoration: none;
      }
      .eco-var-list {
        margin-top: 8px;
        padding-top: 8px;
        border-top: 1px solid var(--secondary-color);
      }
      .eco-var-row {
        padding: 4px 0;
        font-size: 0.92em;
        border-bottom: 1px dashed rgba(128,128,128,0.2);
      }
      .eco-var-pgn {
        font-family: Consolas, Monaco, monospace;
        font-size: 0.9em;
        opacity: 0.78;
        display: block;
      }
    </style>
  </head>
  <body>
    <header>
      <section class="container">
        <nav role="navigation">
          <div>
            <div class="logo show">
              <a href="/{{.Locale}}"><span class="logo_name">listudy</span><span class="logo_domain">.local</span></a>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <button class="dropbtn">{{index .D "nav_study"}}</button>
                <div class="dropdown-content">
                  <a href="/{{.Locale}}/studies">{{index .D "nav_your_studies"}}</a>
                  <a href="/{{.Locale}}/studies/search">{{index .D "nav_search_studies"}}</a>
                  <a href="/{{.Locale}}/openings">{{index .D "nav_eco_tree"}}</a>
                  <a href="/{{.Locale}}/audit">🔍 {{index .D "nav_audit"}}</a>
                  <a href="/{{.Locale}}/stats">📊 {{index .D "nav_stats"}}</a>
                  <a href="/{{.Locale}}/studies/new">{{index .D "nav_create_study"}}</a>
                  <a href="/{{.Locale}}/studies/new?mode=tactics">{{index .D "home_import_tactics_btn"}}</a>
                </div>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <a href="/{{.Locale}}/openings">
                  <button class="dropbtn dropdowns_single">{{index .D "nav_eco_tree"}}</button>
                </a>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <a href="/{{.Locale}}/audit">
                  <button class="dropbtn dropdowns_single">{{index .D "nav_audit"}}</button>
                </a>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <a href="/{{.Locale}}/stats">
                  <button class="dropbtn dropdowns_single">{{index .D "nav_stats"}}</button>
                </a>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <a href="/{{.Locale}}/endgames">
                  <button class="dropbtn dropdowns_single">{{index .D "nav_endgames"}}</button>
                </a>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <a href="/{{.Locale}}/play-stockfish">
                  <button class="dropbtn dropdowns_single">{{index .D "nav_play_stockfish"}}</button>
                </a>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <a href="/{{.Locale}}/tactics/custom">
                  <button class="dropbtn dropdowns_single">{{index .D "nav_tactics"}}</button>
                </a>
              </div>
            </div>

            <div id="hamburger" class="hamburger_container">
              <div class="burger1"></div>
              <div class="burger2"></div>
              <div class="burger3"></div>
            </div>
          </div>

          <div class="nav_right">
            <div class="dropdowns_container">
              <div class="dropdown">
                <button type="button" class="dropbtn dropdowns_single" id="nav_theme_quick_btn" title="{{index .D "nav_theme"}}">🎨</button>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <button class="dropbtn">{{index .D "nav_language"}}</button>
                <div class="dropdown-content">
                  <a href="/es{{.CurrentPath}}">Español</a>
                  <a href="/en{{.CurrentPath}}">English</a>
                </div>
              </div>
            </div>

            <div class="dropdowns_container">
              <div class="dropdown">
                <button class="dropbtn">{{index .D "nav_settings"}}</button>
                <div class="dropdown-content">
                  <a href="#" id="open_theme_settings">🎨 {{index .D "nav_theme"}}</a>
                  <a href="#" id="toggle_dark_mode">{{index .D "nav_toggle_dark"}}</a>
                  <a href="#" class="modal_open" id="sound_settings">{{index .D "nav_sound_settings"}}</a>
                  <a href="#" class="modal_open" id="board_settings">{{index .D "nav_board_settings"}}</a>
                  <hr class="no_margin">
                  <a href="/{{.Locale}}/achievements">{{index .D "nav_achievements"}}</a>
                </div>
              </div>
            </div>
          </div>
        </nav>
      </section>
    </header>

    <div id="theme_settings_modal" class="modal">
      <div class="modal-content modal_flex_card" style="max-width: 760px;">
        <div class="modal_fixed_header">
          <span class="modal_close" id="close_theme_settings_modal">&times;</span>
          <h3 style="margin-bottom:0;">{{index .D "theme_modal_title"}}</h3>
        </div>
        <div class="modal_scroll_body">
          <label>{{index .D "theme_presets_label"}}</label>
          <div class="theme_presets_grid" id="theme_presets_grid">
            <button type="button" class="theme_preset_card" data-theme-choice="dark">
              <span class="theme_swatch" style="background:#161625; border-color:#818cab;"></span>
              <span>{{index .D "theme_dark"}}</span>
            </button>
            <button type="button" class="theme_preset_card" data-theme-choice="oled">
              <span class="theme_swatch" style="background:#050507; border-color:#525266;"></span>
              <span>{{index .D "theme_oled"}}</span>
            </button>
            <button type="button" class="theme_preset_card" data-theme-choice="slate">
              <span class="theme_swatch" style="background:#0f172a; border-color:#64748b;"></span>
              <span>{{index .D "theme_slate"}}</span>
            </button>
            <button type="button" class="theme_preset_card" data-theme-choice="forest">
              <span class="theme_swatch" style="background:#121f17; border-color:#4d7c5f;"></span>
              <span>{{index .D "theme_forest"}}</span>
            </button>
            <button type="button" class="theme_preset_card" data-theme-choice="sepia">
              <span class="theme_swatch" style="background:#f4ecd8; border-color:#8c7853;"></span>
              <span>{{index .D "theme_sepia"}}</span>
            </button>
            <button type="button" class="theme_preset_card" data-theme-choice="light">
              <span class="theme_swatch" style="background:#f8fafc; border-color:#94a3b8;"></span>
              <span>{{index .D "theme_light"}}</span>
            </button>
          </div>

          <hr style="margin: 1em 0;">
          <label for="theme_custom_color_input">{{index .D "theme_custom_label"}}</label>
          <div style="display:flex; align-items:center; gap: 10px; flex-wrap:wrap; margin-top: 6px;">
            <input type="color" id="theme_custom_color_input" value="#161625" style="width:54px; height:38px; padding:2px; cursor:pointer; margin-bottom:0;">
            <input type="text" id="theme_custom_hex_text" value="#161625" maxlength="7" style="width:110px; margin-bottom:0; font-family:monospace;">
            <button type="button" id="apply_custom_theme_btn" class="primary" style="margin-bottom:0;">{{index .D "theme_apply_custom_btn"}}</button>
          </div>

          <hr style="margin: 1.1em 0;">
          <label>{{index .D "board_theme_section"}}</label>
          <div class="board_presets_grid" id="board_theme_grid">
            <button type="button" class="board_preset_card" data-board-choice="brown">
              <span class="board_mini_grid"><span style="background:#f0d9b5"></span><span style="background:#b58863"></span><span style="background:#b58863"></span><span style="background:#f0d9b5"></span></span>
              <span>{{index .D "board_brown"}}</span>
            </button>
            <button type="button" class="board_preset_card" data-board-choice="tournament_green">
              <span class="board_mini_grid"><span style="background:#eeeed2"></span><span style="background:#769656"></span><span style="background:#769656"></span><span style="background:#eeeed2"></span></span>
              <span>{{index .D "board_tournament_green"}}</span>
            </button>
            <button type="button" class="board_preset_card" data-board-choice="blue">
              <span class="board_mini_grid"><span style="background:#dee3e6"></span><span style="background:#8ca2ad"></span><span style="background:#8ca2ad"></span><span style="background:#dee3e6"></span></span>
              <span>{{index .D "board_blue"}}</span>
            </button>
            <button type="button" class="board_preset_card" data-board-choice="slate_board">
              <span class="board_mini_grid"><span style="background:#dce2ea"></span><span style="background:#64748b"></span><span style="background:#64748b"></span><span style="background:#dce2ea"></span></span>
              <span>{{index .D "board_slate"}}</span>
            </button>
            <button type="button" class="board_preset_card" data-board-choice="walnut">
              <span class="board_mini_grid"><span style="background:#ead3ae"></span><span style="background:#96633c"></span><span style="background:#96633c"></span><span style="background:#ead3ae"></span></span>
              <span>{{index .D "board_walnut"}}</span>
            </button>
            <button type="button" class="board_preset_card" data-board-choice="glass_board">
              <span class="board_mini_grid glass_swatch"><span style="background:#b8d7f0"></span><span style="background:#2d4a64"></span><span style="background:#2d4a64"></span><span style="background:#b8d7f0"></span></span>
              <span>{{index .D "board_glass"}}</span>
            </button>
          </div>
          <label for="v55_boards_filter" style="margin-top:0.8em;">{{index .D "v55_boards_section"}}</label>
          <input type="text" id="v55_boards_filter" class="v55_filter_input" placeholder="{{index .D "v55_boards_filter_ph"}}" autocomplete="off">
          <div class="v55_gallery_box">
            <div class="board_presets_grid" id="v55_board_theme_grid">
              {{$loc := .Locale}}
              {{range .V55Boards}}
              <button type="button" class="board_preset_card" data-board-choice="{{.ID}}" data-filter-text="{{.ID}} {{.LabelES}} {{.LabelEN}}">
                <img class="board_thumb_img" src="{{.Preview}}" alt="{{.LabelEN}}" loading="lazy">
                <span>{{if eq $loc "en"}}{{.LabelEN}}{{else}}{{.LabelES}}{{end}}</span>
              </button>
              {{end}}
            </div>
          </div>

          <hr style="margin: 1.1em 0;">
          <label>{{index .D "piece_style_section"}}</label>
          <div class="piece_presets_grid" id="piece_style_grid">
            <button type="button" class="piece_preset_card" data-piece-choice="cburnett">
              <span class="piece_mini_pair"><img src="/images/pieces/cburnett/wN.svg" alt="wN"><img src="/images/pieces/cburnett/bN.svg" alt="bN"></span>
              <span>{{index .D "piece_cburnett"}}</span>
            </button>
            <button type="button" class="piece_preset_card" data-piece-choice="merida">
              <span class="piece_mini_pair"><img src="/images/pieces/merida/wN.svg" alt="wN"><img src="/images/pieces/merida/bN.svg" alt="bN"></span>
              <span>{{index .D "piece_merida"}}</span>
            </button>
            <button type="button" class="piece_preset_card" data-piece-choice="alpha">
              <span class="piece_mini_pair"><img src="/images/pieces/alpha/wN.svg" alt="wN"><img src="/images/pieces/alpha/bN.svg" alt="bN"></span>
              <span>{{index .D "piece_alpha"}}</span>
            </button>
            <button type="button" class="piece_preset_card" data-piece-choice="neo">
              <span class="piece_mini_pair"><img src="/images/pieces/neo/wN.svg" alt="wN"><img src="/images/pieces/neo/bN.svg" alt="bN"></span>
              <span>{{index .D "piece_neo"}}</span>
            </button>
            <button type="button" class="piece_preset_card" data-piece-choice="classic_cc">
              <span class="piece_mini_pair"><img src="/images/pieces/classic_cc/wN.svg" alt="wN"><img src="/images/pieces/classic_cc/bN.svg" alt="bN"></span>
              <span>{{index .D "piece_classic_cc"}}</span>
            </button>
            <button type="button" class="piece_preset_card" data-piece-choice="glass">
              <span class="piece_mini_pair glass_piece_bg"><img src="/images/pieces/glass/wN.svg" alt="wN"><img src="/images/pieces/glass/bN.svg" alt="bN"></span>
              <span>{{index .D "piece_glass"}}</span>
            </button>
            <button type="button" class="piece_preset_card" data-piece-choice="glass_3d">
              <span class="piece_mini_pair glass_3d_piece_bg"><img src="/images/pieces/glass_3d/wN.png" alt="wN"><img src="/images/pieces/glass_3d/bN.png" alt="bN"></span>
              <span>{{index .D "piece_glass_3d"}}</span>
            </button>
          </div>
          <label for="v55_pieces_filter" style="margin-top:0.8em;">{{index .D "v55_pieces_section"}}</label>
          <input type="text" id="v55_pieces_filter" class="v55_filter_input" placeholder="{{index .D "v55_pieces_filter_ph"}}" autocomplete="off">
          <div class="v55_gallery_box">
            <div class="piece_presets_grid" id="v55_piece_style_grid">
              {{$loc := .Locale}}
              {{range .V55Pieces}}
              <button type="button" class="piece_preset_card" data-piece-choice="{{.ID}}" data-filter-text="{{.ID}} {{.LabelES}} {{.LabelEN}}">
                <span class="piece_mini_pair v55_piece_bg"><img src="{{.Preview}}" alt="wN" loading="lazy"><img src="{{.Preview2}}" alt="bN" loading="lazy"></span>
                <span>{{if eq $loc "en"}}{{.LabelEN}}{{else}}{{.LabelES}}{{end}}</span>
              </button>
              {{end}}
            </div>
          </div>

          <hr style="margin: 1.1em 0;">
          <label>{{index .D "sound_mixer_section"}}</label>
          <div class="sound_mixer_grid" id="individual_sounds_mixer">
            <div class="sound_mixer_row">
              <label class="sound_chk_lbl"><input type="checkbox" id="snd_enable_move" checked> <span>♟ {{index .D "snd_move_lbl"}}</span></label>
              <input type="range" id="snd_vol_move" min="0" max="1" step="0.05" value="0.7" class="sound_vol_slider">
              <span id="snd_pct_move" class="sound_pct_lbl">70%</span>
              <button type="button" id="snd_test_move" class="sidebar_tool_pill">{{index .D "snd_test_btn"}}</button>
            </div>
            <div class="sound_mixer_row">
              <label class="sound_chk_lbl"><input type="checkbox" id="snd_enable_capture" checked> <span>⚔️ {{index .D "snd_capture_lbl"}}</span></label>
              <input type="range" id="snd_vol_capture" min="0" max="1" step="0.05" value="0.7" class="sound_vol_slider">
              <span id="snd_pct_capture" class="sound_pct_lbl">70%</span>
              <button type="button" id="snd_test_capture" class="sidebar_tool_pill">{{index .D "snd_test_btn"}}</button>
            </div>
            <div class="sound_mixer_row">
              <label class="sound_chk_lbl"><input type="checkbox" id="snd_enable_success" checked> <span>✓ {{index .D "snd_success_lbl"}}</span></label>
              <input type="range" id="snd_vol_success" min="0" max="1" step="0.05" value="0.7" class="sound_vol_slider">
              <span id="snd_pct_success" class="sound_pct_lbl">70%</span>
              <button type="button" id="snd_test_success" class="sidebar_tool_pill">{{index .D "snd_test_btn"}}</button>
            </div>
            <div class="sound_mixer_row">
              <label class="sound_chk_lbl"><input type="checkbox" id="snd_enable_error" checked> <span>✗ {{index .D "snd_error_lbl"}}</span></label>
              <input type="range" id="snd_vol_error" min="0" max="1" step="0.05" value="0.7" class="sound_vol_slider">
              <span id="snd_pct_error" class="sound_pct_lbl">70%</span>
              <button type="button" id="snd_test_error" class="sidebar_tool_pill">{{index .D "snd_test_btn"}}</button>
            </div>
          </div>

          <hr style="margin: 1.1em 0;">
          <div class="row">
            <div class="one-half column">
              <label for="srs_pace_select">{{index .D "srs_pace_label"}}</label>
              <select id="srs_pace_select" class="big_input" style="margin-bottom:0.4em;">
                <option value="1.5">{{index .D "srs_pace_relaxed"}}</option>
                <option value="1.0" selected>{{index .D "srs_pace_normal"}}</option>
                <option value="0.5">{{index .D "srs_pace_tourney"}}</option>
              </select>
            </div>
            <div class="one-half column">
              <label for="settings_daily_goal_input">{{index .D "daily_goal_label"}}</label>
              <div style="display:flex; gap:6px; align-items:center; flex-wrap:wrap;">
                <input type="number" id="settings_daily_goal_input" min="5" max="1000" value="50" style="width:90px; margin-bottom:0;">
                <button type="button" class="sidebar_tool_pill daily_goal_preset_btn" data-goal="30">30</button>
                <button type="button" class="sidebar_tool_pill daily_goal_preset_btn" data-goal="50">50</button>
                <button type="button" class="sidebar_tool_pill daily_goal_preset_btn" data-goal="100">100</button>
              </div>
            </div>
          </div>

          <div style="margin-top: 0.6em;">
            <label class="sound_chk_lbl" style="cursor:pointer;">
              <input type="checkbox" id="alt_move_enabled_checkbox" checked>
              <span>{{index .D "alt_move_setting_label"}}</span>
            </label>
          </div>

          <hr style="margin: 1.1em 0;">
          <label>{{index .D "backup_section_title"}}</label>
          <div class="backup_controls_bar">
            <button type="button" id="export_backup_btn" class="primary" style="margin-bottom:0;">{{index .D "backup_export_btn"}}</button>
            <select id="backup_restore_mode" style="margin-bottom:0; max-width: 240px;">
              <option value="merge">{{index .D "backup_mode_merge"}}</option>
              <option value="replace">{{index .D "backup_mode_replace"}}</option>
            </select>
            <input type="file" id="backup_restore_file" accept=".zip,application/zip" class="hidden">
            <button type="button" id="restore_backup_btn" class="secondary" style="margin-bottom:0;">{{index .D "backup_restore_btn"}}</button>
            <span id="backup_status_msg" style="font-size:1.2rem; font-weight:600;"></span>
          </div>
        </div>
        <div class="modal_fixed_footer">
          <button type="button" id="done_theme_settings_btn" class="secondary" style="margin-bottom:0;">{{index .D "theme_close_btn"}}</button>
        </div>
      </div>
    </div>

    <div id="board_settings_modal" class="modal">
      <div class="modal-content">
        <span class="modal_close">&times;</span>
        <h3>{{index .D "board_settings_title"}}</h3>
        <div class="row">
          <div class="one-half column">
            <label for="chessboard_background">{{index .D "select_color"}}</label>
            <select name="chessboard_background" id="chessboard_background">
              <option value="blue">{{index .D "board_blue"}}</option>
              <option value="brown">{{index .D "board_brown"}}</option>
              <option value="tournament_green">{{index .D "board_tournament_green"}}</option>
              <option value="slate_board">{{index .D "board_slate"}}</option>
              <option value="walnut">{{index .D "board_walnut"}}</option>
              <option value="glass_board">{{index .D "board_glass"}}</option>
              <option value="green">Green</option>
              <option value="ic">IC</option>
              <optgroup label="Mistudy v5.5 (Assets.rar)">
                {{$loc := .Locale}}
                {{range .V55Boards}}<option value="{{.ID}}">{{if eq $loc "en"}}{{.LabelEN}}{{else}}{{.LabelES}}{{end}}</option>{{end}}
              </optgroup>
            </select>
            <label for="chessboard_pieces">{{index .D "select_pieces"}}</label>
            <select name="chessboard_pieces" id="chessboard_pieces">
              <option value="cburnett">cburnett</option>
              <option value="merida">merida</option>
              <option value="alpha">alpha</option>
              <option value="neo">neo</option>
              <option value="classic_cc">classic_cc</option>
              <option value="glass">glass</option>
              <option value="glass_3d">glass_3d</option>
              <option value="chessnut">chessnut</option>
              <option value="pirouetti">pirouetti</option>
              <option value="pixel">pixel</option>
              <option value="shapes">shapes</option>
              <option value="letter">letter</option>
              <optgroup label="Mistudy v5.5 (Assets.rar)">
                {{$loc := .Locale}}
                {{range .V55Pieces}}<option value="{{.ID}}">{{if eq $loc "en"}}{{.LabelEN}}{{else}}{{.LabelES}}{{end}}</option>{{end}}
              </optgroup>
            </select>
          </div>
          <div class="one-half column">
            <div class="chessboard cg-wrap cg-board-wrap orientation-white manipulable"></div>
            <div class="settings_piece_container">
              <piece class="white pawn chessground_piece"></piece>
              <piece class="white knight chessground_piece"></piece>
              <piece class="white bishop chessground_piece"></piece>
              <piece class="white rook chessground_piece"></piece>
              <piece class="white queen chessground_piece"></piece>
              <piece class="white king chessground_piece"></piece>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div id="sound_settings_modal" class="modal">
      <div class="modal-content">
        <span class="modal_close">&times;</span>
        <h3>{{index .D "sound_settings_title"}}</h3>
        <label for="sound_enable">{{index .D "play_sound"}}</label>
        <input type="checkbox" checked name="sound_enable" id="sound_enable">
        <label for="sound_volume">{{index .D "volume"}}</label>
        <input id="sound_volume" name="sound_volume" type="range" min="0" max="1" step="0.1" value="1">
        <hr>
        <h3>{{index .D "test_sounds"}}</h3>
        <button id="sound_move" class="secondary">{{index .D "sound_move"}}</button>
        <button id="sound_capture" class="secondary">{{index .D "sound_capture"}}</button>
        <button id="sound_success" class="secondary">{{index .D "sound_success"}}</button>
        <button id="sound_error" class="secondary">{{index .D "sound_error"}}</button>
      </div>
    </div>

    <main role="main" class="container">
      {{if .FlashInfo}}<p class="alert alert-info" role="alert">{{.FlashInfo}}</p>{{else}}<p class="alert alert-info" role="alert"></p>{{end}}
      {{if .FlashError}}<p class="alert alert-danger" role="alert">{{.FlashError}}</p>{{else}}<p class="alert alert-danger" role="alert"></p>{{end}}
      {{.Body}}
    </main>

    <div class="container footer_wrap">
      <hr>
      <div class="row">
        <div class="two-thirds column">
          <small>{{index .D "badge_unlimited"}}</small>
        </div>
        <div class="one-third column">
          <small>Based on <a href="https://github.com/ArneVogel/listudy" target="_blank" rel="noopener">Listudy</a> (AGPL-3.0)</small>
        </div>
      </div>
    </div>
  </body>
</html>`))

const infoboxesHTML = `
<div class="success">
  <p id="success" class="infoBox hidden">
    <span id="close_button" class="close_button" role="button">🞫</span>
    <span id="success_symbol"></span>
    <b id="success_bold"></b>
    <span id="success_text"></span>
  </p>
</div>
<div class="warning_box_wrap">
  <p id="warning_box" class="infoBox warning_infobox hidden">
    <span id="close_button" class="close_button" role="button">🞫</span>
    <span id="warning_box_symbol"></span>
    <b id="warning_box_bold"></b>
    <span id="warning_box_text"></span>
  </p>
</div>
<div class="info">
  <p id="info" class="infoBox hidden">
    <span id="close_button" class="close_button" role="button">🞫</span>
    <span id="info_symbol"></span>
    <b id="info_bold"></b>
    <span id="info_text"></span>
  </p>
</div>
<div class="error">
  <p id="error" class="infoBox hidden">
    <span id="close_button" class="close_button" role="button">🞫</span>
    <span id="error_symbol"></span>
    <b id="error_bold"></b>
    <span id="error_text"></span>
  </p>
</div>
<div class="info">
  <p id="suggestion" class="infoBox hidden">
    <span id="close_button" class="close_button" role="button">🞫</span>
    <span id="suggestion_symbol"></span>
    <b id="suggestion_bold"></b>
    <span id="suggestion_text"></span>
  </p>
</div>`

var studiesIndexTmpl = template.Must(template.New("studies_index").Parse(`
<div class="portable-badge">✓ {{index .D "badge_unlimited"}}</div>
<h1>{{.Heading}}</h1>
{{if .Subtitle}}<p>{{.Subtitle}}</p>{{end}}

<div style="margin-bottom: 1.2em; display: flex; flex-wrap: wrap; gap: 0.6em;">
  <a href="/{{.Locale}}/studies/new"><button class="primary" style="margin-bottom:0">{{index .D "new_study"}}</button></a>
  <a href="/{{.Locale}}/review?mode=random" id="home_random_review_link"><button type="button" id="home_random_review_btn" class="secondary" style="margin-bottom:0; border-color:#33c3f0;" title="{{index .D "home_random_review_title"}}">{{index .D "home_random_review_btn"}}</button></a>
  <button type="button" id="home_select_review_btn" class="secondary" style="margin-bottom:0; border-color:#33c3f0;" title="{{index .D "home_select_review_title"}}">{{index .D "home_select_review_btn"}}</button>
  <a href="/{{.Locale}}/openings"><button class="secondary" style="margin-bottom:0">🌳 {{index .D "nav_eco_tree"}}</button></a>
  <a href="/{{.Locale}}/studies/search"><button class="secondary" style="margin-bottom:0">{{index .D "search_for_studies"}}</button></a>
  <a href="/{{.Locale}}/endgames"><button class="secondary" style="margin-bottom:0">{{index .D "nav_endgames"}}</button></a>
  <a href="/{{.Locale}}/play-stockfish"><button class="secondary" style="margin-bottom:0">{{index .D "nav_play_stockfish"}}</button></a>
  <a href="/{{.Locale}}/studies/new?mode=tactics"><button class="secondary" style="margin-bottom:0">{{index .D "home_import_tactics_btn"}}</button></a>
  <a href="/{{.Locale}}/audit"><button class="secondary" style="margin-bottom:0">🔍 {{index .D "nav_audit"}}</button></a>
  <a href="/{{.Locale}}/stats"><button class="secondary" style="margin-bottom:0">📊 {{index .D "nav_stats"}}</button></a>
  <button type="button" id="home_export_backup_btn" class="secondary" style="margin-bottom:0;">{{index .D "backup_export_btn"}}</button>
  <button type="button" id="home_restore_backup_btn" class="secondary" style="margin-bottom:0;">{{index .D "backup_restore_btn"}}</button>
</div>

<div id="home_daily_goal_card" class="daily_goal_card">
  <div class="daily_goal_top">
    <span>{{index .D "daily_goal_label"}}: <b id="home_goal_progress_text">0 / 50</b> <span id="home_goal_status_badge" style="margin-left:6px;"></span></span>
    <div style="display:flex; align-items:center; gap:6px; flex-wrap:wrap;">
      <span style="font-size:1.18rem; opacity:0.85;">🔥 <b id="home_goal_streak">0</b>d</span>
      <button type="button" class="sidebar_tool_pill daily_goal_preset_btn" data-goal="30">30</button>
      <button type="button" class="sidebar_tool_pill daily_goal_preset_btn" data-goal="50">50</button>
      <button type="button" class="sidebar_tool_pill daily_goal_preset_btn" data-goal="100">100</button>
    </div>
  </div>
  <div class="progress-bar" style="height:10px; margin:6px 0 0 0;">
    <span id="home_goal_bar_fill" class="progress-bar-fill" style="width:0%;"></span>
  </div>
</div>

<div id="review_selection_modal" class="modal">
  <div class="modal-content modal_flex_card" style="max-width: 820px;">
    <div class="modal_fixed_header">
      <span class="modal_close" id="close_review_selection_modal">&times;</span>
      <h3 style="margin-bottom:0.4em;">{{index .D "sel_modal_title"}}</h3>
      <div style="display:flex; flex-wrap:wrap; gap:8px; align-items:center;">
        <input type="text" id="sel_review_search" placeholder="{{index .D "sel_search_placeholder"}}" style="flex:1 1 240px; margin-bottom:0; height:34px;">
        <button type="button" class="sidebar_tool_pill" id="sel_quick_all">{{index .D "sel_all_btn"}}</button>
        <button type="button" class="sidebar_tool_pill" id="sel_quick_none">{{index .D "sel_none_btn"}}</button>
        <button type="button" class="sidebar_tool_pill" id="sel_quick_practiced">{{index .D "sel_practiced_btn"}}</button>
        <button type="button" class="sidebar_tool_pill" id="sel_quick_due">{{index .D "sel_due_btn"}}</button>
      </div>
    </div>
    <div class="modal_scroll_body">
      <div id="sel_review_studies_list" class="sel_studies_list_box"></div>
      <div class="row" style="margin-top: 1em;">
        <div class="one-half column">
          <label for="sel_start_mode">{{index .D "sel_start_mode_label"}}</label>
          <select id="sel_start_mode" class="big_input" style="margin-bottom:0.5em;">
            <option value="random">{{index .D "sel_start_random"}}</option>
            <option value="begin">{{index .D "sel_start_begin"}}</option>
          </select>
        </div>
        <div class="one-half column">
          <label for="sel_order_mode">{{index .D "sel_order_label"}}</label>
          <select id="sel_order_mode" class="big_input" style="margin-bottom:0.5em;">
            <option value="shuffle">{{index .D "sel_order_shuffle"}}</option>
            <option value="seq">{{index .D "sel_order_seq"}}</option>
          </select>
        </div>
      </div>
    </div>
    <div class="modal_fixed_footer">
      <span id="sel_count_summary" style="margin-right:auto; font-weight:600; font-size:1.25rem;">0</span>
      <button type="button" id="cancel_review_selection_btn" class="secondary" style="margin-bottom:0;">{{index .D "cancel_btn"}}</button>
      <button type="button" id="launch_review_selection_btn" class="primary" style="margin-bottom:0;">{{index .D "sel_launch_btn"}}</button>
    </div>
  </div>
</div>

{{if .Favorites}}
  <h2>★ {{index .D "favored_studies"}}</h2>
  <div class="study_search_results">
    {{range .Favorites}}
      <div class="study_search_result">
        <a href="/{{$.Locale}}/studies/{{.Slug}}"><h5>★ {{.Title}}</h5></a>
        <div>
          <span class="study-meta-badge">♟ {{.GameCount}} {{index $.D "games_count_suffix"}}</span>
          <span class="study-meta-badge">📦 {{.HumanSize}}</span>
          {{if .IsTactics}}<span class="study-meta-badge" style="color:#33c3f0; font-weight:700;">{{index $.D "tactics_badge_label"}}</span>{{else}}<span class="study-meta-badge">⚪/⚫ {{.Color}}</span>{{end}}
          {{if gt .DueCount 0}}<span class="study-meta-badge study-due-hot">📅 {{.DueCount}} {{index $.D "srs_due_today_label"}}</span>{{end}}
          {{if gt .MasteryPct 0}}<span class="study-meta-badge">✓ {{.MasteryPct}}%</span>{{end}}
        </div>
        <div>
          <span class="study-meta-badge">🌳 {{if .ECOCode}}<a href="/{{$.Locale}}/openings?q={{.ECOCode}}">{{.OpeningDisplay $.Locale}}</a>{{else}}{{.OpeningDisplay $.Locale}}{{end}}</span>
        </div>
        {{if .Description}}<p>{{.Description}}</p>{{end}}
        <a href="/{{$.Locale}}/studies/{{.Slug}}/edit">{{index $.D "edit"}}</a>
        &nbsp;•&nbsp;
        <a href="/study_pgn/{{.ID}}.pgn" download="{{.Slug}}.pgn">{{index $.D "download_pgn"}}</a>
      </div>
    {{end}}
  </div>
  <hr>
{{end}}

<h2>{{index .D "your_studies"}} ({{len .Studies}})</h2>
{{if .Studies}}
  <div class="study_search_results">
    {{range .Studies}}
      <div class="study_search_result">
        <a href="/{{$.Locale}}/studies/{{.Slug}}"><h5>{{if .Favorite}}★ {{end}}{{.Title}}</h5></a>
        <div>
          <span class="study-meta-badge">♟ {{.GameCount}} {{index $.D "games_count_suffix"}}</span>
          <span class="study-meta-badge">📦 {{.HumanSize}}</span>
          {{if .IsTactics}}<span class="study-meta-badge" style="color:#33c3f0; font-weight:700;">{{index $.D "tactics_badge_label"}}</span>{{end}}
          {{if gt .DueCount 0}}<span class="study-meta-badge study-due-hot">📅 {{.DueCount}} {{index $.D "srs_due_today_label"}}</span>{{end}}
          {{if gt .MasteryPct 0}}<span class="study-meta-badge">✓ {{.MasteryPct}}%</span>{{end}}
        </div>
        <div>
          <span class="study-meta-badge">🌳 {{if .ECOCode}}<a href="/{{$.Locale}}/openings?q={{.ECOCode}}">{{.OpeningDisplay $.Locale}}</a>{{else}}{{.OpeningDisplay $.Locale}}{{end}}</span>
        </div>
        {{if .Description}}<p>{{.Description}}</p>{{end}}
        <a href="/{{$.Locale}}/studies/{{.Slug}}/edit">{{index $.D "edit"}}</a>
        &nbsp;•&nbsp;
        <a href="/study_pgn/{{.ID}}.pgn" download="{{.Slug}}.pgn">{{index $.D "download_pgn"}}</a>
      </div>
    {{end}}
  </div>
{{else}}
  <div class="highlight">
    <p>{{index .D "create_study_prompt"}}</p>
    <a href="/{{.Locale}}/studies/new"><button class="primary">{{index .D "create_a_study"}}</button></a>
  </div>
{{end}}
`))

var studySearchTmpl = template.Must(template.New("study_search").Parse(`
<h1>{{index .D "search_for_studies"}}</h1>
<form method="get" action="/{{.Locale}}/studies/search">
  {{if .ECOFilter}}<input type="hidden" name="eco" value="{{.ECOFilter}}">{{end}}
  <div class="row">
    <div class="nine columns">
      <input type="text" name="q" value="{{.Query}}" class="big_input" placeholder="{{index .D "search_placeholder"}}" autofocus>
    </div>
    <div class="three columns">
      <button type="submit" class="primary" style="width:100%">{{index .D "search_for_studies"}}</button>
    </div>
  </div>
</form>

{{if .ECOFilter}}
  <p>
    <span class="portable-badge">🌳 ECO: <b>{{.ECOFilter}}</b> &nbsp;<a href="/{{.Locale}}/studies/search?q={{.Query}}">✕</a></span>
    &nbsp; <a href="/{{.Locale}}/openings?q={{.ECOFilter}}">{{index .D "nav_eco_tree"}} →</a>
  </p>
{{end}}

<div class="study_search_results">
  {{range .Studies}}
    <div class="study_search_result">
      <a href="/{{$.Locale}}/studies/{{.Slug}}"><h5>{{if .Favorite}}★ {{end}}{{.Title}}</h5></a>
      <div>
        <span class="study-meta-badge">♟ {{.GameCount}} {{index $.D "games_count_suffix"}}</span>
        <span class="study-meta-badge">📦 {{.HumanSize}}</span>
        {{if gt .DueCount 0}}<span class="study-meta-badge study-due-hot">📅 {{.DueCount}} {{index $.D "srs_due_today_label"}}</span>{{end}}
        {{if gt .MasteryPct 0}}<span class="study-meta-badge">✓ {{.MasteryPct}}%</span>{{end}}
      </div>
      <div>
        <span class="study-meta-badge">🌳 {{if .ECOCode}}<a href="/{{$.Locale}}/openings?q={{.ECOCode}}">{{.OpeningDisplay $.Locale}}</a>{{else}}{{.OpeningDisplay $.Locale}}{{end}}</span>
      </div>
      {{if .Description}}<p>{{.Description}}</p>{{end}}
      <a href="/{{$.Locale}}/studies/{{.Slug}}/edit">{{index $.D "edit"}}</a>
    </div>
  {{end}}
</div>
`))

var ecoTreeTmpl = template.Must(template.New("eco_tree").Parse(`
<h1>🌳 {{index .D "eco_tree_title"}}</h1>
<p>{{index .D "eco_tree_subtitle"}}</p>

<div class="highlight" style="padding: 1em 1.2em; margin-bottom: 1.2em;">
  <input type="text" id="eco_tree_search" class="big_input" style="margin-bottom: 0.6em;"
         value="{{.InitialQuery}}" placeholder="{{index .D "eco_search_placeholder"}}" autocomplete="off">
  <div class="eco-vol-tabs" id="eco_vol_tabs">
    <button type="button" class="eco-vol-tab active" data-vol="ALL">{{index .D "eco_all_volumes"}}</button>
    {{range .Volumes}}
      <button type="button" class="eco-vol-tab" data-vol="{{.Letter}}">{{.Title $.Locale}}</button>
    {{end}}
  </div>
</div>

<div id="eco_volumes_container">
  {{range $vol := .Volumes}}
    <div class="eco-vol-section" data-vol-section="{{$vol.Letter}}">
      <h2>{{$vol.Title $.Locale}}</h2>
      <p style="opacity:0.85; margin-top:-0.5em;">{{$vol.Subtitle $.Locale}}</p>
      {{range $grp := $vol.Codes}}
        {{$cnt := index $.StudyCounts $grp.Code}}
        <div class="eco-code-card" data-code="{{$grp.Code}}">
          <div class="eco-code-header">
            <div>
              <span class="eco-code-badge">{{$grp.Code}}</span>
              <b>{{$grp.PrimaryName $.Locale}}</b>
              <div class="eco-sample-pgn">{{$grp.SamplePGN}}</div>
            </div>
            <div class="eco-actions">
              {{if gt $cnt 0}}
                <a href="/{{$.Locale}}/studies/search?eco={{$grp.Code}}" class="eco-study-count-badge">📚 {{$cnt}} {{index $.D "eco_studies_count"}}</a>
              {{end}}
              <a href="/{{$.Locale}}/studies/new?eco={{$grp.Code}}">{{index $.D "eco_create_here"}}</a>
            </div>
          </div>
          <details class="eco-details">
            <summary style="cursor:pointer; margin-top:6px; font-size:0.9em; opacity:0.88;">
              ▸ {{len $grp.Variations}} {{index $.D "eco_variations_label"}} ({{$grp.Code}})
            </summary>
            <div class="eco-var-list">
              {{range $v := $grp.Variations}}
                <div class="eco-var-row">
                  <span><b>{{$v.Name $.Locale}}</b></span>
                  <span class="eco-var-pgn">{{$v.PGN}}</span>
                </div>
              {{end}}
            </div>
          </details>
        </div>
      {{end}}
    </div>
  {{end}}
</div>

<script>
(function() {
  const searchInp = document.getElementById("eco_tree_search");
  const tabs = document.querySelectorAll(".eco-vol-tab");
  const sections = document.querySelectorAll(".eco-vol-section");
  let activeVol = "ALL";

  function applyFilter() {
    const q = (searchInp ? searchInp.value : "").toLowerCase().trim();
    sections.forEach(sec => {
      const vol = sec.getAttribute("data-vol-section");
      if (activeVol !== "ALL" && vol !== activeVol) {
        sec.style.display = "none";
        return;
      }
      let visibleInSec = 0;
      const cards = sec.querySelectorAll(".eco-code-card");
      cards.forEach(card => {
        if (q === "") {
          card.style.display = "";
          visibleInSec++;
          return;
        }
        const txt = card.textContent.toLowerCase();
        if (txt.includes(q)) {
          card.style.display = "";
          visibleInSec++;
          const det = card.querySelector("details");
          if (det && q.length >= 3) det.open = true;
        } else {
          card.style.display = "none";
        }
      });
      sec.style.display = visibleInSec > 0 ? "" : "none";
    });
  }

  tabs.forEach(tab => {
    tab.addEventListener("click", () => {
      activeVol = tab.getAttribute("data-vol") || "ALL";
      tabs.forEach(t => t.classList.toggle("active", t === tab));
      applyFilter();
    });
  });

  if (searchInp) {
    searchInp.addEventListener("input", applyFilter);
    if (searchInp.value.trim() !== "") {
      applyFilter();
    }
  }
})();
</script>
`))

var studyFormTmpl = template.Must(template.New("study_form").Parse(`
<h1>{{.FormHeading}}</h1>
<form action="{{.Action}}" method="post" enctype="multipart/form-data">
  <label for="study_title">{{index .D "title_label"}}</label>
  <input type="text" id="study_title" name="title" class="big_input" minlength="1" maxlength="150"
         value="{{.Study.Title}}" placeholder="{{index .D "title_placeholder"}}" required autofocus>

  <label for="study_description">{{index .D "desc_label"}}</label>
  <textarea id="study_description" name="description" class="big_input" maxlength="5000"
            placeholder="{{index .D "desc_placeholder"}}">{{.Study.Description}}</textarea>

  <label for="study_eco_code">🌳 {{index .D "opening_label"}} — <a href="/{{.Locale}}/openings" target="_blank" style="font-weight:normal;">{{index .D "nav_eco_tree"}}</a></label>
  <input type="text" id="eco_select_filter" class="big_input" style="margin-bottom: 6px;"
         placeholder="{{index .D "eco_filter_select_placeholder"}}" autocomplete="off">
  <select id="study_eco_code" name="eco_code" class="study_opening_id big_input">
    <option value="AUTO" {{if eq .SelectedECO "AUTO"}}selected{{end}}>{{index .D "eco_auto_detect_opt"}}</option>
    <option value="NONE" {{if eq .SelectedECO "NONE"}}selected{{end}}>{{index .D "eco_none_opt"}}</option>
    {{range $vol := .ECOVolumes}}
      <optgroup label="{{$vol.Title $.Locale}}">
        {{range $grp := $vol.Codes}}
          <option value="{{$grp.Code}}" data-moves="{{$grp.SamplePGN}}" {{if eq $grp.Code $.SelectedECO}}selected{{end}}>{{$grp.FullLabel $.Locale}} ({{$grp.SamplePGN}})</option>
        {{end}}
      </optgroup>
    {{end}}
  </select>

  <details style="margin-bottom: 1em;">
    <summary style="cursor:pointer; font-size:0.9em; opacity:0.85;">{{index .D "eco_general_cat_label"}}</summary>
    <select id="study_opening_id" name="opening_index" class="big_input" style="margin-top:6px;">
      {{range $idx, $name := .Openings}}
        <option value="{{$idx}}" {{if eq $idx $.Study.OpeningIndex}}selected{{end}}>{{$name}}</option>
      {{end}}
    </select>
  </details>

  <script>
  (function() {
    const filterInp = document.getElementById("eco_select_filter");
    const sel = document.getElementById("study_eco_code");
    if (!filterInp || !sel) return;
    filterInp.addEventListener("input", function() {
      const q = filterInp.value.toLowerCase().trim();
      let firstMatch = null;
      const groups = sel.querySelectorAll("optgroup");
      groups.forEach(grp => {
        let vis = 0;
        grp.querySelectorAll("option").forEach(opt => {
          const hay = (opt.textContent + " " + (opt.getAttribute("data-moves") || "")).toLowerCase();
          const ok = q === "" || hay.includes(q);
          opt.hidden = !ok;
          opt.style.display = ok ? "" : "none";
          if (ok) {
            vis++;
            if (!firstMatch) firstMatch = opt;
          }
        });
        grp.hidden = (q !== "" && vis === 0);
      });
      if (q !== "" && firstMatch) {
        sel.value = firstMatch.value;
      }
    });
  })();
  document.addEventListener("DOMContentLoaded", function() {
    const fileInp = document.getElementById("study_pgn");
    const titleInp = document.getElementById("study_title");
    if (fileInp && titleInp) {
      fileInp.addEventListener("change", function() {
        if (titleInp.value.trim() === "" && fileInp.files && fileInp.files[0]) {
          titleInp.value = fileInp.files[0].name.replace(/\.(pgn|txt)$/i, "").replace(/_/g, " ").trim();
        }
      });
    }
  });
  </script>

  <div class="pgn_choice highlight" style="padding: 1.2em; margin-top: 1em;">
    <p><b>{{index .D "pgn_section_intro"}}</b></p>
    <div class="row">
      <div class="one-half column">
        <label for="study_pgn">{{index .D "upload_pgn_label"}}</label>
        <input type="file" id="study_pgn" name="pgn" accept=".pgn,text/plain" multiple>
        {{if .IsEdit}}
          <label for="pgn_mode" style="margin-top:0.6em;">{{index .D "pgn_mode_label"}}</label>
          <select id="pgn_mode" name="pgn_mode">
            <option value="replace">{{index .D "pgn_mode_replace"}}</option>
            <option value="append">{{index .D "pgn_mode_append"}}</option>
          </select>
        {{end}}
      </div>
      <div class="one-half column">
        <label for="study_lichess_study">{{index .D "lichess_study_label"}}</label>
        <input type="text" id="study_lichess_study" name="lichess_study"
               value="{{.Study.LichessStudy}}" placeholder="https://lichess.org/study/ZWHbJIPd" class="big_input">
      </div>
    </div>

    <div style="margin-top: 0.8em;">
      <label for="pgn_text">{{index .D "paste_pgn_label"}}</label>
      <textarea id="pgn_text" name="pgn_text" class="big_input" rows="5"
                placeholder='[Event "Partida 1"]&#10;1. e4 c6 2. d4 d5 *'></textarea>
    </div>
  </div>

  <div class="row study_below_highlight" style="margin-top: 1em;">
    <div class="one-half column">
      <label for="study_color">{{index .D "side_label"}}</label>
      <select id="study_color" name="color">
        <option value="white" {{if and (not .Study.IsTactics) (ne .Study.Color "black")}}selected{{end}}>{{index .D "white"}}</option>
        <option value="black" {{if and (not .Study.IsTactics) (eq .Study.Color "black")}}selected{{end}}>{{index .D "black"}}</option>
        <option value="tactics" {{if .Study.IsTactics}}selected{{end}}>{{index .D "tactics_mode_opt"}}</option>
      </select>
    </div>
    <div class="one-half column">
      <label for="study_favorite">{{index .D "favorite_checkbox"}}</label>
      <input type="checkbox" id="study_favorite" name="favorite" value="true" {{if .Study.Favorite}}checked{{end}}>
    </div>
  </div>

  <div style="margin-top: 1.2em;">
    <button type="submit" class="primary">{{index .D "save_btn"}}</button>
    <a href="/{{.Locale}}/studies"><button type="button" class="tertiary">{{index .D "back_btn"}}</button></a>
  </div>
</form>

{{if .IsEdit}}
  <hr>
  <h2>{{index .D "delete_study_title"}}</h2>
  <p>{{index .D "delete_cannot_undo"}}</p>
  <a href="/{{.Locale}}/studies/{{.Study.Slug}}" data-method="delete" data-confirm="{{index .D "are_you_sure"}}">
    <button type="button" class="secondary">{{index .D "delete"}}</button>
  </a>
{{end}}
`))

var studyShowTmpl = template.Must(template.New("study_show").Parse(`
<h1 class="clicking_turns_on_hints">{{.Study.Title}}</h1>
<button type="button" id="exit_zen_floating_btn" class="zen_floating_exit_btn" title="{{index .D "zen_exit_btn"}}">{{index .D "zen_exit_btn"}}</button>
<div id="zen_feedback_strip" class="zen_feedback_strip hidden"></div>

{{if .IsMixedSession}}
<div id="mixed_session_banner" class="mixed_session_banner">
  <div>
    <span class="mixed_badge_tag">{{index .D "mixed_source_prefix"}}</span>
    <b id="mixed_source_title">...</b>
    <span id="mixed_source_meta" style="opacity:0.85; margin-left:6px;"></span>
  </div>
  <div style="display:flex; gap:8px; align-items:center;">
    <button type="button" id="mixed_next_pos_btn" class="primary" style="margin-bottom:0; height:34px; line-height:32px; padding:0 14px;">{{index .D "mixed_next_btn"}}</button>
    <a href="/{{.Locale}}"><button type="button" class="secondary" style="margin-bottom:0; height:34px; line-height:32px; padding:0 12px;">{{index .D "back_btn"}}</button></a>
  </div>
</div>
<div id="mixed_empty_notice" class="highlight hidden" style="padding:1.2em; margin-bottom:1.2em;">
  <p style="margin-bottom:0.8em;"><b>{{index .D "mixed_no_practiced_msg"}}</b></p>
  <a href="/{{.Locale}}"><button type="button" class="primary" style="margin-bottom:0;">{{index .D "back_btn"}}</button></a>
</div>
{{end}}

<div class="with_sidebar">
  <div id="game_container" class="sidebar_main">
    <div class="chessboard cg-wrap cg-board-wrap orientation-white manipulable" id="chessground"></div>
    <div id="board_blitz_bar_wrap" class="board_blitz_bar_wrap hidden">
      <div class="board_blitz_bar_track">
        <div id="board_blitz_bar_fill" class="board_blitz_bar_fill" style="width:100%;"></div>
      </div>
      <span id="board_blitz_bar_label" class="board_blitz_bar_label">10.0s</span>
    </div>
    <div id="board_quick_utils_bar" class="board_quick_utils_bar">
      <button type="button" id="quick_copy_fen_btn" class="quick_util_btn" data-base-label="{{index .D "quick_fen_btn"}}" title="FEN">{{index .D "quick_fen_btn"}}</button>
      <button type="button" id="quick_flip_board_btn" class="quick_util_btn" title="Girar tablero (F)">{{index .D "quick_flip_btn"}} <kbd class="mini_kbd">F</kbd></button>
      <button type="button" id="quick_hint_btn" class="quick_util_btn" title="Pista (H)">{{index .D "quick_hint_btn"}} <kbd class="mini_kbd">H</kbd></button>
      <button type="button" id="quick_reset_btn" class="quick_util_btn" title="Reiniciar (R)">{{index .D "quick_reset_btn"}} <kbd class="mini_kbd">R</kbd></button>
      <button type="button" id="quick_chapter_search_btn" class="quick_util_btn" title="Buscar capítulos (/)">{{index .D "quick_chapters_btn"}} <kbd class="mini_kbd">/</kbd></button>
      <button type="button" id="quick_zen_btn" class="quick_util_btn" title="Modo Zen (Z)">🧘 <kbd class="mini_kbd">Z</kbd></button>
      <button type="button" id="quick_shortcuts_btn" class="quick_util_btn" title="Atajos (?)">⌨️ <kbd class="mini_kbd">?</kbd></button>
    </div>
  </div>
  <div class="sidebar clicking_turns_on_hints">
    <div class="sidebar_innercontainer">
      ` + infoboxesHTML + `
      <div class="sidebar_padded">
        <div style="margin-bottom: 0.7em">
          <a class="icon large_clickarea" data-icon="-" id="hints" role="button">{{index .D "show_hints_btn"}}</a><br>
        </div>

        <div id="study_sidebar_tools_bar" class="study_sidebar_tools_bar">
          <a id="toggle_live_stockfish" class="sidebar_tool_pill" role="button" title="Stockfish WASM (S)">{{index .D "sidebar_stockfish_btn"}}</a>
          <a id="toggle_move_tree" class="sidebar_tool_pill" role="button" title="Árbol de jugadas (M)">{{index .D "sidebar_move_tree_btn"}}</a>
          <a id="toggle_blindfold_btn" class="sidebar_tool_pill" role="button" title="Modo a ciegas (B)">{{index .D "blindfold_btn"}}</a>
          <a id="toggle_blitz_timer_btn" class="sidebar_tool_pill" role="button" title="Temporizador configurable (T)">{{index .D "timer_btn"}}</a>
          {{if not .IsMixedSession}}
          <a id="toggle_notes_editor_btn" class="sidebar_tool_pill" role="button" title="Editor visual de notas y flechas (N)">{{index .D "notes_editor_btn"}}</a>
          {{end}}
          <a id="toggle_tactics_mode_btn" class="sidebar_tool_pill" role="button" title="Modo Táctica desde FEN">{{index .D "tactics_toggle_btn"}}</a>
          <a id="shortcuts_help_btn" class="sidebar_tool_pill" role="button" title="Atajos de teclado (?)">{{index .D "sidebar_shortcuts_btn"}}</a>
        </div>

        <div id="study_timer_bar" class="v4_tool_panel hidden">
          <div class="blitz_timer_top_row">
            <span id="blitz_timer_countdown" class="blitz_countdown_badge">10.0s</span>
            <div class="blitz_presets_wrap">
              <button type="button" class="blitz_preset_pill" data-sec="5">5s</button>
              <button type="button" class="blitz_preset_pill active" data-sec="10">10s</button>
              <button type="button" class="blitz_preset_pill" data-sec="15">15s</button>
              <button type="button" class="blitz_preset_pill" data-sec="30">30s</button>
              <input type="number" id="blitz_timer_custom_sec" min="1" max="600" value="10" title="Segundos por jugada" class="blitz_sec_input">
              <span style="font-size:1.1rem; opacity:0.8;">{{index .D "timer_sec_suffix"}}</span>
            </div>
            <button type="button" id="blitz_timer_pause_btn" class="blitz_pause_btn" title="Pausar / Reanudar">⏸</button>
          </div>
          <div class="blitz_bar_track">
            <div id="blitz_timer_fill" class="blitz_bar_fill" style="width:100%;"></div>
          </div>
        </div>

        <div id="study_blindfold_bar" class="v4_tool_panel hidden">
          <div style="display:flex; flex-wrap:wrap; gap:6px; align-items:center; margin-bottom:6px;">
            <select id="blindfold_submode" class="v4_compact_select">
              <option value="last">{{index .D "blindfold_mode_last"}}</option>
              <option value="empty">{{index .D "blindfold_mode_empty"}}</option>
            </select>
            <button type="button" id="blindfold_peek_btn" class="sidebar_tool_pill" style="margin-bottom:0;" title="Atajo: V">{{index .D "blindfold_peek_btn"}}</button>
          </div>
          <div style="display:flex; gap:6px; align-items:center;">
            <input type="text" id="blindfold_san_input" placeholder="{{index .D "blindfold_san_placeholder"}}" autocomplete="off" class="v4_compact_input">
            <button type="button" id="blindfold_san_submit" class="primary v4_compact_btn">{{index .D "blindfold_play_btn"}}</button>
          </div>
        </div>

        <div id="study_tactics_bar" class="v4_tool_panel hidden">
          <div style="display:flex; flex-wrap:wrap; gap:6px; align-items:center;">
            <button type="button" id="tactics_hint_btn" class="sidebar_tool_pill">{{index .D "tactics_hint_piece_btn"}}</button>
            <button type="button" id="tactics_solution_btn" class="sidebar_tool_pill">{{index .D "tactics_show_sol_btn"}}</button>
            <button type="button" id="tactics_first_move_btn" class="sidebar_tool_pill" title="Define si la primera jugada del PGN es tuya o el error previo del rival">{{index .D "tactics_first_self"}}</button>
            <button type="button" id="tactics_next_btn" class="sidebar_tool_pill" style="border-color:#33c3f0;">{{index .D "tactics_next_puzzle_btn"}}</button>
          </div>
        </div>

        <div id="study_sparring_box" class="v4_tool_panel sparring_active_panel hidden">
          <div style="display:flex; justify-content:space-between; align-items:center; gap:6px; flex-wrap:wrap; margin-bottom:6px;">
            <b>{{index .D "sf_sparring_title"}}</b>
            <div style="display:flex; align-items:center; gap:4px;">
              <span style="font-size:1.15rem;">{{index .D "sf_elo_label"}}</span>
              <select id="sparring_elo_select" class="v4_compact_select">
                <option value="1100">~1100 Elo</option>
                <option value="1400">~1400 Elo</option>
                <option value="1700" selected>~1700 Elo</option>
                <option value="2000">~2000 Elo</option>
                <option value="2300">~2300 Elo</option>
                <option value="2700">2700+ Máx</option>
              </select>
            </div>
          </div>
          <div id="sparring_status_text" style="font-size:1.2rem; opacity:0.9; margin-bottom:6px;">—</div>
          <div style="display:flex; flex-wrap:wrap; gap:6px;">
            <button type="button" id="sparring_undo_btn" class="sidebar_tool_pill">{{index .D "sf_undo_btn"}}</button>
            <button type="button" id="sparring_reset_btn" class="sidebar_tool_pill">{{index .D "sf_restart_pos_btn"}}</button>
            <button type="button" id="sparring_exit_btn" class="sidebar_tool_pill active">{{index .D "sf_exit_sparring_btn"}}</button>
          </div>
        </div>

        {{if not .IsMixedSession}}
        <div id="study_notes_editor_box" class="v4_tool_panel hidden">
          <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:4px;">
            <b>{{index .D "notes_editor_title"}}</b>
            <span id="notes_move_label" style="font-family:monospace; font-size:1.15rem; opacity:0.85;">[Inicio]</span>
          </div>
          <div style="font-size:1.12rem; opacity:0.82; margin-bottom:6px;">{{index .D "notes_editor_help"}}</div>
          <div style="display:flex; flex-wrap:wrap; gap:5px; align-items:center; margin-bottom:6px;">
            <button type="button" class="notes_brush_pill active" data-brush-color="green" title="Verde">🟢</button>
            <button type="button" class="notes_brush_pill" data-brush-color="red" title="Rojo">🔴</button>
            <button type="button" class="notes_brush_pill" data-brush-color="blue" title="Azul">🔵</button>
            <button type="button" class="notes_brush_pill" data-brush-color="yellow" title="Amarillo">🟡</button>
            <button type="button" id="notes_clear_shapes_btn" class="sidebar_tool_pill" style="margin-left:auto;">{{index .D "notes_clear_shapes_btn"}}</button>
          </div>
          <textarea id="notes_comment_input" rows="3" placeholder="{{index .D "notes_placeholder"}}" class="notes_textarea"></textarea>
          <div style="display:flex; justify-content:space-between; align-items:center; gap:8px; margin-top:6px;">
            <span id="notes_status_msg" style="font-size:1.15rem; opacity:0.9;"></span>
            <button type="button" id="notes_save_btn" class="primary v4_compact_btn">{{index .D "notes_save_btn"}}</button>
          </div>
        </div>
        {{end}}

        <div id="study_stockfish_box" class="study_stockfish_box hidden">
          <div class="sf_header_row">
            <span><b>{{index .D "sf_panel_title"}}</b> <span id="sf_depth_label" class="sf_depth_label">d0</span></span>
            <span id="sf_score_badge" class="sf_score_badge">0.00</span>
          </div>
          <div class="sf_eval_bar_track">
            <div id="sf_eval_bar_white" class="sf_eval_bar_white" style="width: 50%;"></div>
          </div>
          <div id="sf_pv_line" class="sf_pv_line">—</div>
        </div>
        <div id="study_move_tree_box" class="study_move_tree_box hidden"></div>
        <div id="comments" class="study_comments"></div>
      </div>
    </div>
  </div>
</div>

<div class="options_area options_grid_3col">
  <div class="option_item">
    <a class="icon" data-icon="!" id="play_stockfish" href="/{{.Locale}}/play-stockfish#rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1" title="{{index .D "play_vs_stockfish"}}">{{index .D "play_vs_stockfish"}}</a>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="/" id="analysis_board" href="https://lichess.org/analysis" target="_blank" rel="noopener" title="{{index .D "analyze_position_title"}}">{{index .D "analyze_position"}}</a>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="." id="reset_line">{{index .D "reset_line"}}</a>
  </div>
  <div class="option_item">
    {{if .IsMixedSession}}
      <a href="/{{.Locale}}/stats" class="icon" data-icon="+">📊 {{index .D "nav_stats"}}</a>
    {{else if not .Study.Favorite}}
      <a href="/study_favorite/{{.Study.Slug}}" data-method="post" class="icon" data-icon="#">{{index .D "favorite_study"}}</a>
    {{else}}
      <a href="/study_unfavorite/{{.Study.Slug}}" data-method="post" class="icon" data-icon="&quot;">{{index .D "unfavorite_study"}}</a>
    {{end}}
  </div>
  <div class="option_item">
    <a class="icon" data-icon="-" id="arrows_toggle">placeholder</a>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="3" id="comments_toggle" title="{{index .D "comments_toggle_title"}}">placeholder</a>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="(" id="line_review" title="{{index .D "line_review_title"}}">placeholder</a>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="-" id="arrow_type" title="{{index .D "arrow_type_title"}}">placeholder</a>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="(" id="move_delay">{{index .D "move_delay_label"}} <span id="move_delay_time">placeholder</span></a>
  </div>
  <div class="option_item">
    <div id="max_depth_container" title="{{index .D "max_depth_title"}}">
      <a class="icon" data-icon="+">{{index .D "max_depth_label"}}</a>
      <a id="max_depth_label" class="max_depth_label">placeholder</a>
      <a id="max_depth_sub" class="max_depth_ctrl" role="button">-</a><input type="range" id="max_depth_range" class="max_depth_range" min="1" max="1"><a id="max_depth_add" class="max_depth_ctrl" role="button">+</a>
    </div>
  </div>
  <div class="option_item">
    <a class="icon" data-icon="$" id="key_move" title="{{index .D "key_move_title"}}">placeholder</a>
  </div>
  <div class="option_item">
    <span class="repeat_error_wrap">
      <a class="icon" data-icon="." id="repeat_from_error" role="button" title="{{index .D "repeat_from_error_title"}}">{{index .D "repeat_from_error_btn"}}</a>
      <a id="repeat_error_auto_toggle" class="repeat_error_auto_pill" role="button" title="{{index .D "repeat_auto_title"}}">{{index .D "auto_off_label"}}</a>
    </span>
  </div>
</div>

<div class="study_chapter_toolbar">
  <div class="srs_toolbar_strip">
    <div class="srs_stats_badges">
      <span id="srs_due_badge" class="srs_pill">📅 0 {{index .D "srs_due_today_label"}}</span>
      <span id="srs_mastery_badge" class="srs_pill">✓ 0/{{.Study.GameCount}} {{index .D "srs_mastered_label"}} (0%)</span>
      <div id="study_daily_goal_pill" class="srs_pill study_goal_pill">
        <span>🎯 <b id="study_goal_text">0/50</b></span>
        <span class="mini_goal_track"><span id="study_goal_fill" class="mini_goal_fill" style="width:0%;"></span></span>
      </div>
    </div>
    <div style="display:flex; flex-wrap:wrap; gap:0.5rem;">
      <button type="button" id="continue_vs_sf_btn" class="secondary chapter_tool_btn">{{index .D "continue_sf_btn"}}</button>
      <button type="button" id="smart_review_btn" class="secondary chapter_tool_btn" title="{{index .D "smart_review_title"}} (Q)">{{index .D "smart_review_btn"}}</button>
    </div>
  </div>

  <div class="v5_study_controls_strip">
    <div class="v5_control_chip">
      <label for="depth_trainer_select" style="margin:0; font-size:1.15rem;">{{index .D "depth_label"}}</label>
      <select id="depth_trainer_select" class="v4_compact_select">
        <option value="0">{{index .D "depth_full"}}</option>
        <option value="6">6 {{index .D "depth_n_moves"}}</option>
        <option value="8">8 {{index .D "depth_n_moves"}}</option>
        <option value="10">10 {{index .D "depth_n_moves"}}</option>
        <option value="12">12 {{index .D "depth_n_moves"}}</option>
        <option value="16">16 {{index .D "depth_n_moves"}}</option>
      </select>
    </div>
    <button type="button" id="only_key_moves_btn" class="secondary chapter_tool_btn" title="{{index .D "only_key_moves_title"}} (K)">{{index .D "only_key_moves_btn"}}</button>
    <button type="button" id="toggle_alt_move_btn" class="secondary chapter_tool_btn active" title="{{index .D "alt_move_toggle_title"}}">{{index .D "alt_move_toggle_btn"}}</button>
    <button type="button" id="toggle_learn_mode_btn" class="secondary chapter_tool_btn" title="{{index .D "learn_mode_title"}} (L)">{{index .D "learn_mode_btn"}}</button>
    <select id="blitz_trainer_select" class="v4_compact_select" title="Blitz Trainer">
      <option value="0">{{index .D "blitz_select_off"}}</option>
      <option value="5">⏱ 5s</option>
      <option value="10">⏱ 10s</option>
      <option value="15">⏱ 15s</option>
      <option value="30">⏱ 30s</option>
    </select>
    <button type="button" id="toggle_zen_mode_btn" class="secondary chapter_tool_btn" title="Atajo: Z">{{index .D "zen_mode_btn"}}</button>
  </div>

  <div id="study_learn_bar" class="v5_learn_bar hidden">
    <span id="learn_stage_badge" class="mixed_badge_tag">Tramo 1</span>
    <span id="learn_phase_text" style="font-weight:600;">—</span>
    <button type="button" id="learn_skip_demo_btn" class="primary v4_compact_btn" style="margin-left:auto;">{{index .D "learn_skip_demo_btn"}}</button>
  </div>

  <div class="study_progress_block">
    <a style="display: block; padding-bottom: 5px;" href="#" data-icon="+" class="icon modal_open" id="progress">{{index .D "progress_label"}}</a>
    <div id="chapter_progress"></div>
  </div>

  <div class="study_chapter_controls_row">
    <div class="chapter_selection_modern" id="chapter_picker_wrapper">
      <label for="chapter_picker_btn"><span id="chapter_count_label" data-base-label="{{index .D "chapter_selection"}}">{{index .D "chapter_selection"}} ({{.Study.GameCount}})</span></label>
      <div class="chapter_picker_bar">
        <button type="button" id="chapter_prev_btn" class="chapter_nav_btn" title="{{index .D "prev_chapter_title"}}">◀</button>
        <button type="button" id="chapter_picker_btn" class="chapter_picker_trigger" aria-haspopup="listbox" aria-expanded="false">
          <span id="chapter_picker_current_text">...</span>
          <span class="chapter_picker_caret">▾</span>
        </button>
        <button type="button" id="chapter_next_btn" class="chapter_nav_btn" title="{{index .D "next_chapter_title"}}">▶</button>
      </div>
      <div id="chapter_picker_dropdown" class="chapter_picker_dropdown hidden">
        <div class="chapter_picker_search_wrap">
          <input type="text" id="chapter_picker_search" placeholder="{{index .D "filter_chapters_placeholder"}}" autocomplete="off">
        </div>
        <div id="chapter_picker_list" class="chapter_picker_list" role="listbox"></div>
      </div>
      <select id="chapter_select" class="hidden"></select>
    </div>

    <div class="chapter_action_buttons">
      <button type="button" id="play_line_btn" class="secondary chapter_tool_btn" title="{{index .D "play_line_title"}}">{{index .D "play_line_btn"}}</button>
      <button type="button" id="random_line_pos_btn" class="secondary chapter_tool_btn" title="{{index .D "random_line_pos_title"}}">{{index .D "random_line_pos_btn"}}</button>
      <button type="button" id="pause_chapter_btn" class="secondary chapter_tool_btn">{{index .D "pause_chapter_btn"}}</button>
      {{if not .IsMixedSession}}
      <button type="button" id="edit_variant_pgn_btn" class="secondary chapter_tool_btn">{{index .D "edit_variant_pgn_btn"}}</button>
      <button type="button" id="split_study_btn" class="secondary chapter_tool_btn">{{index .D "split_study_btn"}}</button>
      <button type="button" id="download_study_pgn_btn" class="secondary chapter_tool_btn">{{index .D "download_pgn_btn"}}</button>
      {{end}}
    </div>
  </div>
</div>

{{if not .IsMixedSession}}
<div class="highlight clicking_turns_on_hints">
  <b>{{index .D "description_heading"}}</b>
  <p>{{if .Study.Description}}{{.Study.Description}}{{else}}—{{end}}</p>
  <p>
    <a href="/{{.Locale}}/studies/{{.Study.Slug}}/edit">{{index .D "edit"}}</a>
    &nbsp;•&nbsp;
    <a href="/study_pgn/{{.Study.ID}}.pgn" download="{{.Study.Slug}}.pgn">{{index .D "download_pgn"}} ({{.Study.HumanSize}})</a>
    &nbsp;•&nbsp;
    <a href="/{{.Locale}}/audit">🔍 {{index .D "nav_audit"}}</a>
    &nbsp;•&nbsp;
    <a href="/{{.Locale}}/stats">📊 {{index .D "nav_stats"}}</a>
  </p>
  <b>{{index .D "opening_heading"}}</b>
  <p>{{if .Study.ECOCode}}🌳 <a href="/{{.Locale}}/openings?q={{.Study.ECOCode}}">{{.Study.OpeningDisplay .Locale}}</a>{{else}}{{.Study.OpeningDisplay .Locale}}{{end}}</p>
</div>
{{end}}

<link rel="stylesheet" href="/css/chessground.css?v=5.5.0"/>
<script>
  function clean_pgn(pgn) {
    pgn = String(pgn || "");
    pgn = pgn.replace(/^\ufeff/, "").replace(/\ufeff/g, "");
    pgn = pgn.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
    pgn = pgn.replace(/&gt;/g, '>');
    pgn = pgn.replace(/&lt;/g, '<');
    pgn = pgn.replace(/&quot;/g, '"');
    pgn = pgn.replace(/&#39;/g, "'");
    return pgn;
  }
  window.clean_pgn = clean_pgn;
  var pgn = "";
  window.MIXED_SESSION_MODE = {{if .IsMixedSession}}true{{else}}false{{end}};
  window.MIXED_SESSION_KIND = "{{if .MixedMode}}{{.MixedMode}}{{end}}";
  window.pgn_url = window.MIXED_SESSION_MODE ? "" : "/study_pgn/{{.Study.ID}}.pgn?v={{.UpdatedUnix}}";
  var color = "{{.Study.Color}}";
  window.study_base_color = "{{.Study.Color}}";
  window.is_tactics_study = {{if .Study.IsTactics}}true{{else}}false{{end}};
  window.study_slug = "{{.Study.Slug}}";
  window.study_title_meta = {{.Study.Title}};
  window.study_eco_code = "{{.Study.ECOCode}}";
  var study_id = "{{.Study.ID}}";
  window.study_id = study_id;
  var logged_in = true;

  var i18n = window.i18n = {};
  i18n.info_intro = {{index .D "i18n_info_intro"}};
  i18n.info_arrows = {{index .D "i18n_info_arrows"}};
  i18n.error_wrong_move = {{index .D "i18n_error_wrong_move"}};
  i18n.success_right_move = {{index .D "i18n_success_right_move"}};
  i18n.success_end_of_line = {{index .D "i18n_success_end_of_line"}};
  i18n.translation_chapter = {{index .D "i18n_translation_chapter"}};
  i18n.suggestion_first_pgn_arrow = {{index .D "i18n_suggestion_first_pgn"}};
  i18n.suggestion_first_neglected_move = {{index .D "i18n_suggestion_neglected"}};
  i18n.suggestion_favorite = {{index .D "i18n_suggestion_favorite"}};
  i18n.suggestion_share = {{index .D "i18n_suggestion_share"}};
  i18n.suggestion_account = {{index .D "i18n_suggestion_account"}};
  i18n.suggestion_comment = {{index .D "i18n_suggestion_comment"}};
  i18n.suggestion_100moves = {{index .D "i18n_suggestion_100moves"}};
  i18n.suggestion_250moves = {{index .D "i18n_suggestion_250moves"}};
  i18n.arrows_new2x = {{index .D "i18n_arrows_new2x"}};
  i18n.arrows_new5x = {{index .D "i18n_arrows_new5x"}};
  i18n.arrows_always = {{index .D "i18n_arrows_always"}};
  i18n.arrows_hidden = {{index .D "i18n_arrows_hidden"}};
  i18n.arrow_type_both = {{index .D "i18n_arrow_type_both"}};
  i18n.arrow_type_playable = {{index .D "i18n_arrow_type_playable"}};
  i18n.arrow_type_pgn = {{index .D "i18n_arrow_type_pgn"}};
  i18n.review_slow = {{index .D "i18n_review_slow"}};
  i18n.review_fast = {{index .D "i18n_review_fast"}};
  i18n.key_move_enabled = {{index .D "i18n_key_move_enabled"}};
  i18n.key_move_disabled = {{index .D "i18n_key_move_disabled"}};
  i18n.slow = {{index .D "i18n_slow"}};
  i18n.fast = {{index .D "i18n_fast"}};
  i18n.medium = {{index .D "i18n_medium"}};
  i18n.instant = {{index .D "i18n_instant"}};
  i18n.comments_when_arrows = {{index .D "i18n_comments_when_arrows"}};
  i18n.comments_always_on = {{index .D "i18n_comments_always_on"}};
  i18n.comments_hidden = {{index .D "i18n_comments_hidden"}};
  i18n.confirm_reset_progress = {{index .D "i18n_confirm_reset_progress"}};
  i18n.response = {{index .D "i18n_response"}};
  i18n.max_depth = {{index .D "max_depth_label"}};
  i18n.overlay_playable_move = {{index .D "i18n_overlay_playable_move"}};
  i18n.overlay_playable_short = {{index .D "i18n_overlay_playable_short"}};
  i18n.overlay_pgn_arrow = {{index .D "i18n_overlay_pgn_arrow"}};
  i18n.overlay_pgn_arrow_only = {{index .D "i18n_overlay_pgn_arrow_only"}};
  i18n.overlay_frequently_played = {{index .D "i18n_overlay_frequently"}};

  i18n.repeat_from_error_label = {{index .D "repeat_from_error_btn"}};
  i18n.auto_on_label = {{index .D "auto_on_label"}};
  i18n.auto_off_label = {{index .D "auto_off_label"}};
  i18n.move_short = {{index .D "move_short"}};
  i18n.info_repeating_from_error = {{index .D "info_repeating_from_error"}};
  i18n.info_no_error_yet = {{index .D "info_no_error_yet"}};
  i18n.info_random_position = {{index .D "info_random_position"}};
  i18n.variant_pgn_saved = {{index .D "variant_pgn_saved"}};
  i18n.err_variant_pgn_empty = {{index .D "err_variant_pgn_empty"}};
  i18n.err_variant_pgn_syntax = {{index .D "err_variant_pgn_syntax"}};
  i18n.err_variant_pgn_no_moves = {{index .D "err_variant_pgn_no_moves"}};
  i18n.err_variant_illegal_move = {{index .D "err_variant_illegal_move"}};
  i18n.err_variant_save_failed = {{index .D "err_variant_save_failed"}};

  i18n.play_line_btn = {{index .D "play_line_btn"}};
  i18n.stop_line_btn = {{index .D "stop_line_btn"}};
  i18n.info_playing_line = {{index .D "info_playing_line"}};
  i18n.info_playback_stopped = {{index .D "info_playback_stopped"}};
  i18n.info_playback_finished = {{index .D "info_playback_finished"}};
  i18n.smart_review_btn = {{index .D "smart_review_btn"}};
  i18n.smart_review_active_btn = {{index .D "smart_review_active_btn"}};
  i18n.srs_due_today_label = {{index .D "srs_due_today_label"}};
  i18n.srs_mastered_label = {{index .D "srs_mastered_label"}};
  i18n.srs_today_badge = {{index .D "srs_today_badge"}};
  i18n.info_smart_review_on = {{index .D "info_smart_review_on"}};
  i18n.info_smart_review_off = {{index .D "info_smart_review_off"}};
  i18n.tree_start_label = {{index .D "tree_start_label"}};
  i18n.split_in_place_done = {{index .D "split_in_place_done"}};

  i18n.tactics_first_self = {{index .D "tactics_first_self"}};
  i18n.tactics_first_opp = {{index .D "tactics_first_opp"}};
  i18n.tactics_solved_clean = {{index .D "tactics_solved_clean"}};
  i18n.tactics_solved_assisted = {{index .D "tactics_solved_assisted"}};
  i18n.blindfold_illegal_san = {{index .D "blindfold_illegal_san"}};
  i18n.timer_timeout_msg = {{index .D "timer_timeout_msg"}};
  i18n.continue_sf_btn = {{index .D "continue_sf_btn"}};
  i18n.sf_game_over = {{index .D "sf_game_over"}};
  i18n.notes_saved_msg = {{index .D "notes_saved_msg"}};
  i18n.mixed_no_practiced_msg = {{index .D "mixed_no_practiced_msg"}};

  i18n.info_no_key_moves_chapter = {{index .D "info_no_key_moves_chapter"}};
  i18n.info_depth_reached = {{index .D "info_depth_reached"}};
  i18n.alt_move_warning = {{index .D "alt_move_warning"}};
  i18n.alt_move_prefix = {{index .D "alt_move_prefix"}};
  i18n.alt_move_on_msg = {{index .D "alt_move_on_msg"}};
  i18n.alt_move_off_msg = {{index .D "alt_move_off_msg"}};
  i18n.learn_stage_demo = {{index .D "learn_stage_demo"}};
  i18n.learn_stage_test = {{index .D "learn_stage_test"}};
  i18n.learn_completed_msg = {{index .D "learn_completed_msg"}};
  i18n.pause_chapter_btn = {{index .D "pause_chapter_btn"}};
  i18n.paused_chapter_btn = {{index .D "paused_chapter_btn"}};
  i18n.paused_badge = {{index .D "paused_badge"}};
  i18n.quick_fen_btn = {{index .D "quick_fen_btn"}};
  i18n.quick_fen_copied = {{index .D "quick_fen_copied"}};
  i18n.daily_goal_done = {{index .D "daily_goal_done"}};
  i18n.info_notes_only_chapter = {{index .D "info_notes_only_chapter"}};
</script>
<script defer type="text/javascript" src="/js/study.js?v=5.5.0"></script>

<div id="progress_modal" class="modal">
  <div class="modal-content modal_flex_card" style="max-width: 700px;">
    <div class="modal_fixed_header">
      <span class="modal_close">&times;</span>
      <h3 style="margin-bottom:0;">{{index .D "study_progress_title"}}</h3>
    </div>
    <div class="modal_scroll_body">
      <div class="study_progress" id="study_progress" style="max-height:none; overflow-y:visible;"></div>
    </div>
    {{if not .IsMixedSession}}
    <div class="modal_fixed_footer">
      <button id="study_progress_reset" class="primary" style="margin-bottom:0;">{{index .D "reset_progress_btn"}}</button>
    </div>
    {{end}}
  </div>
</div>

<div id="edit_variant_pgn_modal" class="modal">
  <div class="modal-content variant_pgn_modal_content modal_flex_card">
    <div class="modal_fixed_header">
      <span class="modal_close" id="close_variant_pgn_modal">&times;</span>
      <h3 style="margin-bottom:0.2em;">{{index .D "edit_variant_pgn_title"}}</h3>
      <p id="edit_variant_pgn_subtitle" style="opacity:0.85; font-weight:600; margin-bottom:0;"></p>
    </div>
    <div class="modal_scroll_body">
      <div id="edit_variant_pgn_error" class="variant_pgn_error hidden"></div>
      <textarea id="edit_variant_pgn_textarea" class="variant_pgn_textarea" rows="12" spellcheck="false"></textarea>
    </div>
    <div class="modal_fixed_footer">
      <button type="button" id="cancel_variant_pgn_btn" class="secondary" style="margin-bottom:0">{{index .D "cancel_btn"}}</button>
      <button type="button" id="save_variant_pgn_btn" class="primary" style="margin-bottom:0">{{index .D "save_variant_pgn_btn"}}</button>
    </div>
  </div>
</div>

<div id="split_study_modal" class="modal">
  <div class="modal-content split_modal_content modal_flex_card">
    <div class="modal_fixed_header">
      <span class="modal_close" id="close_split_study_modal">&times;</span>
      <h3 style="margin-bottom:0.5em;">✂️ {{index .D "split_study_title"}}</h3>
      <div class="split_mode_tabs" style="margin-bottom:0; border-bottom:none; padding-bottom:0;">
        <button type="button" class="split_mode_tab active" data-split-mode="tree">{{index .D "split_tab_tree"}}</button>
        <button type="button" class="split_mode_tab" data-split-mode="filter">{{index .D "split_tab_filter"}}</button>
        <button type="button" class="split_mode_tab" data-split-mode="blocks">{{index .D "split_tab_blocks"}}</button>
      </div>
    </div>

    <div class="modal_scroll_body">
      <div id="split_panel_tree">
        <label for="split_tree_scope">{{index .D "split_tree_scope_label"}}</label>
        <select id="split_tree_scope" class="big_input">
          <option value="current">{{index .D "split_tree_scope_current"}}</option>
          <option value="all">{{index .D "split_tree_scope_all"}}</option>
        </select>

        <label for="split_tree_depth">{{index .D "split_tree_depth_label"}}</label>
        <input type="number" id="split_tree_depth" class="big_input" min="0" max="60" value="0">

        <label for="split_tree_dest">{{index .D "split_tree_dest_label"}}</label>
        <select id="split_tree_dest" class="big_input">
          <option value="replace">{{index .D "split_tree_dest_replace"}}</option>
          <option value="new_study">{{index .D "split_tree_dest_new"}}</option>
        </select>

        <div id="split_tree_title_wrap" class="hidden">
          <label for="split_tree_new_title">{{index .D "split_new_title_label"}}</label>
          <input type="text" id="split_tree_new_title" class="big_input" placeholder="{{.Study.Title}} (Dividido)">
        </div>
      </div>

      <div id="split_panel_filter" class="hidden">
        <label for="split_filter_query">{{index .D "split_filter_query_label"}}</label>
        <input type="text" id="split_filter_query" class="big_input" placeholder="Ej. Dragón, Najdorf, Cap. 1...">

        <div class="row">
          <div class="one-half column">
            <label for="split_filter_from">{{index .D "split_filter_from_label"}}</label>
            <input type="number" id="split_filter_from" class="big_input" min="1" value="1">
          </div>
          <div class="one-half column">
            <label for="split_filter_to">{{index .D "split_filter_to_label"}}</label>
            <input type="number" id="split_filter_to" class="big_input" min="1" value="{{.Study.GameCount}}">
          </div>
        </div>

        <label for="split_filter_title">{{index .D "split_new_title_label"}}</label>
        <input type="text" id="split_filter_title" class="big_input" placeholder="{{.Study.Title}} — Selección">

        <label style="margin-top:0.5em;">
          <input type="checkbox" id="split_filter_move">
          {{index .D "split_filter_move_checkbox"}}
        </label>
      </div>

      <div id="split_panel_blocks" class="hidden">
        <label for="split_block_size">{{index .D "split_block_size_label"}}</label>
        <input type="number" id="split_block_size" class="big_input" min="1" max="5000" value="50">

        <label for="split_block_title">{{index .D "split_block_title_label"}}</label>
        <input type="text" id="split_block_title" class="big_input" value="{{.Study.Title}}">
      </div>

      <div id="split_preview_box" class="split_preview_box"></div>
    </div>

    <div class="modal_fixed_footer">
      <button type="button" id="cancel_split_study_btn" class="secondary" style="margin-bottom:0">{{index .D "cancel_btn"}}</button>
      <button type="button" id="confirm_split_study_btn" class="primary" style="margin-bottom:0">{{index .D "split_confirm_btn"}}</button>
    </div>
  </div>
</div>

<div id="shortcuts_modal" class="modal">
  <div class="modal-content variant_pgn_modal_content modal_flex_card">
    <div class="modal_fixed_header">
      <span class="modal_close" id="close_shortcuts_modal">&times;</span>
      <h3 style="margin-bottom:0;">⌨️ {{index .D "shortcuts_modal_title"}}</h3>
    </div>
    <div class="modal_scroll_body">
      <div class="shortcuts_grid">
        <div class="shortcut_row"><span>{{index .D "sc_hints"}}</span><span><kbd class="key_badge">Space</kbd> / <kbd class="key_badge">H</kbd></span></div>
        <div class="shortcut_row"><span>{{index .D "sc_play_line"}}</span><kbd class="key_badge">P</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_reset"}}</span><kbd class="key_badge">R</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_repeat_err"}}</span><kbd class="key_badge">E</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_random_pos"}}</span><kbd class="key_badge">A</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_flip"}}</span><kbd class="key_badge">F</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_zen"}}</span><kbd class="key_badge">Z</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_search_ch"}}</span><kbd class="key_badge">/</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_smart_queue"}}</span><kbd class="key_badge">Q</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_key_moves"}}</span><kbd class="key_badge">K</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_learn"}}</span><kbd class="key_badge">L</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_move_tree"}}</span><kbd class="key_badge">M</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_stockfish"}}</span><kbd class="key_badge">S</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_blindfold"}}</span><kbd class="key_badge">B</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_peek"}}</span><kbd class="key_badge">V</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_timer"}}</span><kbd class="key_badge">T</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_notes"}}</span><kbd class="key_badge">N</kbd></div>
        <div class="shortcut_row"><span>{{index .D "sc_prev_next"}}</span><span><kbd class="key_badge">←</kbd> <kbd class="key_badge">→</kbd></span></div>
        <div class="shortcut_row"><span>{{index .D "sc_help"}}</span><kbd class="key_badge">?</kbd></div>
      </div>
    </div>
  </div>
</div>
`))

var endgameIndexTmpl = template.Must(template.New("endgame_index").Parse(`
<h1>{{index .D "endgames_title"}}</h1>
<p>{{index .D "endgames_intro"}}</p>
{{range .Chapters}}
  <div class="highlight">
    <h2>{{.Name $.Locale}}</h2>
    <p>{{.Desc $.Locale}}</p>
    <a href="/{{$.Locale}}/endgames/{{.Slug}}"><button class="secondary">{{index $.D "learn_btn"}}</button></a>
  </div>
{{end}}
`))

var endgameChapterTmpl = template.Must(template.New("endgame_chapter").Funcs(template.FuncMap{
	"add1": func(i int) int { return i + 1 },
}).Parse(`
<ul class="breadcrumb">
  <li><a href="/{{.Locale}}/endgames">{{index .D "nav_endgames"}}</a></li>
  <li>{{.Chapter.Name .Locale}}</li>
</ul>
<h1>{{.Chapter.Name .Locale}}</h1>
<p>{{.Chapter.Desc .Locale}}</p>

{{range $sub := .Chapter.Subchapters}}
  <h2 class="endgame_fix">{{$sub.Name $.Locale}}</h2>
  {{if $sub.Desc $.Locale}}<p>{{$sub.Desc $.Locale}}</p>{{end}}
  {{range $idx, $_ := $sub.Games}}
    {{$num := add1 $idx}}
    <a class="endgame_chapter_link" href="/{{$.Locale}}/endgames/{{$.Chapter.Slug}}/{{$sub.Slug}}/{{$num}}">
      <span id="{{$.Chapter.Slug}}_{{$sub.Slug}}_{{$num}}" class="endgame_chapter_span">{{$num}}</span>
    </a>
  {{end}}
{{end}}

<hr>
<p class="endgame_fix">{{.Chapter.Body .Locale}}</p>

<script>
  let solves = JSON.parse(localStorage.getItem("solved_endgames")) || [];
  for (let i of solves) {
    let d = document.getElementById(i);
    if (d != null) {
      d.classList.add("endgame_solved");
    }
  }
</script>
`))

var endgameGameTmpl = template.Must(template.New("endgame_game").Parse(`
<ul class="breadcrumb">
  <li><a href="/{{.Locale}}/endgames">{{index .D "nav_endgames"}}</a></li>
  <li><a href="/{{.Locale}}/endgames/{{.Chapter.Slug}}">{{.Chapter.Name .Locale}}</a></li>
  <li>{{.Subchapter.Name .Locale}} {{.Index}}</li>
</ul>

<div class="with_sidebar">
  <div id="game_container" class="sidebar_main">
    <div class="chessboard cg-wrap cg-board-wrap orientation-white manipulable" id="chessground"></div>
  </div>
  <div class="sidebar">
    ` + infoboxesHTML + `
    <p id="todo">{{index .D "white_to_play_and"}} <span id="target"></span></p>
    <div id="progress_container">
      <div class="progress-bar">
        <span id="progress" class="progress-bar-fill"></span>
      </div>
      <span id="progress_reason"></span>
      <br>
    </div>
    <a class="icon" data-icon="." id="reset">{{index .D "reset_btn"}}</a>
    <a href="{{.NextURL}}"><button id="next" class="hidden continue_button">{{index .D "continue_btn"}}</button></a>
  </div>
</div>

<p>FEN: <input id="display_fen"> <a id="copy_fen">Copy</a> | <a id="lichess_analysis" target="_blank" rel="noopener">Lichess Analysis</a></p>
<script src="/stockfish/stockfish.js"></script>
<script>
  let fen = "{{.Game.FEN}}";
  let target_result = "{{.Game.Result}}";
  let id = "{{.Chapter.Slug}}_{{.Subchapter.Slug}}_{{.Index}}";
  let i18n = {
    success: {{index .D "endgame_success"}},
    error: {{index .D "endgame_try_again"}}
  };
</script>
<link rel="stylesheet" href="/css/chessground.css?v=5.5.0"/>
<script defer type="text/javascript" src="/js/endgames.js?v=5.5.0"></script>
`))

var playStockfishTmpl = template.Must(template.New("play_stockfish").Parse(`
<h1>{{index .D "stockfish_title"}}</h1>
<div class="with_sidebar">
  <div id="game_container" class="sidebar_main">
    <div class="chessboard cg-wrap cg-board-wrap orientation-white manipulable" id="chessground"></div>
  </div>
  <div class="sidebar">
    <p><a id="reset_white">{{index .D "stockfish_reset_white"}}</a> &nbsp;|&nbsp; <a id="reset_black">{{index .D "stockfish_reset_black"}}</a></p>
    <div style="margin-bottom: 0.9em;">
      <label for="sf_elo_level">{{index .D "sf_elo_label"}}</label>
      <select id="sf_elo_level" class="big_input">
        <option value="1100">Nivel 1 (~1100 Elo)</option>
        <option value="1400">Nivel 2 (~1400 Elo)</option>
        <option value="1700" selected>Nivel 3 (~1700 Elo)</option>
        <option value="2000">Nivel 4 (~2000 Elo)</option>
        <option value="2300">Nivel 5 (~2300 Elo)</option>
        <option value="2700">Máximo (2700+ Elo)</option>
      </select>
    </div>
    <button id="takeback">{{index .D "stockfish_takeback"}}</button>
    <div id="progress_container" style="margin-top: 1em;">
      <div class="progress-bar">
        <span id="progress" class="progress-bar-fill"></span>
      </div>
      <span class="progress_reason" id="progress_reason"></span>
    </div>
  </div>
</div>
<script src="/stockfish/stockfish.js"></script>
<link rel="stylesheet" href="/css/chessground.css?v=5.5.0"/>
<script defer type="text/javascript" src="/js/play_stockfish.js?v=5.5.0"></script>
<p style="margin-top:1.5em;">{{index .D "stockfish_desc"}}</p>
`))

var achievementsTmpl = template.Must(template.New("achievements").Parse(`
<h1>{{index .D "achievements_title"}}</h1>
<p>{{index .D "achievements_desc"}}</p>
<div id="achievement_container"></div>
`))

var customTacticTmpl = template.Must(template.New("custom_tactic").Parse(`
<div class="highlight" style="padding: 1em 1.2em; margin-bottom: 1.4em; display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:0.8em;">
  <div>
    <b>{{index .D "home_import_tactics_btn"}}</b> — <span style="opacity:0.88;">{{index .D "tactics_mode_opt"}}</span>
  </div>
  <a href="/{{.Locale}}/studies/new?mode=tactics"><button type="button" class="primary" style="margin-bottom:0;">{{index .D "home_import_tactics_btn"}}</button></a>
</div>
<div class="with_sidebar">
  <div id="game_container" class="sidebar_main">
    <div class="chessboard cg-wrap cg-board-wrap orientation-white manipulable" id="chessground"></div>
  </div>
  <div class="sidebar">
    <h1>{{index .D "custom_tactic_title"}}</h1>
    ` + infoboxesHTML + `
    <span id="to_win"></span><span id="bold_span"></span>
    <a href="/{{.Locale}}/tactics/custom">
      <button id="next" class="hidden continue_button">{{index .D "reset_btn"}}</button>
    </a>
    <details class="hidden" id="solution">
      <summary>{{index .D "solution_label"}}</summary>
      <span id="solution_moves"></span>
    </details>
  </div>
</div>

<link rel="stylesheet" href="/css/chessground.css?v=5.5.0"/>
<form class="hidden">
  <input type="text" id="fen" value="">
  <input type="text" id="color" value="">
  <input type="text" id="moves" value="">
  <input type="text" id="last_move" value="">
</form>
<script>
function clean_input(i) {
  if (i == undefined) return "";
  return i.replace(/[^a-zA-Z0-9-_#+!= /]/g, '');
}
let rawHash = document.location.hash.slice(1);
let defaultPuzzle = "r3k3/pppb4/6N1/3Pp3/N3n2b/8/PP1P2PP/R1B2K1R b q - 0 17;Bb5+ d3 Bxd3+ Kg1 Bf2#;h8g6";
let decoded = defaultPuzzle;
if (rawHash) {
  try { decoded = atob(rawHash); } catch(_e) {}
}
let t = decoded.split(";");
let fen = clean_input(t[0]);
let side = fen.split(" ")[1] === "b" ? "black" : "white";
let moves = clean_input(t[1]);
let last_move = clean_input(t[2]) || "";
var old_fen = "";

document.getElementById("fen").value = fen;
document.getElementById("color").value = side;
document.getElementById("moves").value = moves;
document.getElementById("last_move").value = last_move;
document.getElementById("solution_moves").innerText = moves;

let i18n = {
  your_turn: {{index .D "tactic_your_turn"}},
  find_the_best_white: {{index .D "tactic_find_white"}},
  find_the_best_black: {{index .D "tactic_find_black"}},
  keep_going: {{index .D "tactic_keep_going"}},
  best_move: {{index .D "tactic_best_move"}},
  success: {{index .D "tactic_success"}},
  wrong_move: {{index .D "tactic_wrong"}},
  keep_trying: {{index .D "tactic_keep_trying"}}
};

document.addEventListener('DOMContentLoaded', function () {
  document.getElementById('create_button').addEventListener('click', function() {
    let f = document.getElementById("fen_input").value.trim();
    let m = document.getElementById("moves_input").value.trim();
    let l = document.getElementById("last_move_input").value.trim();
    if (!f || !m) return;
    window.location.hash = btoa(f + ";" + m + ";" + l);
    location.reload();
  });
});
</script>
<script defer type="text/javascript" src="/js/tactics.js?v=5.5.0"></script>
<hr>
<div>
  <h2>{{index .D "make_own_tactic"}}</h2>
  <label for="fen_input">FEN:</label>
  <input type="text" id="fen_input" class="big_input" placeholder="r3k3/pppb4/6N1/3Pp3/N3n2b/8/PP1P2PP/R1B2K1R b q - 0 17">
  <label for="moves_input">{{index .D "moves_label"}}:</label>
  <input type="text" id="moves_input" class="big_input" placeholder="Bb5+ d3 Bxd3+ Kg1 Bf2#">
  <label for="last_move_input">{{index .D "last_move_label"}}:</label>
  <input type="text" id="last_move_input" class="big_input" placeholder="h8g6">
  <br>
  <button id="create_button" class="primary">{{index .D "create_btn"}}</button>
</div>
`))

func init() {
	// Register add1 helper for endgameChapterTmpl
}

func renderPage(w http.ResponseWriter, r *http.Request, locale, title string, bodyHTML template.HTML) {
	loc := normLocale(locale)
	alt := "en"
	if loc == "en" {
		alt = "es"
	}
	subPath := r.URL.Path
	if len(subPath) >= 3 && (subPath[:3] == "/es" || subPath[:3] == "/en") {
		subPath = subPath[3:]
	}
	if subPath == "" {
		subPath = ""
	}

	flashInfo, flashErr := popFlash(w, r)

	data := LayoutData{
		Locale:          loc,
		AltLocale:       alt,
		CurrentPath:     subPath,
		Title:           title,
		FlashInfo:       flashInfo,
		FlashError:      flashErr,
		D:               getDict(loc),
		Body:            bodyHTML,
		V55Boards:       V55Boards,
		V55Pieces:       V55Pieces,
		V55BoardIDsJSON: V55BoardIDsJSON,
		V55PieceIDsJSON: V55PieceIDsJSON,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var buf bytes.Buffer
	if err := layoutTmpl.Execute(&buf, data); err != nil {
		http.Error(w, fmt.Sprintf("template error: %v", err), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(buf.Bytes())
}
