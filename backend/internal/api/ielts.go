package api

// IELTS practice: the test library, sections, saved answers, scores,
// notes, vocabulary and "continue where you left off". AI feedback is in
// ielts_ai.go and the admin editor in ielts_admin.go.

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/ielts"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

func (s *Server) ieltsRoutes(mux *http.ServeMux) {
	// Everything is for signed-in students only.
	mux.HandleFunc("GET /api/ielts/library", s.requireStudent(s.ieltsLibrary))
	mux.HandleFunc("GET /api/ielts/home", s.requireStudent(s.ieltsHome))
	mux.HandleFunc("POST /api/ielts/check", s.requireStudent(s.rateLimited(s.ieltsLimiter, s.ieltsCheck)))
	mux.HandleFunc("GET /api/ielts/media/{section}/{which}", s.requireStudent(s.ieltsMedia))
	mux.HandleFunc("GET /api/ielts/dictionary", s.requireStudent(s.rateLimited(s.ieltsLimiter, s.ieltsDictionary)))
	mux.HandleFunc("GET /api/ielts/vocabulary", s.requireStudent(s.rateLimited(s.ieltsLimiter, s.ieltsVocabulary)))
	mux.HandleFunc("GET /api/ielts/practice/{kind}/{book}/{test}/{skill}/{part}", s.requireStudent(s.ieltsSection))
	mux.HandleFunc("PUT /api/ielts/tests/{test}/answers/{skill}", s.requireStudent(s.ieltsSaveAnswers))
	mux.HandleFunc("GET /api/ielts/tests/{test}/score", s.requireStudent(s.ieltsScore))
	mux.HandleFunc("GET /api/ielts/score/{kind}/{book}/{test}", s.requireStudent(s.ieltsScoreByNumber))
	mux.HandleFunc("PUT /api/ielts/sections/{id}/notes", s.requireStudent(s.ieltsSaveNotes))
	mux.HandleFunc("PUT /api/ielts/sections/{id}/draft", s.requireStudent(s.ieltsSaveDraft))
	mux.HandleFunc("POST /api/ielts/sections/{id}/feedback", s.requireStudent(s.ieltsRequestFeedback))
	mux.HandleFunc("GET /api/ielts/feedback/{id}", s.requireStudent(s.ieltsGetFeedback))
	mux.HandleFunc("GET /api/ielts/me", s.requireStudent(s.ieltsMe))
	mux.HandleFunc("PUT /api/ielts/last", s.requireStudent(s.ieltsSaveLast))
	mux.HandleFunc("GET /api/ielts/starred", s.requireStudent(s.ieltsStarred))
	mux.HandleFunc("PUT /api/ielts/starred", s.requireStudent(s.ieltsStar))
	mux.HandleFunc("DELETE /api/ielts/starred", s.requireStudent(s.ieltsUnstar))

	s.ieltsAdminRoutes(mux)
}

// kindParam maps the URL's "academic" / "general-training" to a book kind.
func kindParam(v string) (string, bool) {
	switch v {
	case "academic":
		return "academic", true
	case "general-training":
		return "general", true
	}
	return "", false
}

func intParam(r *http.Request, name string, min, max int) (int, bool) {
	n, err := strconv.Atoi(r.PathValue(name))
	return n, err == nil && n >= min && n <= max
}

func (s *Server) ieltsLibrary(w http.ResponseWriter, r *http.Request) {
	books, err := s.store.ListIELTSLibrary(r.Context(), true)
	if err != nil {
		s.serverError(w, "ielts library", err)
		return
	}
	if books == nil {
		books = []store.IELTSBook{}
	}
	// Hide tests with nothing published yet.
	for i := range books {
		tests := books[i].Tests[:0]
		for _, t := range books[i].Tests {
			if len(t.Sections) > 0 {
				tests = append(tests, t)
			}
		}
		books[i].Tests = tests
	}
	w.Header().Set("Cache-Control", "private, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{"books": books})
}

// ---- Home page widgets ----

type vocabCard struct {
	Word       string `json:"word"`
	Definition string `json:"definition"`
	Context    string `json:"context"`
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
}

type passagePreview struct {
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`
	Source  string `json:"source"`
	Name    string `json:"name"`
}

type listeningPreview struct {
	SectionID int64              `json:"sectionId"`
	Source    string             `json:"source"`
	Name      string             `json:"name"`
	Lines     []ielts.ScriptLine `json:"lines"`
	HasAudio  bool               `json:"hasAudio"`
	N         int                `json:"n"`
	Before    string             `json:"before"`
	After     string             `json:"after"`
}

func sectionPath(sec store.IELTSSection) string {
	t := sec.Test
	return store.IELTSSectionPath(t.Kind, t.BookNumber, t.TestNumber, sec.Skill, sec.Part)
}

func sectionName(sec store.IELTSSection) string {
	t := sec.Test
	return store.IELTSSectionName(t.Kind, t.BookNumber, t.TestNumber, sec.Skill, sec.Part)
}

var sentenceRe = regexp.MustCompile(`[^.!?]+[.!?]+["')\]]*\s*|[^.!?]+$`)

// sentences splits text into sentences, roughly.
func sentences(text string) []string {
	var out []string
	for _, m := range sentenceRe.FindAllString(text, -1) {
		if t := strings.TrimSpace(m); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// contextFor finds the sentence in a reading section that uses word.
func contextFor(sec store.IELTSSection, word string) string {
	re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(word))
	if err != nil {
		return ""
	}
	for _, p := range sec.Data.Paragraphs {
		for _, sn := range sentences(p.Text) {
			if re.MatchString(sn) {
				return sn
			}
		}
	}
	return ""
}

func (s *Server) ieltsHome(w http.ResponseWriter, r *http.Request) {
	reading, err := s.store.ListPublishedIELTSSections(r.Context(), "reading")
	if err != nil {
		s.serverError(w, "ielts home", err)
		return
	}
	listening, err := s.store.ListPublishedIELTSSections(r.Context(), "listening")
	if err != nil {
		s.serverError(w, "ielts home", err)
		return
	}
	out := map[string]any{"vocab": []vocabCard{}, "passages": []passagePreview{}, "listening": nil}

	var cards []vocabCard
	for _, sec := range reading {
		for _, v := range sec.Data.Vocab {
			if c := contextFor(sec, v.Word); c != "" {
				cards = append(cards, vocabCard{v.Word, v.Definition, c, sectionPath(sec), sectionName(sec)})
			}
		}
	}
	rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	if len(cards) > 2 {
		cards = cards[:2]
	}
	if cards != nil {
		out["vocab"] = cards
	}

	rand.Shuffle(len(reading), func(i, j int) { reading[i], reading[j] = reading[j], reading[i] })
	var previews []passagePreview
	for _, sec := range reading {
		if len(previews) == 2 || len(sec.Data.Paragraphs) == 0 {
			continue
		}
		ex := []rune(sec.Data.Paragraphs[0].Text)
		if len(ex) > 260 {
			ex = append(ex[:260], '…')
		}
		previews = append(previews, passagePreview{sec.Data.Title, string(ex), sectionPath(sec), sectionName(sec)})
	}
	if previews != nil {
		out["passages"] = previews
	}

	// A listening question to try: the first gap-fill line of a random part.
	rand.Shuffle(len(listening), func(i, j int) { listening[i], listening[j] = listening[j], listening[i] })
	for _, sec := range listening {
		if p := listeningTry(sec); p != nil {
			out["listening"] = p
			break
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

var markupRe = regexp.MustCompile(`^(#+|-|=>|\|)\s*|\s*\|\s*$|\*\*`)

func listeningTry(sec store.IELTSSection) *listeningPreview {
	for _, g := range sec.Data.Groups {
		if g.Type != ielts.GroupGap {
			continue
		}
		for _, line := range strings.Split(g.Template, "\n") {
			blanks := ielts.Blanks(line)
			if len(blanks) != 1 {
				continue
			}
			n := blanks[0]
			line = markupRe.ReplaceAllString(strings.TrimSpace(line), "")
			line = strings.ReplaceAll(line, "|", "·")
			before, after, _ := strings.Cut(line, "[["+strconv.Itoa(n)+"]]")
			// The script lines up to and a little past where the answer is said.
			end := 6
			if ref, ok := sec.Data.Guide[strconv.Itoa(n)]; ok && ref.Para+2 > end {
				end = ref.Para + 2
			}
			if end > len(sec.Data.Script) {
				end = len(sec.Data.Script)
			}
			return &listeningPreview{SectionID: sec.ID, Source: sectionPath(sec), Name: sectionName(sec), Lines: sec.Data.Script[:end],
				HasAudio: sec.Data.AudioFile != "", N: n, Before: strings.TrimSpace(before), After: strings.TrimSpace(after)}
		}
	}
	return nil
}

// ieltsCheck marks one question, for the "try a question" widget.
func (s *Server) ieltsCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SectionID int64  `json:"sectionId"`
		N         int    `json:"n"`
		Answer    string `json:"answer"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	sec, err := s.store.GetIELTSSectionByID(r.Context(), req.SectionID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !sec.Published) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "ielts check", err)
		return
	}
	key := strconv.Itoa(req.N)
	if sec.Data.GroupOf(req.N) == nil {
		http.NotFound(w, r)
		return
	}
	res := ielts.Mark(&ielts.Section{Groups: []ielts.Group{*sec.Data.GroupOf(req.N)}, Answers: sec.Data.Answers}, map[string]string{key: clip(req.Answer, 100)})
	for _, x := range res {
		if x.N == req.N {
			writeJSON(w, http.StatusOK, map[string]any{"correct": x.Status == "correct", "answers": x.Correct})
			return
		}
	}
	http.NotFound(w, r)
}

// ieltsMedia streams a section's audio or picture.
func (s *Server) ieltsMedia(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("section"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sec, err := s.store.GetIELTSSectionByID(r.Context(), id)
	if err != nil || !sec.Published {
		http.NotFound(w, r)
		return
	}
	fileID := ""
	switch which := r.PathValue("which"); {
	case which == "audio":
		fileID = sec.Data.AudioFile
	case which == "image" && sec.Data.Writing != nil:
		fileID = sec.Data.Writing.ImageFile
	case strings.HasPrefix(which, "group-"):
		if i, err := strconv.Atoi(strings.TrimPrefix(which, "group-")); err == nil && i >= 0 && i < len(sec.Data.Groups) {
			fileID = sec.Data.Groups[i].ImageFile
		}
	}
	s.serveMediaFile(w, r, fileID, "private, max-age=3600")
}

var mediaTypes = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg",
	".wav": "audio/wav", ".webm": "audio/webm", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif",
}

// serveMediaFile sends a stored file inline, but only audio and pictures.
func (s *Server) serveMediaFile(w http.ResponseWriter, r *http.Request, fileID, cache string) {
	if fileID == "" || !fileIDRe.MatchString(fileID) || s.cfg.FilesDir == "" {
		http.NotFound(w, r)
		return
	}
	f, err := s.readFileMeta(fileID)
	ctype := mediaTypes[strings.ToLower(filepath.Ext(f.Name))]
	if err != nil || !f.Complete || ctype == "" {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(s.filePath(fileID, ""))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": f.Name}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", cache)
	http.ServeContent(w, r, "", f.UpdatedAt, file)
}

// ---- A section, for the practice pages ----

type outlinePart struct {
	Part  int    `json:"part"`
	Title string `json:"title"`
	From  int    `json:"from"`
	To    int    `json:"to"`
}

func (s *Server) ieltsSection(w http.ResponseWriter, r *http.Request) {
	kind, ok := kindParam(r.PathValue("kind"))
	book, ok2 := intParam(r, "book", 1, 999)
	testN, ok3 := intParam(r, "test", 1, 20)
	skill := r.PathValue("skill")
	part, ok4 := intParam(r, "part", 1, 4)
	if !ok || !ok2 || !ok3 || !ok4 || ielts.Skills[skill] == 0 || part > ielts.Skills[skill] {
		http.NotFound(w, r)
		return
	}
	info, err := s.store.GetIELTSTestInfo(r.Context(), kind, book, testN)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !info.Published) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This test isn't available."})
		return
	}
	if err != nil {
		s.serverError(w, "ielts test", err)
		return
	}
	sections, err := s.store.ListIELTSSections(r.Context(), info.TestID)
	if err != nil {
		s.serverError(w, "ielts sections", err)
		return
	}
	outline := map[string][]outlinePart{}
	var sec *store.IELTSSection
	for i := range sections {
		x := &sections[i]
		if !x.Published {
			continue
		}
		op := outlinePart{Part: x.Part, Title: x.Data.Title}
		if nums := x.Data.Numbers(); len(nums) > 0 {
			op.From, op.To = nums[0], nums[len(nums)-1]
		}
		outline[x.Skill] = append(outline[x.Skill], op)
		if x.Skill == skill && x.Part == part {
			sec = x
		}
	}
	if sec == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This part isn't available yet.", "test": info, "outline": outline})
		return
	}
	student := currentStudent(r)
	out := map[string]any{"test": info, "outline": outline, "section": map[string]any{
		"id": sec.ID, "skill": sec.Skill, "part": sec.Part, "data": sec.Data.Public(),
	}}
	switch skill {
	case "listening", "reading":
		answers, err := s.store.GetIELTSAnswers(r.Context(), student.ID, info.TestID)
		if err != nil {
			s.serverError(w, "ielts answers", err)
			return
		}
		a := answers[skill]
		if a == nil {
			a = map[string]string{}
		}
		out["answers"] = a
		if skill == "reading" {
			notes, err := s.store.GetIELTSNotes(r.Context(), student.ID, sec.ID)
			if err != nil {
				s.serverError(w, "ielts notes", err)
				return
			}
			out["notes"] = notes
		}
	case "writing", "speaking":
		if skill == "writing" {
			draft, err := s.store.GetIELTSDraft(r.Context(), student.ID, sec.ID)
			if err != nil {
				s.serverError(w, "ielts draft", err)
				return
			}
			out["draft"] = draft
		}
		fb, err := s.store.ListIELTSFeedback(r.Context(), student.ID, sec.ID, 10)
		if err != nil {
			s.serverError(w, "ielts feedback", err)
			return
		}
		out["feedback"] = fb
		limits, err := s.ieltsLimits(r, skill)
		if err != nil {
			s.serverError(w, "ielts limits", err)
			return
		}
		out["limits"] = limits
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) ieltsSaveAnswers(w http.ResponseWriter, r *http.Request) {
	testID, err := strconv.ParseInt(r.PathValue("test"), 10, 64)
	skill := r.PathValue("skill")
	if err != nil || (skill != "listening" && skill != "reading") {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Answers map[string]string `json:"answers"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	clean := map[string]string{}
	for k, v := range req.Answers {
		n, err := strconv.Atoi(k)
		if err != nil || n < 1 || n > 40 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown question."})
			return
		}
		if v = clip(v, 100); v != "" {
			clean[strconv.Itoa(n)] = v
		}
	}
	info, err := s.store.GetIELTSTestInfoByID(r.Context(), testID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !info.Published) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "ielts test", err)
		return
	}
	if err := s.store.SaveIELTSAnswers(r.Context(), currentStudent(r).ID, testID, skill, clean); err != nil {
		s.serverError(w, "save ielts answers", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "savedAt": time.Now()})
}

// ---- Scores ----

type skillScore struct {
	Raw     *int           `json:"raw"`
	Total   int            `json:"total"`
	Correct int            `json:"correct"`
	Wrong   int            `json:"wrong"`
	Blank   int            `json:"blank"`
	Band    *float64       `json:"band"`
	Parts   []partScore    `json:"parts"`
	Results []ielts.Result `json:"results,omitempty"`
}

type partScore struct {
	Part       int      `json:"part"`
	Title      string   `json:"title"`
	Band       *float64 `json:"band"`
	FeedbackID *int64   `json:"feedbackId"`
	SectionID  int64    `json:"sectionId"`
}

func (s *Server) ieltsScore(w http.ResponseWriter, r *http.Request) {
	testID, err := strconv.ParseInt(r.PathValue("test"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	info, err := s.store.GetIELTSTestInfoByID(r.Context(), testID)
	s.writeIELTSScore(w, r, info, err)
}

// ieltsScoreByNumber is ieltsScore addressed as the score page's URL is.
func (s *Server) ieltsScoreByNumber(w http.ResponseWriter, r *http.Request) {
	kind, ok := kindParam(r.PathValue("kind"))
	book, ok2 := intParam(r, "book", 1, 999)
	testN, ok3 := intParam(r, "test", 1, 20)
	if !ok || !ok2 || !ok3 {
		http.NotFound(w, r)
		return
	}
	info, err := s.store.GetIELTSTestInfo(r.Context(), kind, book, testN)
	s.writeIELTSScore(w, r, info, err)
}

func (s *Server) writeIELTSScore(w http.ResponseWriter, r *http.Request, info store.IELTSTestInfo, err error) {
	if errors.Is(err, store.ErrNotFound) || (err == nil && !info.Published) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "ielts test", err)
		return
	}
	testID := info.TestID
	student := currentStudent(r)
	sections, err := s.store.ListIELTSSections(r.Context(), testID)
	if err != nil {
		s.serverError(w, "ielts sections", err)
		return
	}
	answers, err := s.store.GetIELTSAnswers(r.Context(), student.ID, testID)
	if err != nil {
		s.serverError(w, "ielts answers", err)
		return
	}
	feedback, err := s.store.LatestIELTSFeedbackForTest(r.Context(), student.ID, testID)
	if err != nil {
		s.serverError(w, "ielts feedback", err)
		return
	}
	scores := map[string]*skillScore{}
	for _, sk := range ielts.SkillOrder {
		scores[sk] = &skillScore{Parts: []partScore{}}
	}
	for i := range sections {
		sec := &sections[i]
		if !sec.Published {
			continue
		}
		sc := scores[sec.Skill]
		ps := partScore{Part: sec.Part, Title: sec.Data.Title, SectionID: sec.ID}
		switch sec.Skill {
		case "listening", "reading":
			sc.Results = append(sc.Results, ielts.Mark(&sec.Data, answers[sec.Skill])...)
		default:
			if f, ok := feedback[sec.ID]; ok && f.Band != nil {
				b, id := *f.Band, f.ID
				ps.Band, ps.FeedbackID = &b, &id
			}
		}
		sc.Parts = append(sc.Parts, ps)
	}
	for _, sk := range []string{"listening", "reading"} {
		sc := scores[sk]
		sc.Total = len(sc.Results)
		sc.Correct, sc.Wrong, sc.Blank = ielts.Count(sc.Results)
		if sc.Total > 0 && sc.Correct+sc.Wrong > 0 {
			raw := sc.Correct
			scaled := raw
			if sc.Total != 40 { // a shorter test: scale to 40 for the band table
				scaled = int(float64(raw)*40/float64(sc.Total) + 0.5)
			}
			b := ielts.Band(sk, info.Kind, scaled)
			sc.Raw, sc.Band = &raw, &b
		}
	}
	// Writing: Task 2 counts double. Speaking: the mean of the parts.
	bandOf := func(sk string, part int) *float64 {
		for _, p := range scores[sk].Parts {
			if p.Part == part {
				return p.Band
			}
		}
		return nil
	}
	if t1, t2 := bandOf("writing", 1), bandOf("writing", 2); t1 != nil && t2 != nil {
		b := ielts.WritingBand(*t1, *t2)
		scores["writing"].Band = &b
	}
	if sp := scores["speaking"]; len(sp.Parts) > 0 {
		var sum float64
		all := true
		for _, p := range sp.Parts {
			if p.Band == nil {
				all = false
				break
			}
			sum += *p.Band
		}
		if all {
			b := ielts.RoundBand(sum / float64(len(sp.Parts)))
			sp.Band = &b
		}
	}
	var overall *float64
	l, rd, wr, sp := scores["listening"].Band, scores["reading"].Band, scores["writing"].Band, scores["speaking"].Band
	if l != nil && rd != nil && wr != nil && sp != nil {
		o := ielts.Overall(*l, *rd, *wr, *sp)
		overall = &o
	}
	writeJSON(w, http.StatusOK, map[string]any{"test": info, "scores": scores, "overall": overall})
}

// ---- Notes, drafts, bookmarks ----

type ieltsNote struct {
	Para  int    `json:"para"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Note  string `json:"note"`
	Color string `json:"color"`
}

func (s *Server) studentSectionParam(w http.ResponseWriter, r *http.Request, skill string) (store.IELTSSection, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return store.IELTSSection{}, false
	}
	sec, err := s.store.GetIELTSSectionByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (!sec.Published || (skill != "" && sec.Skill != skill))) {
		http.NotFound(w, r)
		return sec, false
	}
	if err != nil {
		s.serverError(w, "ielts section", err)
		return sec, false
	}
	return sec, true
}

func (s *Server) ieltsSaveNotes(w http.ResponseWriter, r *http.Request) {
	sec, ok := s.studentSectionParam(w, r, "reading")
	if !ok {
		return
	}
	var req struct {
		Notes []ieltsNote `json:"notes"`
	}
	if !decodeJSONMax(w, r, &req, 128<<10) {
		return
	}
	if len(req.Notes) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Too many notes on this passage."})
		return
	}
	clean := make([]ieltsNote, 0, len(req.Notes))
	for _, n := range req.Notes {
		if n.Para < 0 || n.Para >= len(sec.Data.Paragraphs) || n.Start < 0 || n.End <= n.Start || n.End > utf8.RuneCountInString(sec.Data.Paragraphs[n.Para].Text)+1 {
			continue
		}
		if n.Color != "yellow" && n.Color != "green" && n.Color != "pink" && n.Color != "blue" {
			n.Color = "yellow"
		}
		n.Note = clip(n.Note, 500)
		clean = append(clean, n)
	}
	raw, _ := json.Marshal(clean)
	if err := s.store.SaveIELTSNotes(r.Context(), currentStudent(r).ID, sec.ID, raw); err != nil {
		s.serverError(w, "save notes", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": clean})
}

func (s *Server) ieltsSaveDraft(w http.ResponseWriter, r *http.Request) {
	sec, ok := s.studentSectionParam(w, r, "writing")
	if !ok {
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if !decodeJSONMax(w, r, &req, 128<<10) {
		return
	}
	if utf8.RuneCountInString(req.Body) > 20000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "That's too long to save."})
		return
	}
	if err := s.store.SaveIELTSDraft(r.Context(), currentStudent(r).ID, sec.ID, req.Body); err != nil {
		s.serverError(w, "save draft", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "savedAt": time.Now()})
}

func (s *Server) ieltsMe(w http.ResponseWriter, r *http.Request) {
	id := currentStudent(r).ID
	last, err := s.store.GetIELTSLast(r.Context(), id)
	if err != nil {
		s.serverError(w, "ielts last", err)
		return
	}
	attempts, err := s.store.ListIELTSAttempts(r.Context(), id)
	if err != nil {
		s.serverError(w, "ielts attempts", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"last": last, "attempts": attempts})
}

var ieltsPathRe = regexp.MustCompile(`^/ielts/practice/(academic|general-training)/\d{1,3}/\d{1,2}/(listening|reading|writing|speaking)/[1-4]$`)

func (s *Server) ieltsSaveLast(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path  string `json:"path"`
		Label string `json:"label"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !ieltsPathRe.MatchString(req.Path) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown page."})
		return
	}
	if err := s.store.SaveIELTSLast(r.Context(), currentStudent(r).ID, req.Path, clip(req.Label, 120)); err != nil {
		s.serverError(w, "save last", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
