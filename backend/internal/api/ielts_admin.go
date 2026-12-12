package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/ai"
	"github.com/rraj78502/Kansas/backend/internal/ielts"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

func (s *Server) ieltsAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/ielts", s.need("ielts.manage", s.adminIELTSLibrary))
	mux.HandleFunc("POST /api/admin/ielts/books", s.need("ielts.manage", s.adminIELTSSaveBook))
	mux.HandleFunc("PUT /api/admin/ielts/books/{id}", s.need("ielts.manage", s.adminIELTSSaveBook))
	mux.HandleFunc("DELETE /api/admin/ielts/books/{id}", s.need("ielts.manage", s.adminIELTSDeleteBook))
	mux.HandleFunc("POST /api/admin/ielts/tests", s.need("ielts.manage", s.adminIELTSSaveTest))
	mux.HandleFunc("PUT /api/admin/ielts/tests/{id}", s.need("ielts.manage", s.adminIELTSSaveTest))
	mux.HandleFunc("DELETE /api/admin/ielts/tests/{id}", s.need("ielts.manage", s.adminIELTSDeleteTest))
	mux.HandleFunc("GET /api/admin/ielts/tests/{id}", s.need("ielts.manage", s.adminIELTSTest))
	mux.HandleFunc("PUT /api/admin/ielts/tests/{id}/sections/{skill}/{part}", s.need("ielts.manage", s.adminIELTSSaveSection))
	mux.HandleFunc("POST /api/admin/ielts/tests/{id}/import", s.need("ielts.manage", s.adminIELTSImport))
	mux.HandleFunc("DELETE /api/admin/ielts/sections/{id}", s.need("ielts.manage", s.adminIELTSDeleteSection))
	mux.HandleFunc("GET /api/admin/ielts/media/{file}", s.need("ielts.manage", s.adminIELTSMedia))
	mux.HandleFunc("POST /api/admin/ielts/draft", s.need("ielts.manage", s.adminIELTSStartDraft))
	mux.HandleFunc("GET /api/admin/ielts/draft/{id}", s.need("ielts.manage", s.adminIELTSDraft))
}

func (s *Server) adminIELTSLibrary(w http.ResponseWriter, r *http.Request) {
	books, err := s.store.ListIELTSLibrary(r.Context(), false)
	if err != nil {
		s.serverError(w, "ielts library", err)
		return
	}
	if books == nil {
		books = []store.IELTSBook{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"books": books, "aiAvailable": s.cfg.AI.Configured()})
}

func (s *Server) adminIELTSSaveBook(w http.ResponseWriter, r *http.Request) {
	var b store.IELTSBook
	if !decodeJSON(w, r, &b) {
		return
	}
	b.ID = 0
	if r.Method == http.MethodPut {
		id, ok := idParam(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		b.ID = id
	}
	fields := map[string]string{}
	if b.Kind != "academic" && b.Kind != "general" {
		fields["kind"] = "Choose Academic or General Training."
	}
	if b.Number < 1 || b.Number > 999 {
		fields["number"] = "Use a number from 1 to 999."
	}
	if b.Title = clip(b.Title, 120); b.Title == "" {
		fields["title"] = "Give the book a title."
	}
	if b.Year != nil && (*b.Year < 2000 || *b.Year > 2100) {
		fields["year"] = "Enter a year like 2026."
	}
	if len(fields) > 0 {
		fieldErrors(w, fields)
		return
	}
	saved, err := s.store.SaveIELTSBook(r.Context(), b)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"number": "There's already a book with this number."})
		return
	}
	if s.notFoundOr(w, err, "save ielts book") {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) adminIELTSDeleteBook(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeleteIELTSBook(r.Context(), id), "delete ielts book") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminIELTSSaveTest(w http.ResponseWriter, r *http.Request) {
	var t store.IELTSTest
	if !decodeJSON(w, r, &t) {
		return
	}
	t.ID = 0
	if r.Method == http.MethodPut {
		id, ok := idParam(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		t.ID = id
	}
	if t.Number < 1 || t.Number > 20 {
		fieldErrors(w, map[string]string{"number": "Use a number from 1 to 20."})
		return
	}
	t.Title = clip(t.Title, 120)
	t.Sections = nil
	saved, err := s.store.SaveIELTSTest(r.Context(), t)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"number": "This book already has a test with this number."})
		return
	}
	if s.notFoundOr(w, err, "save ielts test") {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) adminIELTSDeleteTest(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeleteIELTSTest(r.Context(), id), "delete ielts test") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type adminSection struct {
	store.IELTSSection
	Problems map[string]string `json:"problems"`
}

func withProblems(sec store.IELTSSection) adminSection {
	return adminSection{sec, sec.Data.Validate(sec.Skill, sec.Part)}
}

func (s *Server) adminIELTSTest(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	info, err := s.store.GetIELTSTestInfoByID(r.Context(), id)
	if s.notFoundOr(w, err, "ielts test") {
		return
	}
	sections, err := s.store.ListIELTSSections(r.Context(), id)
	if err != nil {
		s.serverError(w, "ielts sections", err)
		return
	}
	out := make([]adminSection, 0, len(sections))
	for _, sec := range sections {
		out = append(out, withProblems(sec))
	}
	writeJSON(w, http.StatusOK, map[string]any{"test": info, "sections": out, "aiAvailable": s.cfg.AI.Configured()})
}

// saveSection validates a section; an unpublished draft may be saved with
// problems, but a published one must be complete.
func (s *Server) saveSection(ctx context.Context, sec store.IELTSSection, by int64) (adminSection, map[string]string, error) {
	problems := sec.Data.Validate(sec.Skill, sec.Part)
	if _, bad := problems["part"]; bad {
		return adminSection{}, problems, nil
	}
	if sec.Published && len(problems) > 0 {
		return adminSection{}, problems, nil
	}
	saved, err := s.store.SaveIELTSSection(ctx, sec, by)
	if err != nil {
		return adminSection{}, nil, err
	}
	return withProblems(saved), nil, nil
}

func (s *Server) adminIELTSSaveSection(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	part, ok2 := intParam(r, "part", 1, 4)
	if !ok || !ok2 {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Data      ielts.Section `json:"data"`
		Published bool          `json:"published"`
	}
	if !decodeJSONMax(w, r, &req, 1<<20) {
		return
	}
	saved, problems, err := s.saveSection(r.Context(), store.IELTSSection{TestID: id, Skill: r.PathValue("skill"), Part: part, Data: req.Data, Published: req.Published}, currentUser(r).ID)
	if problems != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Fix these problems before publishing.", "fields": problems})
		return
	}
	if s.notFoundOr(w, err, "save ielts section") {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// adminIELTSImport saves several sections of a test at once.
func (s *Server) adminIELTSImport(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Sections []struct {
			Skill     string        `json:"skill"`
			Part      int           `json:"part"`
			Data      ielts.Section `json:"data"`
			Published bool          `json:"published"`
		} `json:"sections"`
	}
	if !decodeJSONMax(w, r, &req, 8<<20) {
		return
	}
	if len(req.Sections) == 0 || len(req.Sections) > 12 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "A test file has 1 to 12 sections."})
		return
	}
	// Check everything before saving anything.
	all := map[string]string{}
	for _, x := range req.Sections {
		problems := x.Data.Validate(x.Skill, x.Part)
		_, badPart := problems["part"]
		if badPart || (x.Published && len(problems) > 0) {
			for k, v := range problems {
				all[fmt.Sprintf("%s %d: %s", x.Skill, x.Part, k)] = v
			}
		}
	}
	if len(all) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Nothing was imported. Fix these problems first.", "fields": all})
		return
	}
	for _, x := range req.Sections {
		if _, _, err := s.saveSection(r.Context(), store.IELTSSection{TestID: id, Skill: x.Skill, Part: x.Part, Data: x.Data, Published: x.Published}, currentUser(r).ID); s.notFoundOr(w, err, "import ielts section") {
			return
		}
	}
	s.adminIELTSTest(w, r)
}

func (s *Server) adminIELTSDeleteSection(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeleteIELTSSection(r.Context(), id), "delete ielts section") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminIELTSMedia(w http.ResponseWriter, r *http.Request) {
	s.serveMediaFile(w, r, r.PathValue("file"), "private, no-store")
}

// ---- AI drafts ----
// Drafting a section takes a minute or two, longer than Cloudflare waits for
// a response, so it runs in the background and the editor polls.

type draftJob struct {
	Status   string            `json:"status"` // running | done | failed
	Section  *ielts.Section    `json:"section,omitempty"`
	Problems map[string]string `json:"problems,omitempty"`
	Error    string            `json:"error,omitempty"`
	created  time.Time
}

// Draft output shapes: plain structs, no maps or optional fields, so the
// model's structured output matches them exactly.
type draftItem struct {
	N       int            `json:"n"`
	Text    string         `json:"text"`
	Options []ielts.Option `json:"options" jsonschema:"description=Only for mcq; otherwise empty"`
}

type draftGroup struct {
	Type         string         `json:"type" jsonschema:"enum=gap,enum=tfng,enum=ynng,enum=mcq,enum=multi,enum=match"`
	From         int            `json:"from"`
	To           int            `json:"to"`
	Instructions string         `json:"instructions"`
	Title        string         `json:"title"`
	Template     string         `json:"template" jsonschema:"description=gap only: the notes/table/summary text with [[n]] for each blank"`
	Items        []draftItem    `json:"items" jsonschema:"description=tfng, ynng, mcq, match: one item per question"`
	Options      []ielts.Option `json:"options" jsonschema:"description=match and multi: the shared list of options"`
	OptionsTitle string         `json:"optionsTitle"`
	Prompt       string         `json:"prompt" jsonschema:"description=multi only: the question"`
}

type draftAnswer struct {
	N        int      `json:"n"`
	Accepted []string `json:"accepted" jsonschema:"description=Every acceptable answer, e.g. [\"colour\", \"color\"]; for letters just the letter"`
}

type draftGuide struct {
	N     int    `json:"n"`
	Para  int    `json:"para" jsonschema:"description=0-based index of the paragraph (reading) or script line (listening) containing the answer"`
	Quote string `json:"quote" jsonschema:"description=The exact words from that paragraph or line where the answer is found"`
}

type draftLine struct {
	Speaker string `json:"speaker"`
	Text    string `json:"text"`
}

type draftQuestions struct {
	Groups  []draftGroup  `json:"groups"`
	Answers []draftAnswer `json:"answers"`
	Guide   []draftGuide  `json:"guide"`
}

type draftReading struct {
	Title      string            `json:"title"`
	Intro      string            `json:"intro"`
	Paragraphs []ielts.Paragraph `json:"paragraphs"`
	draftQuestions
	Vocab []ielts.VocabItem `json:"vocab" jsonschema:"description=8 to 12 useful academic words from the passage with short learner definitions"`
}

type draftListening struct {
	Title  string      `json:"title"`
	Intro  string      `json:"intro"`
	Script []draftLine `json:"script"`
	draftQuestions
}

type draftChart struct {
	Type       string              `json:"type" jsonschema:"enum=line,enum=bar,enum=pie,enum=table"`
	Title      string              `json:"title"`
	Unit       string              `json:"unit"`
	XLabel     string              `json:"xLabel"`
	Categories []string            `json:"categories"`
	Series     []ielts.ChartSeries `json:"series"`
}

type draftWriting struct {
	Title        string     `json:"title"`
	Prompt       string     `json:"prompt"`
	Instructions string     `json:"instructions"`
	MinWords     int        `json:"minWords"`
	Minutes      int        `json:"minutes"`
	Chart        draftChart `json:"chart" jsonschema:"description=Task 1 academic only; for Task 2 or a letter give an empty chart with no categories"`
	SampleTitle  string     `json:"sampleTitle"`
	Sample       []string   `json:"sample" jsonschema:"description=A band 8-9 model answer, one string per paragraph"`
}

type draftTopic struct {
	Title     string   `json:"title"`
	Questions []string `json:"questions"`
}

type draftSpeaking struct {
	Title        string       `json:"title"`
	Instructions string       `json:"instructions"`
	Topics       []draftTopic `json:"topics" jsonschema:"description=Parts 1 and 3; empty for part 2"`
	Cue          struct {
		Topic    string   `json:"topic"`
		Points   []string `json:"points"`
		FollowUp string   `json:"followUp"`
	} `json:"cue" jsonschema:"description=Part 2 only; empty for parts 1 and 3"`
}

const draftSystem = `You write original practice material in the exact format and difficulty of the IELTS test, for a Nepali study-abroad consultancy's free practice website.

Rules:
- Everything must be your own original writing. Never copy or closely paraphrase published IELTS or Cambridge test material.
- Use British English, natural and accurate. Topics must be neutral and suitable for all ages: no politics, religion, war, disasters or other upsetting topics.
- Match real IELTS conventions: instructions in the usual wording ("Write ONE WORD ONLY for each answer."), answers that follow the word limit, distractors in listening, paraphrase between passage and questions, and questions in the order the information appears (except for matching tasks).
- Every answer must be clearly supported by the passage or script, and the guide quote must be copied exactly from it.

Question format:
- Groups run consecutive question numbers "from" to "to".
- gap: completion tasks (notes, form, table, summary, sentence, flow chart, short answer). Put the text in "template". Lines starting "# " are headings, "- " are bullet points, "| a | b |" lines make a table (the first row is the header), "=> " lines make flow-chart boxes. Write [[n]] where blank n goes, exactly once per question.
- tfng / ynng: one item per statement. Answers are TRUE / FALSE / NOT GIVEN or YES / NO / NOT GIVEN.
- mcq: one item per question, each with options A, B, C (and D for reading). The answer is the letter.
- multi: "Choose TWO letters": one prompt and one shared options list (A–E); the group covers two question numbers; give one different correct letter per question number.
- match: items to match (paragraphs, people, statements) and a shared option list with letters or, for headings, roman numerals i, ii, iii…; give the optionsTitle (e.g. "List of Headings").
- Give answers for every question number.`

func (s *Server) adminIELTSStartDraft(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind  string `json:"kind"` // academic | general
		Skill string `json:"skill"`
		Part  int    `json:"part"`
		Topic string `json:"topic"`
		Notes string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if n := ielts.Skills[req.Skill]; n == 0 || req.Part < 1 || req.Part > n || (req.Kind != "academic" && req.Kind != "general") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose a skill and part."})
		return
	}
	if !s.cfg.AI.Configured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "AI isn't set up: add the Anthropic API key first."})
		return
	}
	if !s.aiBudgetLeft(r.Context(), s.aiSettings(r.Context()).DailyCallLimit) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Today's AI limit has been reached."})
		return
	}
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	id := hex.EncodeToString(buf)
	now := time.Now()
	s.ieltsDrafts.Range(func(k, v any) bool {
		if now.Sub(v.(*draftJob).created) > time.Hour {
			s.ieltsDrafts.Delete(k)
		}
		return true
	})
	job := &draftJob{Status: "running", created: now}
	s.ieltsDrafts.Store(id, job)
	go s.runDraft(id, req.Kind, req.Skill, req.Part, clip(req.Topic, 200), clip(req.Notes, 1000))
	writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": "running"})
}

func (s *Server) adminIELTSDraft(w http.ResponseWriter, r *http.Request) {
	v, ok := s.ieltsDrafts.Load(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This draft has expired. Start a new one."})
		return
	}
	writeJSON(w, http.StatusOK, v.(*draftJob))
}

func partBrief(kind, skill string, part int) string {
	switch skill {
	case "reading":
		from, to := []int{1, 14, 27}[part-1], []int{13, 26, 40}[part-1]
		level := []string{"the easiest, mostly factual", "medium difficulty, more descriptive or argumentative", "the hardest: abstract, analytical, with an argument and opinions"}[part-1]
		if kind == "general" {
			level = []string{"two or three short everyday texts (adverts, notices, timetables)", "two work-related texts (job descriptions, staff guidance, training)", "one longer general-interest text"}[part-1]
		}
		return fmt.Sprintf("%s Reading Passage %d: questions %d–%d (%d questions). The text is %s, about 750–900 words in 5–8 paragraphs labelled A, B, C… Use 2–3 question groups of different types.",
			map[string]string{"academic": "Academic", "general": "General Training"}[kind], part, from, to, to-from+1, level)
	case "listening":
		from := (part-1)*10 + 1
		ctx := []string{
			"a conversation between two people in an everyday social situation (e.g. booking, enquiring), with a form or notes completion task",
			"a monologue in an everyday social context (e.g. a talk about local facilities or an event)",
			"a conversation between up to four people in an educational or training context (e.g. students discussing an assignment with a tutor)",
			"an academic lecture or talk by one speaker, usually with notes completion",
		}[part-1]
		return fmt.Sprintf("Listening Part %d: questions %d–%d (10 questions). The script is %s, about 600–800 words, as numbered lines with speaker labels in capitals (e.g. WOMAN, MAN, TUTOR, ANNOUNCER). Include natural features: corrections, spelling of names, numbers, distractors.", part, from, from+9, ctx)
	case "writing":
		if part == 1 && kind == "academic" {
			return "Academic Writing Task 1: describe a chart (line, bar, pie or table) with realistic, internally consistent data. Give the chart data. minWords 150, minutes 20. Instructions: \"Summarise the information by selecting and reporting the main features, and make comparisons where relevant. Write at least 150 words.\""
		}
		if part == 1 {
			return "General Training Writing Task 1: a letter with a situation and three bullet points, ending \"Begin your letter as follows: Dear ...,\". minWords 150, minutes 20. Leave the chart empty."
		}
		return "Writing Task 2: an essay question (agree/disagree, discuss both views, advantages/disadvantages, problem/solution or a two-part question). minWords 250, minutes 40. Instructions: \"Give reasons for your answer and include any relevant examples from your own knowledge or experience. Write at least 250 words.\" Leave the chart empty."
	default:
		return []string{
			"Speaking Part 1: 3 short topics about familiar everyday things, 4 questions each. The instructions are \"The examiner asks you about yourself, your home, work or studies and other familiar topics.\" Leave the cue card empty.",
			"Speaking Part 2: a cue card \"Describe a …\" with \"You should say:\" and 3 or 4 points, and a follow-up \"and explain …\". Instructions: \"You will have to talk about the topic for one to two minutes. You have one minute to think about what you are going to say. You can make some notes to help you if you wish.\" Leave topics empty.",
			"Speaking Part 3: 2 discussion topics linked to a Part 2 theme, 3 abstract questions each. Instructions: \"Discussion topics:\". Leave the cue card empty.",
		}[part-1]
	}
}

func (s *Server) runDraft(id, kind, skill string, part int, topic, notes string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	prompt := "Write this section:\n" + partBrief(kind, skill, part)
	if topic != "" {
		prompt += "\nTopic: " + topic
	}
	if notes != "" {
		prompt += "\nEditor's notes: " + notes
	}
	var (
		sec   ielts.Section
		usage ai.Usage
		err   error
	)
	convertQ := func(q draftQuestions) {
		sec.Answers, sec.Guide = map[string][]string{}, map[string]ielts.GuideRef{}
		for _, g := range q.Groups {
			ig := ielts.Group{Type: g.Type, From: g.From, To: g.To, Instructions: g.Instructions, Title: g.Title, Template: g.Template,
				Options: g.Options, OptionsTitle: g.OptionsTitle, Prompt: g.Prompt}
			for _, it := range g.Items {
				ig.Items = append(ig.Items, ielts.Item{N: it.N, Text: it.Text, Options: it.Options})
			}
			sec.Groups = append(sec.Groups, ig)
		}
		for _, a := range q.Answers {
			sec.Answers[strconv.Itoa(a.N)] = a.Accepted
		}
		for _, g := range q.Guide {
			sec.Guide[strconv.Itoa(g.N)] = ielts.GuideRef{Para: g.Para, Quote: g.Quote}
		}
	}
	switch skill {
	case "reading":
		var out draftReading
		usage, err = s.cfg.AI.JSON(ctx, draftSystem, prompt, &draftReading{}, &out)
		sec.Title, sec.Intro, sec.Paragraphs, sec.Vocab = out.Title, out.Intro, out.Paragraphs, out.Vocab
		convertQ(out.draftQuestions)
	case "listening":
		var out draftListening
		usage, err = s.cfg.AI.JSON(ctx, draftSystem, prompt, &draftListening{}, &out)
		sec.Title, sec.Intro = out.Title, out.Intro
		for _, l := range out.Script {
			sec.Script = append(sec.Script, ielts.ScriptLine{Speaker: strings.ToUpper(l.Speaker), Text: l.Text})
		}
		convertQ(out.draftQuestions)
	case "writing":
		var out draftWriting
		usage, err = s.cfg.AI.JSON(ctx, draftSystem, prompt, &draftWriting{}, &out)
		wt := &ielts.WritingTask{Prompt: out.Prompt, Instructions: out.Instructions, MinWords: out.MinWords, Minutes: out.Minutes,
			SampleTitle: out.SampleTitle, Sample: out.Sample}
		if len(out.Chart.Categories) > 0 {
			c := out.Chart
			wt.Chart = &ielts.Chart{Type: c.Type, Title: c.Title, Unit: c.Unit, XLabel: c.XLabel, Categories: c.Categories, Series: c.Series}
		}
		sec.Title, sec.Writing = out.Title, wt
	case "speaking":
		var out draftSpeaking
		usage, err = s.cfg.AI.JSON(ctx, draftSystem, prompt, &draftSpeaking{}, &out)
		sp := &ielts.SpeakingPart{Instructions: out.Instructions}
		for _, t := range out.Topics {
			sp.Topics = append(sp.Topics, ielts.SpeakingTopic{Title: t.Title, Questions: t.Questions})
		}
		if part == 2 {
			sp.Topics = nil
			sp.Cue = &ielts.CueCard{Topic: out.Cue.Topic, Points: out.Cue.Points, FollowUp: out.Cue.FollowUp}
		}
		sec.Title, sec.Speaking = out.Title, sp
	}
	if usage.Input+usage.Output > 0 {
		if err := s.store.RecordAIUsage(ctx, "ielts-draft", usage.Input, usage.Output); err != nil {
			s.log.Error("record ai usage", "err", err)
		}
	}
	job := &draftJob{Status: "done", created: time.Now()}
	if err != nil {
		s.log.Error("ielts draft", "err", err)
		job.Status, job.Error = "failed", "The draft couldn't be written. Try again, perhaps with a different topic."
	} else {
		for i := range sec.Paragraphs {
			sec.Paragraphs[i].Text = strings.TrimSpace(sec.Paragraphs[i].Text)
			if utf8.RuneCountInString(sec.Paragraphs[i].Label) > 4 {
				sec.Paragraphs[i].Label = ""
			}
		}
		job.Section, job.Problems = &sec, sec.Validate(skill, part)
	}
	s.ieltsDrafts.Store(id, job)
}
