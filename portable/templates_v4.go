package main

import "html/template"

var statsPageTmpl = template.Must(template.New("stats_page").Funcs(template.FuncMap{
	"add1": func(i int) int { return i + 1 },
	"barPct": func(val, max int) int {
		if max <= 0 || val <= 0 {
			return 0
		}
		p := (val * 100) / max
		if p < 6 {
			p = 6
		}
		if p > 100 {
			p = 100
		}
		return p
	},
}).Parse(`
<h1>{{index .D "stats_title"}}</h1>
<p>{{index .D "stats_subtitle"}}</p>

<div class="stats_kpi_grid">
  <div class="stats_kpi_card">
    <div class="stats_kpi_label">{{index .D "stats_streak_card"}}</div>
    <div class="stats_kpi_value" id="stats_current_streak">{{.current_streak}} <small>{{index .D "stats_days_suffix"}}</small></div>
    <div class="stats_kpi_sub">{{index .D "stats_best_streak"}} <b>{{.best_streak}}</b> {{index .D "stats_days_suffix"}}</div>
  </div>
  <div class="stats_kpi_card">
    <div class="stats_kpi_label">♟ {{index .D "stats_moves_today"}}</div>
    <div class="stats_kpi_value" id="stats_today_moves">{{.today_moves}}</div>
    <div class="stats_kpi_sub">{{index .D "stats_total_moves"}} <b>{{.total_moves}}</b></div>
  </div>
  <div class="stats_kpi_card">
    <div class="stats_kpi_label">✓ {{index .D "stats_global_acc"}}</div>
    <div class="stats_kpi_value" id="stats_global_acc">{{.global_acc_pct}}%</div>
    <div class="stats_kpi_sub">SRS + Táctica</div>
  </div>
</div>

<div class="stats_section_card">
  <h2 style="margin-top:0; font-size:2.1rem;">{{index .D "stats_forecast_title"}}</h2>
  <div class="forecast_bars_grid" id="stats_forecast_grid">
    {{range .forecast}}
      <div class="forecast_day_col">
        <div class="forecast_count_num">{{.DueNodes}}</div>
        <div class="forecast_bar_outer">
          <div class="forecast_bar_inner" style="height: {{barPct .DueNodes $.max_forecast}}%;"></div>
        </div>
        <div class="forecast_day_lbl">{{.Label}}</div>
      </div>
    {{end}}
  </div>
</div>

{{if .eco_rows}}
<div class="stats_section_card">
  <h2 style="margin-top:0; font-size:2.1rem;">{{index .D "stats_eco_title"}}</h2>
  <div class="eco_stats_list">
    {{range .eco_rows}}
      <div class="eco_stat_row">
        <div class="eco_stat_info">
          <b>{{if ne .Family "OTHER"}}<a href="/{{$.Locale}}/studies/search?eco={{.Family}}">{{.Label}}</a>{{else}}{{.Label}}{{end}}</b>
          <span style="font-size:1.18rem; opacity:0.8; margin-left:8px;">({{.Studies}} estudios • {{.Attempts}} jug.)</span>
        </div>
        <div class="eco_stat_metrics">
          <span class="srs_pill">🎯 Precisión: <b>{{.AccuracyPct}}%</b></span>
          <span class="srs_pill">✓ Dominio SRS: <b>{{.MasteryPct}}%</b></span>
        </div>
      </div>
    {{end}}
  </div>
</div>
{{end}}

<div class="stats_section_card">
  <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:10px; margin-bottom:1em;">
    <h2 style="margin:0; font-size:2.1rem;">{{index .D "stats_top10_title"}}</h2>
    {{if .top_failed}}
      <a href="/{{.Locale}}/review?mode=top_errors" id="train_top10_failed_link">
        <button type="button" id="train_top10_failed_btn" class="primary" style="margin-bottom:0;">{{index .D "stats_train_top10_btn"}}</button>
      </a>
    {{end}}
  </div>

  {{if .top_failed}}
    <div class="top_failed_list" id="stats_top_failed_list">
      {{range $idx, $pos := .top_failed}}
        <div class="failed_pos_card">
          <div class="failed_pos_rank">#{{add1 $idx}}</div>
          <div class="failed_pos_body">
            <div>
              <b>{{$pos.StudyTitle}}</b>
              <span style="opacity:0.82;"> — {{$pos.ChapterName}}</span>
              {{if $pos.ECOCode}}<span class="eco-code-badge" style="margin-left:6px;">{{$pos.ECOCode}}</span>{{end}}
            </div>
            <div style="font-size:1.25rem; margin-top:3px;">
              <span style="color:#ff8a80; font-weight:700;">❌ {{$pos.Errors}} fallos</span>
              &nbsp;•&nbsp; Jugada <b>{{$pos.MoveNum}}</b>
              {{if $pos.ExpectedSAN}}&nbsp;•&nbsp; Repertorio: <code style="font-weight:700;">{{$pos.ExpectedSAN}}</code>{{end}}
            </div>
            {{if $pos.MoveTrail}}
              <div class="eco-sample-pgn" style="margin-top:3px;">{{$pos.MoveTrail}}</div>
            {{end}}
          </div>
          <div class="failed_pos_actions">
            <a href="/{{$.Locale}}/studies/{{$pos.StudySlug}}?ch={{$pos.ChapterIdx}}&path={{$pos.AccessPathStr}}">
              <button type="button" class="secondary" style="margin-bottom:0; height:34px; line-height:32px; padding:0 12px;">{{index $.D "stats_train_one_btn"}}</button>
            </a>
          </div>
        </div>
      {{end}}
    </div>
  {{else}}
    <p style="opacity:0.88; margin-bottom:0;">{{index .D "stats_no_errors_yet"}}</p>
  {{end}}
</div>
`))

var auditPageTmpl = template.Must(template.New("audit_page").Parse(`
<h1>{{index .D "audit_title"}}</h1>
<p>{{index .D "audit_subtitle"}}</p>

<div class="highlight" style="padding: 1.3em; margin-bottom: 1.5em;">
  <div class="row">
    <div class="four columns">
      <label for="audit_username">{{index .D "audit_user_label"}}</label>
      <input type="text" id="audit_username" class="big_input" placeholder="Ej. DrNykterstein">
    </div>
    <div class="four columns">
      <label for="audit_side">{{index .D "audit_color_label"}}</label>
      <select id="audit_side" class="big_input">
        <option value="auto">{{index .D "audit_color_auto"}}</option>
        <option value="white">{{index .D "white"}}</option>
        <option value="black">{{index .D "black"}}</option>
      </select>
    </div>
    <div class="four columns">
      <label for="audit_study_scope">{{index .D "audit_scope_label"}}</label>
      <select id="audit_study_scope" class="big_input">
        <option value="ALL">{{index .D "audit_scope_all"}} ({{len .Studies}})</option>
        {{range .Studies}}
          <option value="{{.ID}}">{{.Title}} ({{.Color}})</option>
        {{end}}
      </select>
    </div>
  </div>

  <div class="row" style="margin-top: 0.6em;">
    <div class="five columns">
      <label for="audit_pgn_files">{{index .D "audit_upload_label"}}</label>
      <input type="file" id="audit_pgn_files" accept=".pgn,text/plain" multiple>
    </div>
    <div class="seven columns">
      <label for="audit_pgn_text">{{index .D "audit_paste_label"}}</label>
      <textarea id="audit_pgn_text" class="big_input" rows="4" placeholder='[White "MiUsuario"]&#10;[Black "Rival"]&#10;1. e4 c5 2. Nf3 d6 3. Bc4 *'></textarea>
    </div>
  </div>

  <div style="margin-top: 0.8em; display:flex; align-items:center; gap:12px; flex-wrap:wrap;">
    <button type="button" id="audit_run_btn" class="primary" style="margin-bottom:0;">{{index .D "audit_run_btn"}}</button>
    <span id="audit_status_msg" style="font-weight:600;"></span>
  </div>
</div>

<div id="audit_results_section" class="hidden">
  <div class="stats_kpi_grid" id="audit_summary_cards"></div>

  <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:10px; margin: 1.2em 0;">
    <div style="display:flex; gap:6px; flex-wrap:wrap;" id="audit_filter_tabs">
      <button type="button" class="sidebar_tool_pill active" data-audit-filter="all">Todas</button>
      <button type="button" class="sidebar_tool_pill" data-audit-filter="player">⚠️ Mis desviaciones</button>
      <button type="button" class="sidebar_tool_pill" data-audit-filter="opponent">🧭 Novedades del rival</button>
      <button type="button" class="sidebar_tool_pill" data-audit-filter="in_book">✓ Dentro de repertorio</button>
    </div>
    <div style="display:flex; gap:8px; flex-wrap:wrap; align-items:center;">
      <button type="button" id="audit_eval_sf_btn" class="secondary" style="margin-bottom:0;">{{index .D "audit_eval_sf_btn"}}</button>
      <button type="button" id="audit_bulk_due_btn" class="primary" style="margin-bottom:0;">{{index .D "audit_bulk_due_btn"}}</button>
    </div>
  </div>
  <div id="audit_sf_status" style="font-size:1.2rem; font-weight:600; margin-bottom:0.7em;"></div>

  <div id="audit_deviations_list" class="top_failed_list"></div>
</div>

<script defer type="text/javascript" src="/js/audit.js?v=5.5.0"></script>
`))
