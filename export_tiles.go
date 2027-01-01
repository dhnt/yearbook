package main

import (
	"html/template"
	"regexp"
	"sort"
	"strconv"
)

// exportTiles derives an export-only reading order without changing review data.
type exportTile struct {
	Card
	Number    int
	Label     string
	Chart     template.HTML
	ChartNote string
}
type tilePage struct {
	Title    string
	Year     int
	NextYear int
	Tiles    []exportTile
}

func makeTilePage(year int, title string, cards []Card) tilePage {
	ordered := append([]Card(nil), cards...)
	rank := func(c Card) int {
		if c.Kind == "intro" {
			return 0
		}
		if c.Kind == "highlight" {
			return 1
		}
		if c.Kind == "chart" {
			return 3
		}
		if c.Kind == "next" {
			return 4
		}
		return 2
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := rank(ordered[i]), rank(ordered[j])
		if a != b {
			return a < b
		}
		return ordered[i].Month < ordered[j].Month
	})
	d := tilePage{Title: title, Year: year, NextYear: year + 1}
	for i, c := range ordered {
		label := monthName(c.Month)
		// A retrospective title must not acquire an invented January event date.
		if c.Kind == "intro" {
			label = "Opening"
		} else if c.Kind == "next" {
			label = "Next year"
		} else if c.Kind == "highlight" {
			label = "Highlight"
		} else if c.Kind == "chart" {
			label = "The year"
		} else if beforeYearTitle.MatchString(c.Title) {
			label = c.Title
		}
		t := exportTile{Card: c, Number: i + 1, Label: label}
		if c.Kind == "chart" {
			t.Chart, t.ChartNote = chartSVG(year, c.Weeks)
		}
		d.Tiles = append(d.Tiles, t)
	}
	return d
}

var beforeYearTitle = regexp.MustCompile(`^Before [0-9]{4}$`)

var exportTmpl = template.Must(template.New("tiles").Funcs(template.FuncMap{
	"number": func(n int) string {
		const digits = "0123456789"
		if n < 10 {
			return "0" + string(digits[n])
		}
		return strconv.Itoa(n)
	},
	"plural": func(n int, one, many string) string {
		if n == 1 {
			return strconv.Itoa(n) + " " + one
		}
		return strconv.Itoa(n) + " " + many
	},
}).Parse(exportTilesTemplate))

const exportTilesCSS = `
:root{color-scheme:light dark;--paper:#f3f1e9;--ink:#202820;--muted:#475246;--line:#64705f;--tile:#e4eadc;--c2:#e9dfd1;--c3:#dce6ed;--c4:#eee3b6;--c5:#e5ddeb;--c6:#d6e7e2;--lead:#d8eb9c;--link:#153d32}
*{box-sizing:border-box}html{-webkit-text-size-adjust:100%}body{margin:0;background:var(--paper);color:var(--ink);font:17px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}a{color:var(--link);text-underline-offset:.18em;text-decoration-thickness:1px;overflow-wrap:anywhere}a:focus-visible{outline:3px solid currentColor;outline-offset:5px}main,header{max-width:1240px;margin:auto;padding:0 32px}.masthead{padding-top:48px;padding-bottom:36px;display:grid;grid-template-columns:1fr 1fr;gap:24px;align-items:end}.year{font-size:clamp(100px,17vw,224px);font-weight:850;line-height:.78;letter-spacing:-.085em;margin:0 0 12px -8px}.heading{padding-bottom:8px}h1{overflow-wrap:anywhere;min-width:0;font-size:clamp(28px,3.2vw,46px);line-height:1.05;letter-spacing:-.045em;margin:0 0 24px;max-width:490px}.count{font-size:14px;font-weight:650;letter-spacing:.07em;text-transform:uppercase;margin:0;display:flex;gap:12px;align-items:center}.count b{font-size:24px;letter-spacing:-.06em}.count::before{content:"";width:36px;height:2px;background:currentColor}.wall{display:grid;grid-template-columns:repeat(12,minmax(0,1fr));gap:16px;padding-bottom:48px}.tile{grid-column:span 4;background:var(--tile);border:1px solid transparent;border-radius:24px;padding:26px;min-width:0;overflow-wrap:anywhere;display:flex;flex-direction:column}.tile:nth-child(12n+1){grid-column:span 7;background:var(--lead)}.tile:nth-child(12n+2){grid-column:span 5;background:var(--c2)}.tile:nth-child(12n+3){background:var(--c3)}.tile:nth-child(12n+4){background:var(--c4)}.tile:nth-child(12n+5){background:var(--c5)}.tile:nth-child(12n+6){grid-column:span 5;background:var(--c6)}.tile:nth-child(12n+7){grid-column:span 7;background:#25372b;--ink:#f0f3e9;--muted:#c4cebf;--link:#d3efba;color:var(--ink)}.tile:nth-child(12n+7) .body{font-size:clamp(22px,2.25vw,30px);line-height:1.35;letter-spacing:-.025em;font-weight:550}.tile:nth-child(12n+8){background:var(--c2)}.tile:nth-child(12n+9){background:var(--c3)}.tile:nth-child(12n+10){background:var(--c5)}.tile:nth-child(12n+11){grid-column:span 6;background:var(--c4)}.tile:nth-child(12n+12){grid-column:span 6;background:var(--lead)}.tile-top{display:flex;align-items:center;justify-content:space-between;gap:18px;margin-bottom:28px;color:var(--muted)}.number{font-size:32px;font-weight:750;line-height:1;letter-spacing:-.06em;color:var(--ink)}.label{font-size:12px;font-weight:650;letter-spacing:.06em;text-align:right;text-transform:uppercase}.tile h2{font-size:clamp(23px,2.15vw,31px);line-height:1.1;letter-spacing:-.035em;margin:0 0 18px;font-weight:750}.tile h2 a{color:inherit}.tile p{margin:0 0 12px}.tile p:last-child{margin-bottom:0}.tile.k-intro .body,.tile.k-next .body{font-size:clamp(22px,2.25vw,30px);line-height:1.35;letter-spacing:-.025em;font-weight:550}.tile.k-intro h2,.tile.k-next h2{font-size:20px}.body{flex:1}.chips{display:flex;flex-wrap:wrap;gap:8px;list-style:none;padding:0;margin:0 0 16px;font-size:14px;font-weight:600}.chips li{border:1px solid var(--line);border-radius:8px;padding:3px 8px}.broke{border-top:1px solid var(--line);margin-top:18px;padding-top:16px}.broke h3{font-size:15px;margin:0 0 10px}.chart{width:100%;height:auto;display:block;margin:20px 0}.chart .bar{fill:var(--link)}.chart .zero{opacity:.3}.chart .top{fill:var(--ink)}.chart text{font:12px system-ui;fill:var(--ink)}.chart-note{font-size:14px}.empty{grid-column:1/-1;padding:48px 0}.sr{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0}footer{max-width:1240px;margin:auto;padding:0 32px 40px;color:var(--muted);font-size:14px}footer p{max-width:720px;margin:0}footer a{color:inherit}.k-chart{grid-column:span 12!important}
@media(prefers-color-scheme:dark){:root{--paper:#141a17;--ink:#f0f3e9;--muted:#c4cebf;--line:#8d9a87;--tile:#29392e;--c2:#43382f;--c3:#2c3b46;--c4:#443e27;--c5:#3d3345;--c6:#243e39;--lead:#34451e;--link:#d3efba}.tile:nth-child(12n+7){background:#eee3b6;--ink:#202820;--muted:#475246;--link:#153d32}}
@media(max-width:800px){main,header{padding-left:20px;padding-right:20px}.wall{grid-template-columns:repeat(2,minmax(0,1fr))}.tile:nth-child(n){grid-column:span 1}.tile.k-chart{grid-column:1/-1!important}.masthead{padding-top:36px}.year{font-size:clamp(100px,20vw,160px)}.tile{padding:22px}}
@media(max-width:540px){main,header{padding-left:16px;padding-right:16px}.masthead{grid-template-columns:1fr;gap:24px;padding-top:32px;padding-bottom:24px}.year{font-size:128px}.heading{padding:0}h1{overflow-wrap:anywhere;min-width:0;font-size:34px;max-width:300px;margin-bottom:18px}.wall{grid-template-columns:minmax(0,1fr);gap:12px}.tile:nth-child(n){grid-column:1}.tile{padding:24px;border-radius:20px}.tile h2{font-size:27px}.tile-top{margin-bottom:24px}.tile.k-intro .body,.tile.k-next .body{font-size:24px}.chart text{font-size:20px}.chart .odd{display:none}}
@media(prefers-reduced-motion:reduce){*,*::before,*::after{animation:none!important;transition:none!important;scroll-behavior:auto!important}}
@media print{:root{color-scheme:light;--paper:#fff;--ink:#111;--muted:#333;--line:#777;--tile:#fff;--c2:#fff;--c3:#fff;--c4:#fff;--c5:#fff;--c6:#fff;--lead:#fff;--link:#111}main,header{max-width:none;padding-left:0;padding-right:0}.masthead{padding-top:0}.year{font-size:100px;margin-left:0}.wall{display:block}.tile:nth-child(n){break-inside:avoid;border:1px solid var(--line);margin-bottom:14px;padding:18px;border-radius:12px}.tile-top{margin-bottom:14px}.tile h2{font-size:22px}.tile.k-intro .body,.tile.k-next .body,.tile:nth-child(12n+7) .body{font-size:20px}.tile:nth-child(12n+7){background:#fff;--ink:#111;--muted:#333;--link:#111}footer{padding:10px 0;font-size:10pt}body{font-size:11pt}a{text-decoration:underline}}
`
const exportTilesTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:"><meta name="referrer" content="no-referrer"><title>{{.Title}} · {{.Year}}</title><style>` + exportTilesCSS + `</style></head><body>
<header class="masthead"><p class="year">{{.Year}}</p><div class="heading"><h1>{{.Title}}</h1><p class="count"><b>{{len .Tiles}}</b> {{if eq (len .Tiles) 1}}moment{{else}}moments{{end}}</p></div></header>
<main><div class="wall">{{range .Tiles}}<article class="tile k-{{.Kind}}" data-tile="{{.Number}}"><div class="tile-top"><span class="number" aria-label="Card {{.Number}}">{{number .Number}}</span><span class="label">{{.Label}}</span></div>
<h2{{if or (eq .Kind "intro") (eq .Kind "next")}} class="sr"{{end}}>{{if and .URL (ne .Kind "intro") (ne .Kind "next")}}<a href="{{.URL}}" rel="noopener noreferrer">{{.Title}}</a>{{else}}{{.Title}}{{end}}</h2>
{{if and (eq .Kind "month") (or .Stats.Commits .Stats.Projects .Stats.Fixes)}}<ul class="chips">{{if .Stats.Commits}}<li>{{plural .Stats.Commits "commit" "commits"}}</li>{{end}}{{if .Stats.Projects}}<li>{{plural .Stats.Projects "project" "projects"}}</li>{{end}}{{if .Stats.Fixes}}<li>{{plural .Stats.Fixes "fix" "fixes"}}</li>{{end}}</ul>{{end}}
<div class="body">{{range .Body}}<p>{{.}}</p>{{end}}{{if .Chart}}{{.Chart}}<p class="chart-note">{{.ChartNote}}</p>{{end}}{{if .Broke}}<div class="broke"><h3>What broke, what I learned</h3>{{range .Broke}}<p>{{.}}</p>{{end}}</div>{{end}}</div>{{if and .URL (or (eq .Kind "intro") (eq .Kind "next"))}}<p class="read-more"><a href="{{.URL}}" rel="noopener noreferrer" aria-label="Read more: {{.Title}}">Read more</a></p>{{end}}</article>{{else}}<p class="empty">No cards approved yet. Everything is still private.</p>{{end}}</div></main><footer><p>Every card on this page was approved by hand; everything else stayed on my computer. <a href="https://github.com/dhnt/yearbook" rel="noopener noreferrer">Made with yearbook</a>, designed for general use and first built for the DEV New Year Challenge 2026. Built on <a href="https://github.com/dhnt/bashy" rel="noopener noreferrer">bashy</a> (open source).</p></footer></body></html>`
