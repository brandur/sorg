package templatefuncs

import (
	"cmp"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"
)

// workHistoryEntry is one row of the work history chart on the about page.
type workHistoryEntry struct {
	Name string
	URL  string // optional; links the name

	// Detail is an optional line under the name, like a degree, kept short to
	// fit the label column. DetailLong is its unabbreviated form for the popup.
	Detail     string
	DetailLong string

	// Start and End are months formatted as "2006-01". An empty End means the
	// role is ongoing: its bar runs to the build date and ends in an arrow.
	Start string
	End   string

	// Acquired ends the bar in a "wall" to show the company was acquired.
	Acquired bool

	// Color is the bar's color, picked to match the company's branding.
	// DarkColor optionally overrides it in dark mode, for colors that are too
	// dark to see against a dark background.
	Color     string
	DarkColor string
}

// workHistory is the data behind WorkHistoryChart, in chronological order.
var workHistory = []workHistoryEntry{
	{Name: "University of Calgary", URL: "https://www.ucalgary.ca/", Detail: "B.Sc. Computer Engineering", DetailLong: "Bachelor of Science, Computer Engineering", Start: "2002-09", End: "2007-04", Color: "#d6001c"},
	{Name: "Research in Motion", Start: "2005-05", End: "2006-08", Color: "#1c1c1c", DarkColor: "#d4d4d4"},
	{Name: "Mentor Engineering", Start: "2007-09", End: "2011-03", Color: "#64748b", DarkColor: "#94a3b8"},
	{Name: "iStockphoto", Start: "2011-03", End: "2011-11", Color: "#018670"},
	{Name: "Heroku", URL: "https://www.heroku.com/", Start: "2011-12", End: "2015-09", Color: "#5a1ba9", DarkColor: "#8b5cf6"},
	{Name: "Stripe", URL: "https://stripe.com/", Start: "2015-09", End: "2021-04", Color: "#635bff"},
	{Name: "Crunchy Data", URL: "https://www.crunchydata.com/", Start: "2021-04", End: "2025-06", Acquired: true, Color: "#0f64f8"},
	{Name: "Snowflake", URL: "https://www.snowflake.com/", Start: "2025-06", End: "2025-12", Color: "#29b5e8"},
	{Name: "Stainless", URL: "https://www.stainless.com/", Start: "2025-12", End: "2026-05", Acquired: true, Color: "#141413", DarkColor: "#e7e5e4"},
	{Name: "River (co-founder)", URL: "https://riverqueue.com/", Start: "2026-06", Color: "#c0dcf8"},
	{Name: "Turbopuffer", URL: "https://turbopuffer.com/", Start: "2026-12", Color: "#eb6834"},
}

// workHistoryChart renders the work history timeline on the about page,
// computed against the build time so ongoing roles grow as time passes. It's
// called from content/markdown/about.md as {{WorkHistoryChart}}.
func workHistoryChart() template.HTML {
	return renderWorkHistoryChart(workHistory, time.Now())
}

// Chart markup. Its classes are only found here, so this file is in
// tailwind.config.js's content paths. The output can't contain a blank line,
// which would end Markdown's raw HTML block.
var workHistoryTemplate = template.Must(template.New("work_history").Parse(strings.TrimSpace(`
<div class="not-prose my-10 font-sans [--label:8.5rem] sm:[--label:12rem]">
    <div class="relative">
        <div class="pointer-events-none absolute inset-y-0 left-[var(--label)] right-0" aria-hidden="true">
            {{- range .Ticks}}
            <div class="absolute inset-y-0 border-l border-dashed border-slate-200 dark:border-slate-700/70" style="left: {{.Left}}%"></div>
            {{- end}}
        </div>
        <ol class="relative">
            {{- range .Rows}}
            <li class="grid grid-cols-[var(--label)_1fr] items-center py-1.5">
                <div class="pr-3 leading-tight"><div class="text-[13px] font-medium text-slate-900 dark:text-slate-100">
                    {{- if .URL}}<a href="{{.URL}}" class="hover:underline">{{.Name}}</a>{{else}}{{.Name}}{{end}}
                    {{- if .Acquired}} <span class="ml-1 inline-flex items-center gap-1 align-middle text-[9px] font-semibold uppercase tracking-[0.12em] text-slate-500 dark:text-slate-400"><span class="inline-block h-2.5 w-[3px] bg-slate-900 dark:bg-slate-100"></span>acquired</span>{{end -}}
                </div>
                    {{- if .Detail}}<div class="text-[11px] text-slate-600 dark:text-slate-300">{{.Detail}}</div>{{end -}}
                <div class="text-[11px] tabular-nums text-slate-500 dark:text-slate-400">{{.Dates}}</div></div>
                <div class="relative h-5" style="{{.Colors}}">
                    <div tabindex="0" aria-label="{{.Name}}, {{with .DetailLong}}{{.}}, {{end}}{{.Dates}}, {{.Duration}}" class="group absolute inset-y-0 cursor-default outline-hidden before:absolute before:-inset-x-1.5 before:inset-y-0 before:content-[''] hover:z-30 focus:z-30" style="left: {{.Left}}%; width: max(3px, {{.Width}}%)">
                        <div class="absolute inset-x-0 top-1/2 h-3 -translate-y-1/2 {{if .Square}}rounded-l-xs{{else}}rounded-xs{{end}} bg-[var(--c)] transition-[filter] group-hover:brightness-110 group-focus:brightness-110 dark:bg-[var(--cd,var(--c))]"></div>
                        {{- if .Acquired}}
                        <div class="absolute left-full top-0 h-5 w-[3px] bg-slate-900 dark:bg-slate-100"></div>
                        {{- else if .Ongoing}}
                        <div class="absolute left-full top-1/2 h-3 w-2 -translate-y-1/2 bg-[var(--c)] [clip-path:polygon(0_0,100%_50%,0_100%)] dark:bg-[var(--cd,var(--c))]"></div>
                        {{- end}}
                        <div role="tooltip" class="pointer-events-none invisible absolute bottom-full mb-2 {{if .TooltipRight}}right-0{{else}}left-0{{end}} w-max max-w-[13rem] rounded-md sm:max-w-none bg-slate-900 px-3 py-2 text-left leading-snug text-white opacity-0 shadow-lg transition-opacity duration-150 group-hover:visible group-hover:opacity-100 group-focus:visible group-focus:opacity-100 dark:bg-slate-100 dark:text-slate-900">
                            <div class="flex items-center gap-1.5 text-[13px] font-semibold"><span class="inline-block size-2.5 rounded-xs bg-[var(--c)] dark:bg-[var(--cd,var(--c))]"></span>{{.Name}}{{if .Acquired}} <span class="whitespace-nowrap text-[9px] font-semibold uppercase tracking-[0.12em] opacity-60">acquired</span>{{end}}</div>
                            {{- with .DetailLong}}
                            <div class="mt-0.5 text-[11px] font-medium">{{.}}</div>
                            {{- end}}
                            <div class="mt-0.5 text-[11px] tabular-nums opacity-80">{{.Dates}}</div>
                            <div class="text-[11px] tabular-nums opacity-80">{{.Duration}}</div>
                        </div>
                    </div>
                </div>
            </li>
            {{- end}}
        </ol>
        <div class="grid grid-cols-[var(--label)_1fr]" aria-hidden="true">
            <div></div>
            <div class="relative h-5 border-t border-slate-300 dark:border-slate-600">
                {{- range .Ticks}}
                <span class="absolute top-1 -translate-x-1/2 text-[11px] tabular-nums text-slate-500 dark:text-slate-400" style="left: {{.Left}}%">{{.Year}}</span>
                {{- end}}
            </div>
        </div>
    </div>
</div>
`)))

type workHistoryRow struct {
	Name, URL, Dates  string
	Detail            string
	DetailLong        string
	Duration          string
	Colors            template.CSS
	Left, Width       string
	Right             string
	Acquired, Ongoing bool
	Square            bool // squared-off right end, under a wall or arrow
	TooltipRight      bool // anchor the popup to the bar's right so it stays on the page
}

type workHistoryTick struct {
	Left string
	Year int
}

// renderWorkHistoryChart lays entries out on an axis from January of the
// first entry's start year to January of the year after now. Ongoing bars end
// at now.
func renderWorkHistoryChart(entries []workHistoryEntry, now time.Time) template.HTML {
	parse := func(s string) time.Time {
		t, err := time.Parse("2006-01", s)
		if err != nil {
			panic(fmt.Sprintf("work history: bad month %q: %v", s, err))
		}
		return t
	}

	// Fractional years, so "2005-05" is 2005 + 4/12. Now includes its day.
	yearOf := func(t time.Time) float64 {
		daysInMonth := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		return float64(t.Year()) + (float64(t.Month()-1)+float64(t.Day()-1)/float64(daysInMonth))/12
	}

	minYear := parse(entries[0].Start).Year()
	maxYear := now.Year() + 1
	pct := func(y float64) float64 {
		return (y - float64(minYear)) / float64(maxYear-minYear) * 100
	}
	format := func(f float64) string {
		return strconv.FormatFloat(f, 'f', 2, 64)
	}

	data := struct {
		Rows  []workHistoryRow
		Ticks []workHistoryTick
	}{}

	for _, e := range entries {
		start := parse(e.Start)
		end, endLabel := now, "Present"
		if e.End != "" {
			end, endLabel = parse(e.End), parse(e.End).Format("Jan 2006")
		}

		left, right := pct(yearOf(start)), pct(yearOf(end))
		colors := "--c: " + e.Color + ";"
		if e.DarkColor != "" {
			colors += " --cd: " + e.DarkColor + ";"
		}

		data.Rows = append(data.Rows, workHistoryRow{
			Name:     e.Name,
			Detail:   e.Detail,
			URL:      e.URL,
			Dates:    start.Format("Jan 2006") + " – " + endLabel,
			Colors:   template.CSS(colors),
			Left:     format(left),
			Width:    format(right - left),
			Right:    format(right),
			Acquired: e.Acquired,
			Ongoing:  e.End == "",
			Square:   e.Acquired || e.End == "",

			DetailLong:   cmp.Or(e.DetailLong, e.Detail),
			Duration:     formatWorkDuration(start, end),
			TooltipRight: (left+right)/2 > 50,
		})
	}

	for year := minYear + 1; year < maxYear; year++ {
		if year%5 == 0 {
			data.Ticks = append(data.Ticks, workHistoryTick{Left: format(pct(float64(year))), Year: year})
		}
	}

	var b strings.Builder
	if err := workHistoryTemplate.Execute(&b, data); err != nil {
		panic(fmt.Sprintf("work history: %v", err))
	}
	return template.HTML(b.String())
}

// formatWorkDuration formats the time between two months like "4 years, 7
// months", counting whole months.
func formatWorkDuration(start, end time.Time) string {
	months := (end.Year()-start.Year())*12 + int(end.Month()-start.Month())
	if end.Day() < start.Day() {
		months-- // a partial month, for ongoing roles that end today
	}
	if months < 1 {
		return "Less than a month"
	}

	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return strconv.Itoa(n) + " " + unit + "s"
	}

	years, months := months/12, months%12
	switch {
	case years == 0:
		return plural(months, "month")
	case months == 0:
		return plural(years, "year")
	default:
		return plural(years, "year") + ", " + plural(months, "month")
	}
}
