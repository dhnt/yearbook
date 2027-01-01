package main

import (
	"bytes"
	"fmt"
	"html/template"
	"reflect"
	"sort"
	"strings"
	"time"
)

// exportable re-checks an approved card. It returns the reason it must stay out, or "".
func exportable(sc *Scrubber, c Card) string {
	if c.Status != "approved" {
		return "not approved"
	}
	if c.Hold {
		return "held by the scrubber"
	}
	if c.Hash != c.computeHash() {
		return "changed after approval"
	}
	again := c
	again.Body = append([]string(nil), c.Body...)
	again.Broke = append([]string(nil), c.Broke...)
	scrubCard(sc, &again)
	again.Status, again.Flags = c.Status, c.Flags
	if again.Hold || !reflect.DeepEqual(again, c) {
		return "the second scrub found something"
	}
	return ""
}

type group struct {
	Month, Name string
	Cards       []Card
}

// actData is one card with the page token, for the Approve form.
type actData struct {
	Card
	Token string
}

type wordSlot struct {
	Kind, Title, Hint, Text string
	Max                     int
	Card                    *Card
}

type pageData struct {
	Title, Year string
	NextYear    string
	Intro       string
	Highlight   string
	Next        string
	Projects    []string
	Words       []wordSlot
	Totals      Stats
	Posts       int
	Milestones  int
	Chart       template.HTML
	ChartNote   string
	Groups      []group
	DemoSample  bool
	Review      bool
	Token       string
	Counts      [4]int
	Notice      string
	Generated   string
}

// Export builds the public page from approved cards only. refused names cards left out.
func Export(st *State) ([]byte, []string, error) {
	sc := st.scrubber()
	var cards []Card
	var refused []string
	for _, c := range st.Cards {
		if c.Status != "approved" {
			continue
		}
		if why := exportable(sc, c); why != "" {
			refused = append(refused, c.ID+": "+why)
			continue
		}
		cards = append(cards, c)
	}
	title, fl, hold := sc.Text("title", st.Title)
	if hold || len(fl) > 0 {
		title = fmt.Sprintf("%d in review", st.Year)
		refused = append(refused, "page title: had private text; replaced")
	}
	d := makeTilePage(st.Year, title, cards)
	var b bytes.Buffer
	if err := exportTmpl.Execute(&b, d); err != nil {
		return nil, refused, err
	}
	return b.Bytes(), refused, nil
}

func build(year int, title string, cards []Card) *pageData {
	d := &pageData{Title: title, Year: fmt.Sprint(year), NextYear: fmt.Sprint(year + 1), Projects: projects(cards)}
	cards = append([]Card(nil), cards...)
	decorate(cards, d.Projects)
	by := map[string][]Card{}
	for _, c := range cards {
		text := ""
		if len(c.Body) > 0 {
			text = c.Body[0]
		}
		switch c.Kind {
		case "intro":
			d.Intro = text
			continue
		case "highlight":
			d.Highlight = text
			continue
		case "next":
			d.Next = text
			continue
		case "chart":
			d.Chart, d.ChartNote = chartSVG(year, c.Weeks)
			continue
		case "month":
			d.Totals.Commits += c.Stats.Commits
			d.Totals.Fixes += c.Stats.Fixes
		case "post":
			d.Posts++
		case "milestone":
			d.Milestones++
		}
		by[c.Month] = append(by[c.Month], c)
	}
	var months []string
	for m := range by {
		months = append(months, m)
	}
	sort.Strings(months)
	for _, m := range months {
		d.Groups = append(d.Groups, group{Month: m, Name: monthName(m), Cards: by[m]})
	}
	return d
}

// projects lists the project names that start month lines ("name: subject"), in order.
func projects(cards []Card) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range cards {
		if c.Kind != "month" {
			continue
		}
		for _, l := range append(append([]string(nil), c.Body...), c.Broke...) {
			if p, _, ok := strings.Cut(l, ": "); ok && !seen[p] && !strings.Contains(p, " ") {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

type lineParts struct {
	Dot        int // colour index, -1 for none
	Proj, Text string
}

// decorate fills the page-only line parts of each card.
func decorate(cards []Card, projs []string) {
	for i := range cards {
		c := &cards[i]
		c.BodyL, c.BrokeL = nil, nil
		for _, l := range c.Body {
			p := lineParts{-1, "", l}
			if c.Kind == "month" {
				p = splitLine(projs, l)
			}
			c.BodyL = append(c.BodyL, p)
		}
		for _, l := range c.Broke {
			c.BrokeL = append(c.BrokeL, splitLine(projs, l))
		}
	}
}

func splitLine(projs []string, l string) lineParts {
	if p, rest, ok := strings.Cut(l, ": "); ok {
		for i, q := range projs {
			if q == p {
				return lineParts{i % 6, p, rest}
			}
		}
	}
	return lineParts{-1, "", l}
}

func monthName(m string) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return "Undated"
	}
	return t.Month().String()
}

func chartSVG(year int, weeks []int) (template.HTML, string) {
	if len(weeks) == 0 {
		return "", ""
	}
	max, top := 0, 0
	for i, w := range weeks {
		if w > max {
			max, top = w, i
		}
	}
	if max == 0 {
		return "", ""
	}
	const bw, gap, h = 8.0, 3.0, 110.0
	var b strings.Builder
	width := float64(len(weeks))*(bw+gap) - gap
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	note := fmt.Sprintf("Busiest: the week of %s, %d commits.", start.AddDate(0, 0, top*7).Format("2 January"), max)
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 -30 %.0f %.0f" role="img" aria-label="Commits per week. %s"><title>Commits per week</title>`, width, h+62, template.HTMLEscapeString(note))
	for i, w := range weeks {
		bh := 2.0
		if w > 0 {
			bh = 4 + (h-4)*float64(w)/float64(max)
		}
		cls := "bar"
		if i == top {
			cls = "bar top"
		} else if w == 0 {
			cls = "bar zero"
		}
		fmt.Fprintf(&b, `<rect class="%s" x="%.0f" y="%.1f" width="%.0f" height="%.1f" rx="2"><title>%d</title></rect>`, cls, float64(i)*(bw+gap), h-bh, bw, bh, w)
	}
	// the busiest bar carries its number
	fmt.Fprintf(&b, `<text class="toplabel" x="%.1f" y="-8" text-anchor="middle">%d</text>`, float64(top)*(bw+gap)+bw/2, max)
	for m := 1; m <= 12; m++ {
		day := time.Date(year, time.Month(m), 1, 0, 0, 0, 0, time.UTC).YearDay() - 1
		x := float64(day/7) * (bw + gap)
		cls := "mo"
		if m%2 == 0 {
			cls = "mo odd" // hidden on a phone, so the others can be larger
		}
		fmt.Fprintf(&b, `<text class="%s" x="%.0f" y="%.0f">%s</text>`, cls, x, h+24, time.Month(m).String()[:3])
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String()), note
}

var tmpl = template.Must(template.New("").Funcs(template.FuncMap{
	"flagged": func(c Card) bool { return len(c.Flags) > 0 },
	"mod":     func(i int) int { return i % 6 },
	"act": func(c any, token string) actData {
		if p, ok := c.(*Card); ok {
			return actData{*p, token}
		}
		return actData{c.(Card), token}
	},
	"monthName": monthName,
	"kindLabel": func(k string) string {
		return map[string]string{"month": "Worked on", "post": "Wrote", "milestone": "Milestone", "chart": "Chart"}[k]
	},
	"plural": func(n int, one, many string) string {
		if n == 1 {
			return fmt.Sprintf("%d %s", n, one)
		}
		return fmt.Sprintf("%d %s", n, many)
	},
}).Parse(pageTemplate))

const css = `
:root{--paper:#f7f3ec;--card:#fffdf9;--ink:#1f1b16;--soft:#6b6257;--line:#e6ddd0;--accent:#c2410c;--accent2:#0f766e;--held:#b91c1c;--glow:#fde7d3}
@media (prefers-color-scheme:dark){:root{--paper:#14110e;--card:#1d1915;--ink:#f3ece2;--soft:#a89c8d;--line:#332c25;--accent:#fb923c;--accent2:#5eead4;--held:#f87171;--glow:#3a2414}section.highlight{border-color:var(--soft)}}
*{box-sizing:border-box}code{font-variant-ligatures:none}html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--paper);color:var(--ink);font:16px/1.55 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
.wrap{max-width:1040px;margin:0 auto;padding:0 20px}
header.hero{padding:64px 0 28px;border-bottom:1px solid var(--line);background:radial-gradient(900px 300px at 10% 0%,var(--glow),transparent 70%)}
.year{font:700 clamp(84px,18vw,184px)/.85 "Iowan Old Style","Palatino Linotype",Palatino,Georgia,serif;letter-spacing:-.04em;margin:0;color:var(--ink)}
.year span{color:var(--accent)}
h1.title{font:500 clamp(22px,3.4vw,34px)/1.2 "Iowan Old Style",Palatino,Georgia,serif;margin:14px 0 22px}
.totals{display:flex;flex-wrap:wrap;gap:10px;margin:0;padding:0;list-style:none}
.totals li{background:var(--card);border:1px solid var(--line);border-radius:999px;padding:6px 14px;font-size:14px;color:var(--soft)}
.totals b{color:var(--ink);font-size:16px;margin-right:4px}
section.chartbox{margin:28px 0 8px;background:var(--card);border:1px solid var(--line);border-radius:18px;padding:20px 20px 10px}
section.chartbox h2{margin:0 0 4px;font:600 13px/1 system-ui;letter-spacing:.12em;text-transform:uppercase;color:var(--soft)}
section.chartbox p{margin:0 0 10px;color:var(--soft);font-size:14px}
.chart{width:100%;height:auto;display:block}.chart .bar{fill:var(--accent2);opacity:.55}.chart .top{fill:var(--accent);opacity:1}.chart .zero{opacity:.18}
.chart text{font:12px system-ui;fill:var(--soft)}.chart .toplabel{font-weight:700;fill:var(--accent)}
.dot{display:inline-block;width:10px;height:10px;border-radius:50%;margin-right:8px;vertical-align:0;background:var(--soft)}
.p0{background:#0f766e}.p1{background:#c2410c}.p2{background:#7c3aed}.p3{background:#2563eb}.p4{background:#ca8a04}.p5{background:#db2777}
.legend{display:flex;flex-wrap:wrap;gap:6px 16px;margin:16px 0 0;padding:0;list-style:none;font-size:14px;color:var(--soft)}
.jump{margin:14px 0 0}.jump ul{display:flex;flex-wrap:wrap;gap:6px 10px;margin:0;padding:0;list-style:none;font-size:13px}
.jump a{color:var(--soft);text-decoration:none;border:1px solid var(--line);border-radius:999px;padding:3px 10px}
.card ul.lines.dots{list-style:none;padding-left:0}
.sr{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0)}
.intro{max-width:640px;margin:-6px 0 22px;font:400 19px/1.55 "Iowan Old Style",Palatino,Georgia,serif;color:var(--ink)}
section.highlight{margin:28px 0 8px;padding:22px 24px;border-radius:18px;background:var(--glow);border:1px solid var(--line)}
section.highlight h2,section.next h2{margin:0 0 6px;font:600 13px/1 system-ui;letter-spacing:.12em;text-transform:uppercase;color:var(--accent)}
section.highlight p{margin:0;font:500 clamp(20px,2.6vw,26px)/1.35 "Iowan Old Style",Palatino,Georgia,serif}
section.next{padding:34px 0 0}section.next p{margin:0;font:500 22px/1.4 "Iowan Old Style",Palatino,Georgia,serif}
.words textarea{width:100%;min-height:64px;font:15px/1.5 system-ui;padding:10px;border-radius:10px;border:1px solid var(--line);background:var(--paper);color:var(--ink)}
.words .hint{margin:0 0 8px;color:var(--soft);font-size:14px}
.month{display:grid;grid-template-columns:150px 1fr;gap:24px;padding:34px 0;border-bottom:1px solid var(--line)}
.month>h2{margin:0;font:600 30px/1 "Iowan Old Style",Palatino,Georgia,serif;position:sticky;top:18px;align-self:start}
.month>h2 small{display:block;font:500 12px/1.8 system-ui;letter-spacing:.14em;text-transform:uppercase;color:var(--soft)}
.cards{display:grid;gap:14px;min-width:0}.month>*{min-width:0}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:18px 20px;box-shadow:0 1px 0 rgba(0,0,0,.02)}
.card h3{margin:0 0 8px;font:600 19px/1.3 system-ui}
.kind{display:inline-block;font:700 11px/1 system-ui;letter-spacing:.12em;text-transform:uppercase;color:var(--accent);margin-bottom:8px}
.k-post .kind{color:var(--accent2)}
.chips{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 10px;padding:0;list-style:none}
.chips li{font-size:13px;color:var(--soft);border:1px solid var(--line);border-radius:8px;padding:2px 9px}
.card ul.lines{margin:0;padding-left:18px}.card ul.lines li{margin:3px 0;overflow-wrap:anywhere}
.broke{margin-top:12px;padding-top:10px;border-top:1px dashed var(--line)}
.broke h4{margin:0 0 4px;font:700 11px/1.4 system-ui;letter-spacing:.12em;text-transform:uppercase;color:var(--soft)}
.card a{color:var(--accent2);text-underline-offset:3px;overflow-wrap:anywhere}
footer{padding:36px 0 60px;color:var(--soft);font-size:14px}
footer a{color:inherit}
.empty{padding:60px 0;color:var(--soft);font-size:18px}
/* review page */
.bar-top{position:sticky;top:0;z-index:2;background:var(--paper);border-bottom:1px solid var(--line);padding:12px 0}
.bar-top .wrap{display:flex;flex-wrap:wrap;gap:12px;align-items:center;justify-content:space-between}
.pill{font:600 12px/1 system-ui;border-radius:999px;padding:5px 10px;border:1px solid var(--line)}
.st-private{background:var(--line);color:var(--ink)}.st-approved{background:var(--accent2);color:var(--card);border-color:transparent}
.st-held{background:var(--held);color:#fff;border-color:transparent}.st-flagged{border-color:var(--accent);color:var(--accent)}
.flags{margin:10px 0 0;padding:10px 12px;border-radius:10px;background:var(--paper);font-size:13px;color:var(--soft);list-style:none}
.flags li::before{content:"⚑ ";color:var(--accent)}
.actions{display:flex;gap:8px;margin-top:14px;flex-wrap:wrap}
button{font:600 14px system-ui;border-radius:10px;padding:9px 16px;border:1px solid var(--line);background:var(--card);color:var(--ink);cursor:pointer;min-height:40px}
button.yes{background:var(--ink);color:var(--paper);border-color:var(--ink)}
button[disabled]{opacity:.45;cursor:not-allowed}
.card.is-private{border-style:dashed}.card.is-held{border-color:var(--held)}
a.pill{color:var(--ink);text-decoration:none}.readit{margin:12px 0 0;font-size:13px;color:var(--soft)}.notice{margin:16px 0 0;padding:12px 14px;border-radius:12px;background:var(--glow)}
@media (max-width:700px){.chart text{font-size:22px}.chart .odd{display:none}.wrap{padding:0 16px}header.hero{padding:40px 0 22px}.month{grid-template-columns:1fr;gap:12px;padding:26px 0}.month>h2{position:static}.card{padding:16px}.words textarea{min-height:120px}}
@media print{.month>h2{position:static}}
`

const pageTemplate = `{{define "card"}}<article class="card k-{{.Kind}}">
<span class="kind">{{kindLabel .Kind}}</span>
{{if ne .Kind "month"}}<h3>{{if .URL}}<a href="{{.URL}}" rel="noopener noreferrer">{{.Title}}</a>{{else}}{{.Title}}{{end}}</h3>{{end}}
{{if and (eq .Kind "month") (or .Stats.Commits .Stats.Projects .Stats.Fixes)}}<ul class="chips"><li>{{plural .Stats.Commits "commit" "commits"}}</li><li>{{plural .Stats.Projects "project" "projects"}}</li>{{if .Stats.Fixes}}<li>{{plural .Stats.Fixes "fix" "fixes"}}</li>{{end}}</ul>{{end}}
{{if .BodyL}}<ul class="lines{{if eq .Kind "month"}} dots{{end}}">{{range .BodyL}}{{template "line" .}}{{end}}</ul>{{end}}
{{if .BrokeL}}<div class="broke"><h4>What broke, what I learned</h4><ul class="lines dots">{{range .BrokeL}}{{template "line" .}}{{end}}</ul></div>{{end}}
</article>{{end}}
{{define "line"}}<li>{{if ge .Dot 0}}<i class="dot p{{.Dot}}" title="{{.Proj}}"></i><span class="sr">{{.Proj}}: </span>{{end}}{{.Text}}</li>{{end}}
{{define "page"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:">
<meta name="referrer" content="no-referrer">
<title>{{.Title}} · {{.Year}}</title>
<style>` + css + `</style></head><body>
<header class="hero"><div class="wrap">
<p class="year">{{.Year}}<span>.</span></p>
<h1 class="title">{{.Title}}</h1>
{{if .Intro}}<p class="intro">{{.Intro}}</p>{{end}}
<ul class="totals">{{if .Totals.Commits}}<li><b>{{.Totals.Commits}}</b>commits</li>{{end}}{{if .Milestones}}<li><b>{{.Milestones}}</b>milestones</li>{{end}}{{if .Totals.Fixes}}<li><b>{{.Totals.Fixes}}</b>fixes</li>{{end}}{{if .Posts}}<li><b>{{.Posts}}</b>posts</li>{{end}}<li><b>{{len .Groups}}</b>months</li></ul>
{{if .Projects}}<ul class="legend" aria-label="Projects">{{range $i, $p := .Projects}}<li><i class="dot p{{mod $i}}"></i>{{$p}}</li>{{end}}</ul>{{end}}
{{if .Groups}}<nav class="jump" aria-label="Jump to month"><ul>{{range .Groups}}<li><a href="#m{{.Month}}">{{.Name}}</a></li>{{end}}</ul></nav>{{end}}
</div></header>
<main class="wrap">
{{if .Highlight}}<section class="highlight"><h2>Highlight of the year</h2><p>{{.Highlight}}</p></section>{{end}}
{{if .Chart}}<section class="chartbox"><h2>Busiest weeks</h2><p>{{.ChartNote}}</p>{{.Chart}}</section>{{end}}
{{range .Groups}}<section class="month" id="m{{.Month}}"><h2><small>{{$.Year}}</small>{{.Name}}</h2><div class="cards">{{range .Cards}}{{template "card" .}}{{end}}</div></section>
{{else}}<p class="empty">No cards approved yet. Everything is still private.</p>{{end}}
{{if .Next}}<section class="next"><h2>{{.NextYear}}</h2><p>{{.Next}}</p></section>{{end}}
</main>
<footer class="wrap">Every card on this page was approved by hand; everything else stayed on my computer. Made with yearbook, built on <a href="https://github.com/dhnt/bashy" rel="noopener noreferrer">bashy</a> (open source).</footer>
</body></html>{{end}}
{{define "act"}}{{if .Flags}}<ul class="flags">{{range .Flags}}<li>{{.Field}}: {{.Note}}</li>{{end}}</ul>{{end}}
{{if ne .Status "approved"}}<p class="readit">This check cannot know your customers' names; read the card.</p>{{end}}
<form method="post" action="/card" class="actions"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="id" value="{{.ID}}"><input type="hidden" name="hash" value="{{.Hash}}">
{{if eq .Status "approved"}}<button name="status" value="private">Make private again</button>{{else}}<button class="yes" name="status" value="approved"{{if .Hold}} disabled{{end}}>{{if .Hold}}Held: cannot approve{{else}}Approve{{end}}</button>{{end}}</form>{{end}}
{{define "review"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Review · yearbook {{.Year}}</title>
<style>` + css + `</style></head><body>
<div class="bar-top"><div class="wrap"><strong>yearbook review · {{.Year}}</strong>{{if .DemoSample}} <span class="pill">sample data</span>{{end}}
<span><span class="pill st-private">{{index .Counts 0}} private</span> <span class="pill st-approved">{{index .Counts 1}} approved</span> <span class="pill st-flagged">{{index .Counts 2}} flagged</span> <span class="pill st-held">{{index .Counts 3}} held</span></span>
</div></div>
<main class="wrap">
<p class="notice">Every card starts <b>private</b>. You see each card exactly as it would be published. <b>Held</b> cards had a secret or a doubt and cannot be approved. The check knows secrets, addresses, computer names, paths and the git authors' names; it cannot know your customers, projects or colleagues unless you list them with <code>--private-words</code>. Nothing leaves this computer; <code>yearbook export</code> writes approved cards only.</p>
{{if .Notice}}<p class="notice">{{.Notice}}</p>{{end}}
<section class="month words"><h2><small>written by you</small>Your words</h2><div class="cards">{{range .Words}}
<div class="card {{if .Card}}{{if .Card.Hold}}is-held{{else if ne .Card.Status "approved"}}is-private{{end}}{{else}}is-private{{end}}">
<form method="post" action="/note"><input type="hidden" name="token" value="{{$.Token}}"><input type="hidden" name="kind" value="{{.Kind}}">
<span class="kind">{{.Title}}</span>{{with .Card}} {{if .Hold}}<span class="pill st-held">Held</span>{{else if eq .Status "approved"}}<span class="pill st-approved">Approved for public</span>{{else}}<span class="pill st-private">Private</span>{{end}}{{end}}<p class="hint">{{.Hint}} At most {{.Max}} characters. Private until you approve it.</p>
<textarea name="text" maxlength="{{.Max}}" aria-label="{{.Title}}">{{.Text}}</textarea>
<div class="actions"><button name="save" value="1">Save as private</button></div></form>
{{with .Card}}{{if .URL}}<p class="readit">Link: <a href="{{.URL}}" rel="noopener noreferrer">{{.URL}}</a></p>{{end}}{{template "act" (act . $.Token)}}{{end}}
</div>{{end}}</div></section>
{{range .Groups}}<section class="month"><h2><small>{{if eq .Month "check"}}held or flagged{{else}}{{$.Year}}{{end}}</small>{{.Name}}</h2><div class="cards">{{range .Cards}}
<div id="{{.ID}}" class="card {{if .Hold}}is-held{{else if ne .Status "approved"}}is-private{{end}}">
<p style="margin:0 0 6px">{{if .Hold}}<span class="pill st-held">Held</span>{{else if eq .Status "approved"}}<span class="pill st-approved">Approved for public</span>{{else}}<span class="pill st-private">Private</span>{{end}}
{{if flagged .}}{{if not .Hold}} <span class="pill st-flagged">Flagged</span>{{end}}{{end}} <span class="pill">{{monthName .Month}}</span></p>
{{if eq .Kind "chart"}}<article class="card k-chart"><span class="kind">Chart</span><h3>{{.Title}}</h3><p>Commits per week, counts only.</p></article>{{else}}{{template "card" .}}{{end}}
{{template "act" (act . $.Token)}}
</div>{{end}}</div></section>{{end}}
</main><footer class="wrap">Local review page on 127.0.0.1. Close it with Ctrl-C in the terminal.</footer></body></html>{{end}}`
