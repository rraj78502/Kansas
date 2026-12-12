// Package ielts holds the IELTS practice content format, its validation, and
// scoring: answer checking and band conversion. It has no database or HTTP code.
package ielts

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Skills and how many parts each has.
var Skills = map[string]int{"listening": 4, "reading": 3, "writing": 2, "speaking": 3}

// SkillOrder is the order skills appear in a test.
var SkillOrder = []string{"listening", "reading", "writing", "speaking"}

// Section is one part of a test: a listening part, a reading passage, a
// writing task or a speaking part. Fields not used by a skill stay empty.
type Section struct {
	Title string `json:"title"`
	Intro string `json:"intro"` // e.g. "You should spend about 20 minutes on Questions 1–13…"

	// Reading
	Paragraphs []Paragraph `json:"paragraphs,omitempty"`
	// Listening
	Script    []ScriptLine `json:"script,omitempty"`
	AudioFile string       `json:"audioFile,omitempty"` // admin file store id

	// Reading and listening questions
	Groups  []Group             `json:"groups,omitempty"`
	Answers map[string][]string `json:"answers,omitempty"` // question number → accepted answers
	Guide   map[string]GuideRef `json:"guide,omitempty"`   // question number → where the answer is
	Vocab   []VocabItem         `json:"vocab,omitempty"`

	Writing  *WritingTask  `json:"writing,omitempty"`
	Speaking *SpeakingPart `json:"speaking,omitempty"`
}

type Paragraph struct {
	Label string `json:"label"` // "A", "B"… or empty
	Text  string `json:"text"`
}

type ScriptLine struct {
	Speaker string   `json:"speaker"` // e.g. "WOMAN"; empty for narration
	Text    string   `json:"text"`
	Start   *float64 `json:"start,omitempty"` // seconds into the audio, for highlighting
}

// GuideRef points at the words in a reading paragraph (or listening script
// line) that contain an answer. Quote must appear in that paragraph or line.
type GuideRef struct {
	Para  int    `json:"para"`
	Quote string `json:"quote"`
}

type VocabItem struct {
	Word       string `json:"word"`
	Definition string `json:"definition"`
}

// Question group types.
const (
	GroupGap   = "gap"   // completion: notes, table, summary, sentence, flow chart, form, short answer, labelling
	GroupTFNG  = "tfng"  // TRUE / FALSE / NOT GIVEN
	GroupYNNG  = "ynng"  // YES / NO / NOT GIVEN
	GroupMCQ   = "mcq"   // one letter per question, each with its own options
	GroupMulti = "multi" // choose N letters from one list; each correct letter scores one question
	GroupMatch = "match" // match each item to a letter from one list (headings, features, endings…)
)

// Group is a run of questions sharing instructions.
type Group struct {
	Type         string   `json:"type"`
	From         int      `json:"from"`
	To           int      `json:"to"`
	Instructions string   `json:"instructions"`
	Title        string   `json:"title,omitempty"`
	Template     string   `json:"template,omitempty"`  // gap: text with [[n]] blanks
	ImageFile    string   `json:"imageFile,omitempty"` // a map, plan or diagram to label
	Plan         *Plan    `json:"plan,omitempty"`      // or a simple map drawn by the site
	Items        []Item   `json:"items,omitempty"`
	Options      []Option `json:"options,omitempty"` // match and multi
	OptionsTitle string   `json:"optionsTitle,omitempty"`
	Prompt       string   `json:"prompt,omitempty"` // multi: the question itself
}

type Item struct {
	N       int      `json:"n"`
	Text    string   `json:"text"`
	Options []Option `json:"options,omitempty"` // mcq
}

type Option struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type WritingTask struct {
	Prompt       string   `json:"prompt"`       // the task in the box
	Instructions string   `json:"instructions"` // e.g. "Summarise the information… Write at least 150 words."
	MinWords     int      `json:"minWords"`
	Minutes      int      `json:"minutes"`
	ImageFile    string   `json:"imageFile,omitempty"`
	Chart        *Chart   `json:"chart,omitempty"`
	Process      *Process `json:"process,omitempty"` // a process diagram drawn by the site
	SampleTitle  string   `json:"sampleTitle,omitempty"`
	Sample       []string `json:"sample,omitempty"` // model answer paragraphs
	SampleBand   float64  `json:"sampleBand,omitempty"`
}

// Chart is a simple Task 1 visual drawn by the website.
type Chart struct {
	Type       string        `json:"type"` // line | bar | pie | table
	Title      string        `json:"title"`
	Unit       string        `json:"unit,omitempty"` // e.g. "%", "millions"
	XLabel     string        `json:"xLabel,omitempty"`
	Categories []string      `json:"categories"`
	Series     []ChartSeries `json:"series"`
}

// Plan is a simple map or floor plan drawn on a grid, for labelling tasks.
// Places with a letter are the ones students match to; the rest are landmarks.
type Plan struct {
	Width  int         `json:"width"`  // grid units
	Height int         `json:"height"` // grid units
	Places []PlanPlace `json:"places"`
	Paths  []PlanPath  `json:"paths,omitempty"` // roads and footpaths
	North  bool        `json:"north,omitempty"` // show a north arrow
}

type PlanPlace struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Label  string  `json:"label,omitempty"`
	Letter string  `json:"letter,omitempty"`
	Kind   string  `json:"kind,omitempty"` // building (default) | green | water | entrance
}

type PlanPath struct {
	Points [][2]float64 `json:"points"`
	Label  string       `json:"label,omitempty"`
	Kind   string       `json:"kind,omitempty"` // road (default) | footpath
}

// Process is a process or life-cycle diagram: stages joined by arrows.
type Process struct {
	Title  string         `json:"title"`
	Stages []ProcessStage `json:"stages"`
	Cycle  bool           `json:"cycle,omitempty"` // the last stage leads back to the first
}

type ProcessStage struct {
	Label string `json:"label"`
	Note  string `json:"note,omitempty"`
}

type ChartSeries struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

type SpeakingPart struct {
	Instructions string          `json:"instructions"`
	Topics       []SpeakingTopic `json:"topics,omitempty"` // parts 1 and 3
	Cue          *CueCard        `json:"cue,omitempty"`    // part 2
}

type SpeakingTopic struct {
	Title     string   `json:"title"`
	Example   bool     `json:"example,omitempty"`
	Questions []string `json:"questions"`
}

type CueCard struct {
	Topic    string   `json:"topic"`  // "Describe a time when…"
	Points   []string `json:"points"` // "You should say:" bullets
	FollowUp string   `json:"followUp"`
}

var (
	blankRe  = regexp.MustCompile(`\[\[(\d{1,2})\]\]`)
	fileIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
	keyRe    = regexp.MustCompile(`^[A-Za-z]{1,4}$`) // A–Z, or roman numerals i–xii
)

// Blanks returns the question numbers written as [[n]] in a gap template.
func Blanks(template string) []int {
	var out []int
	for _, m := range blankRe.FindAllStringSubmatch(template, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

// Numbers lists the question numbers a section asks, in order.
func (s *Section) Numbers() []int {
	var out []int
	for _, g := range s.Groups {
		for n := g.From; n <= g.To && g.To-g.From < 40; n++ {
			out = append(out, n)
		}
	}
	return out
}

// GroupOf returns the group asking question n.
func (s *Section) GroupOf(n int) *Group {
	for i := range s.Groups {
		if n >= s.Groups[i].From && n <= s.Groups[i].To {
			return &s.Groups[i]
		}
	}
	return nil
}

// Validate checks a section for the given skill and part, and returns
// problems keyed by where they are (e.g. "groups.1.template").
func (s *Section) Validate(skill string, part int) map[string]string {
	errs := map[string]string{}
	add := func(k, format string, a ...any) {
		if _, ok := errs[k]; !ok {
			errs[k] = fmt.Sprintf(format, a...)
		}
	}
	long := func(k, v string, max int) {
		if utf8.RuneCountInString(v) > max {
			add(k, "Too long: keep it under %d characters.", max)
		}
	}
	if n, ok := Skills[skill]; !ok || part < 1 || part > n {
		add("part", "Unknown skill or part.")
		return errs
	}
	long("title", s.Title, 200)
	long("intro", s.Intro, 1000)
	if s.AudioFile != "" && !fileIDRe.MatchString(s.AudioFile) {
		add("audioFile", "Use a file id from Files.")
	}

	switch skill {
	case "reading":
		if len(s.Paragraphs) == 0 {
			add("paragraphs", "Add the passage paragraphs.")
		}
		if len(s.Paragraphs) > 40 {
			add("paragraphs", "At most 40 paragraphs.")
		}
		for i, p := range s.Paragraphs {
			if strings.TrimSpace(p.Text) == "" {
				add(fmt.Sprintf("paragraphs.%d.text", i), "Paragraph is empty.")
			}
			long(fmt.Sprintf("paragraphs.%d.text", i), p.Text, 5000)
			long(fmt.Sprintf("paragraphs.%d.label", i), p.Label, 4)
		}
	case "listening":
		if len(s.Script) == 0 {
			add("script", "Add the audioscript.")
		}
		if len(s.Script) > 400 {
			add("script", "At most 400 script lines.")
		}
		for i, l := range s.Script {
			if strings.TrimSpace(l.Text) == "" {
				add(fmt.Sprintf("script.%d.text", i), "Line is empty.")
			}
			long(fmt.Sprintf("script.%d.text", i), l.Text, 3000)
			long(fmt.Sprintf("script.%d.speaker", i), l.Speaker, 40)
		}
	case "writing":
		s.validateWriting(add, long)
		return errs
	case "speaking":
		s.validateSpeaking(part, add, long)
		return errs
	}
	s.validateQuestions(skill, add, long)
	return errs
}

func (s *Section) validateQuestions(skill string, add func(string, string, ...any), long func(string, string, int)) {
	if len(s.Groups) == 0 {
		add("groups", "Add at least one question group.")
		return
	}
	seen := map[int]bool{}
	for gi, g := range s.Groups {
		k := func(f string) string { return fmt.Sprintf("groups.%d.%s", gi, f) }
		if g.From < 1 || g.To > 40 || g.From > g.To {
			add(k("from"), "Question numbers must run from 1 to 40, with from ≤ to.")
			continue
		}
		for n := g.From; n <= g.To; n++ {
			if seen[n] {
				add(k("from"), "Question %d is asked twice.", n)
			}
			seen[n] = true
			if len(s.Answers[strconv.Itoa(n)]) == 0 {
				add(fmt.Sprintf("answers.%d", n), "Question %d has no answer.", n)
			}
		}
		long(k("instructions"), g.Instructions, 1000)
		long(k("title"), g.Title, 200)
		if g.ImageFile != "" && !fileIDRe.MatchString(g.ImageFile) {
			add(k("imageFile"), "Use a file id from Files.")
		}
		if g.Plan != nil {
			validatePlan(g.Plan, g.Options, func(f, msg string, a ...any) { add(k("plan")+f, msg, a...) }, long)
		}
		wantItems := func() {
			got := map[int]bool{}
			for ii, it := range g.Items {
				if it.N < g.From || it.N > g.To || got[it.N] {
					add(fmt.Sprintf("groups.%d.items.%d.n", gi, ii), "Item number %d is outside %d–%d or repeated.", it.N, g.From, g.To)
				}
				got[it.N] = true
				long(fmt.Sprintf("groups.%d.items.%d.text", gi, ii), it.Text, 1000)
			}
			if len(got) != g.To-g.From+1 {
				add(k("items"), "Add one item for each question %d–%d.", g.From, g.To)
			}
		}
		checkOptions := func(key string, opts []Option) map[string]bool {
			keys := map[string]bool{}
			if len(opts) < 2 || len(opts) > 26 {
				add(key, "Give between 2 and 26 options.")
			}
			for _, o := range opts {
				if !keyRe.MatchString(o.Key) || keys[strings.ToUpper(o.Key)] {
					add(key, "Option keys must be unique letters or roman numerals.")
				}
				keys[strings.ToUpper(o.Key)] = true
				long(key, o.Text, 500)
			}
			return keys
		}
		answerIn := func(keys map[string]bool) {
			for n := g.From; n <= g.To; n++ {
				for _, a := range s.Answers[strconv.Itoa(n)] {
					if !keys[strings.ToUpper(a)] {
						add(fmt.Sprintf("answers.%d", n), "Answer %q for question %d isn't one of the options.", a, n)
					}
				}
			}
		}
		switch g.Type {
		case GroupGap:
			long(k("template"), g.Template, 8000)
			blanks := map[int]int{}
			for _, n := range Blanks(g.Template) {
				blanks[n]++
			}
			for n := g.From; n <= g.To; n++ {
				if blanks[n] != 1 {
					add(k("template"), "Write [[%d]] exactly once in the template.", n)
				}
			}
			for n := range blanks {
				if n < g.From || n > g.To {
					add(k("template"), "Blank [[%d]] is outside questions %d–%d.", n, g.From, g.To)
				}
			}
		case GroupTFNG, GroupYNNG:
			wantItems()
			ok := map[string]bool{"NOT GIVEN": true, "TRUE": g.Type == GroupTFNG, "FALSE": g.Type == GroupTFNG, "YES": g.Type == GroupYNNG, "NO": g.Type == GroupYNNG}
			for n := g.From; n <= g.To; n++ {
				for _, a := range s.Answers[strconv.Itoa(n)] {
					if !ok[strings.ToUpper(a)] {
						add(fmt.Sprintf("answers.%d", n), "Question %d must be answered with %s.", n, map[bool]string{true: "TRUE, FALSE or NOT GIVEN", false: "YES, NO or NOT GIVEN"}[g.Type == GroupTFNG])
					}
				}
			}
		case GroupMCQ:
			wantItems()
			for ii, it := range g.Items {
				keys := checkOptions(fmt.Sprintf("groups.%d.items.%d.options", gi, ii), it.Options)
				for _, a := range s.Answers[strconv.Itoa(it.N)] {
					if !keys[strings.ToUpper(a)] {
						add(fmt.Sprintf("answers.%d", it.N), "Answer %q for question %d isn't one of its options.", a, it.N)
					}
				}
			}
		case GroupMatch:
			wantItems()
			answerIn(checkOptions(k("options"), g.Options))
			long(k("optionsTitle"), g.OptionsTitle, 200)
		case GroupMulti:
			keys := checkOptions(k("options"), g.Options)
			answerIn(keys)
			if strings.TrimSpace(g.Prompt) == "" {
				add(k("prompt"), "Write the question.")
			}
			long(k("prompt"), g.Prompt, 1000)
			set := map[string]bool{}
			for n := g.From; n <= g.To; n++ {
				for _, a := range s.Answers[strconv.Itoa(n)] {
					set[strings.ToUpper(a)] = true
				}
			}
			if len(set) != g.To-g.From+1 {
				add(k("from"), "Give %d different correct letters, one per question.", g.To-g.From+1)
			}
		default:
			add(k("type"), "Unknown question type %q.", g.Type)
		}
	}
	for key := range s.Answers {
		n, err := strconv.Atoi(key)
		if err != nil || !seen[n] {
			add("answers", "There's an answer for question %s, which isn't asked.", key)
		}
		for _, a := range s.Answers[key] {
			if strings.TrimSpace(a) == "" || utf8.RuneCountInString(a) > 100 {
				add(fmt.Sprintf("answers.%s", key), "Answers must be 1–100 characters.")
			}
		}
	}
	for key, g := range s.Guide {
		n, err := strconv.Atoi(key)
		if err != nil || !seen[n] {
			add("guide", "Guide entry %s isn't a question in this section.", key)
			continue
		}
		text := ""
		switch {
		case skill == "reading" && g.Para >= 0 && g.Para < len(s.Paragraphs):
			text = s.Paragraphs[g.Para].Text
		case skill == "listening" && g.Para >= 0 && g.Para < len(s.Script):
			text = s.Script[g.Para].Text
		default:
			add(fmt.Sprintf("guide.%s", key), "Guide for question %s points at a paragraph that doesn't exist.", key)
			continue
		}
		if g.Quote == "" || !strings.Contains(text, g.Quote) {
			add(fmt.Sprintf("guide.%s", key), "Guide quote for question %s must be copied exactly from paragraph %d.", key, g.Para+1)
		}
	}
	if len(s.Vocab) > 60 {
		add("vocab", "At most 60 vocabulary words.")
	}
	for i, v := range s.Vocab {
		if strings.TrimSpace(v.Word) == "" || strings.TrimSpace(v.Definition) == "" {
			add(fmt.Sprintf("vocab.%d", i), "Give a word and a definition.")
		}
		long(fmt.Sprintf("vocab.%d", i), v.Definition, 500)
	}
}

func (s *Section) validateWriting(add func(string, string, ...any), long func(string, string, int)) {
	w := s.Writing
	if w == nil {
		add("writing", "Add the writing task.")
		return
	}
	if strings.TrimSpace(w.Prompt) == "" {
		add("writing.prompt", "Write the task.")
	}
	long("writing.prompt", w.Prompt, 3000)
	long("writing.instructions", w.Instructions, 1000)
	if w.MinWords < 50 || w.MinWords > 500 {
		add("writing.minWords", "Minimum words should be 50–500 (usually 150 or 250).")
	}
	if w.Minutes < 5 || w.Minutes > 60 {
		add("writing.minutes", "Minutes should be 5–60.")
	}
	if w.ImageFile != "" && !fileIDRe.MatchString(w.ImageFile) {
		add("writing.imageFile", "Use a file id from Files.")
	}
	if pr := w.Process; pr != nil {
		if len(pr.Stages) < 3 || len(pr.Stages) > 12 {
			add("writing.process.stages", "Give 3–12 stages.")
		}
		long("writing.process.title", pr.Title, 200)
		for i, st := range pr.Stages {
			if strings.TrimSpace(st.Label) == "" {
				add(fmt.Sprintf("writing.process.stages.%d", i), "Stage %d needs a label.", i+1)
			}
			long(fmt.Sprintf("writing.process.stages.%d", i), st.Label, 60)
			long(fmt.Sprintf("writing.process.stages.%d.note", i), st.Note, 120)
		}
		if w.Chart != nil {
			add("writing.process", "Use a chart or a process diagram, not both.")
		}
	}
	if c := w.Chart; c != nil {
		switch c.Type {
		case "line", "bar", "pie", "table":
		default:
			add("writing.chart.type", "Chart type must be line, bar, pie or table.")
		}
		if len(c.Categories) == 0 || len(c.Categories) > 24 {
			add("writing.chart.categories", "Give 1–24 categories.")
		}
		if len(c.Series) == 0 || len(c.Series) > 8 {
			add("writing.chart.series", "Give 1–8 series.")
		}
		if c.Type == "pie" && len(c.Series) != 1 {
			add("writing.chart.series", "A pie chart has one series.")
		}
		for i, sr := range c.Series {
			if len(sr.Values) != len(c.Categories) {
				add(fmt.Sprintf("writing.chart.series.%d", i), "Series %q needs one value per category.", sr.Name)
			}
		}
	}
	if len(w.Sample) > 20 {
		add("writing.sample", "At most 20 paragraphs.")
	}
	for i, p := range w.Sample {
		long(fmt.Sprintf("writing.sample.%d", i), p, 3000)
	}
}

func (s *Section) validateSpeaking(part int, add func(string, string, ...any), long func(string, string, int)) {
	sp := s.Speaking
	if sp == nil {
		add("speaking", "Add the speaking questions.")
		return
	}
	long("speaking.instructions", sp.Instructions, 1000)
	if part == 2 {
		if sp.Cue == nil || strings.TrimSpace(sp.Cue.Topic) == "" || len(sp.Cue.Points) == 0 {
			add("speaking.cue", "Part 2 needs a cue card with a topic and points.")
		}
		return
	}
	if len(sp.Topics) == 0 {
		add("speaking.topics", "Add at least one topic.")
	}
	total := 0
	for i, t := range sp.Topics {
		if strings.TrimSpace(t.Title) == "" || len(t.Questions) == 0 {
			add(fmt.Sprintf("speaking.topics.%d", i), "Each topic needs a title and questions.")
		}
		total += len(t.Questions)
		for _, q := range t.Questions {
			long(fmt.Sprintf("speaking.topics.%d", i), q, 500)
		}
	}
	if total > 20 {
		add("speaking.topics", "At most 20 questions in a part.")
	}
}

// Public returns a copy without answers, safe to send before marking.
func (s Section) Public() Section {
	s.Answers = nil
	return s
}

// SortedKeys returns map keys in numeric order.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, _ := strconv.Atoi(keys[i])
		b, _ := strconv.Atoi(keys[j])
		return a < b
	})
	return keys
}

var planKinds = map[string]bool{"": true, "building": true, "green": true, "water": true, "entrance": true}

func validatePlan(p *Plan, opts []Option, add func(string, string, ...any), long func(string, string, int)) {
	if p.Width < 4 || p.Width > 30 || p.Height < 4 || p.Height > 30 {
		add(".width", "The plan should be 4–30 units wide and high.")
		return
	}
	if len(p.Places) == 0 || len(p.Places) > 40 {
		add(".places", "Give 1–40 places.")
	}
	letters := map[string]bool{}
	for i, pl := range p.Places {
		key := fmt.Sprintf(".places.%d", i)
		if pl.W <= 0 || pl.H <= 0 || pl.X < 0 || pl.Y < 0 || pl.X+pl.W > float64(p.Width) || pl.Y+pl.H > float64(p.Height) {
			add(key, "Place %d must fit inside the plan.", i+1)
		}
		if !planKinds[pl.Kind] {
			add(key+".kind", "Kind must be building, green, water or entrance.")
		}
		if pl.Letter != "" {
			if !keyRe.MatchString(pl.Letter) || letters[strings.ToUpper(pl.Letter)] {
				add(key+".letter", "Letters must be unique.")
			}
			letters[strings.ToUpper(pl.Letter)] = true
		}
		if pl.Letter == "" && strings.TrimSpace(pl.Label) == "" {
			add(key, "Place %d needs a label or a letter.", i+1)
		}
		long(key+".label", pl.Label, 40)
	}
	for i, pa := range p.Paths {
		if len(pa.Points) < 2 {
			add(fmt.Sprintf(".paths.%d", i), "A path needs at least two points.")
		}
		if pa.Kind != "" && pa.Kind != "road" && pa.Kind != "footpath" {
			add(fmt.Sprintf(".paths.%d.kind", i), "Kind must be road or footpath.")
		}
		long(fmt.Sprintf(".paths.%d.label", i), pa.Label, 40)
	}
	for _, o := range opts {
		if !letters[strings.ToUpper(o.Key)] {
			add(".places", "Option %s isn't marked on the plan.", o.Key)
		}
	}
}
