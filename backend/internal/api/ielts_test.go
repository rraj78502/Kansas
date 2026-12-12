package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/rraj78502/Kansas/backend/internal/ai"
	"github.com/rraj78502/Kansas/backend/internal/ielts"
)

// fakeIELTSClaude marks writing and speaking, and drafts sections.
type fakeIELTSClaude struct {
	mu      sync.Mutex
	prompts []string
}

func (f *fakeIELTSClaude) sawPrompt(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.prompts {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

func (f *fakeIELTSClaude) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		System   []struct{ Text string } `json:"system"`
		Messages []struct {
			Content []struct{ Text string } `json:"content"`
		} `json:"messages"`
	}
	json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
	system, prompt := body.System[0].Text, body.Messages[0].Content[0].Text
	f.mu.Lock()
	f.prompts = append(f.prompts, prompt)
	f.mu.Unlock()
	crit := func(b float64) map[string]any { return map[string]any{"band": b, "comment": "Fine."} }
	var out any
	switch {
	case strings.Contains(system, "Writing examiner"):
		out = map[string]any{"taskResponse": crit(6.5), "coherence": crit(7), "lexical": crit(6), "grammar": crit(6.3), "summary": "Solid.",
			"strengths": []string{"Clear"}, "improvements": []string{"Overview"}, "corrections": []map[string]string{{"original": "is", "better": "are", "why": "plural"}}}
	case strings.Contains(system, "Speaking examiner"):
		out = map[string]any{"fluency": crit(6), "lexical": crit(6.5), "grammar": crit(5.5), "pronunciation": "Can't judge.", "summary": "OK.",
			"strengths": []string{}, "improvements": []string{}, "corrections": []map[string]string{}, "answers": []map[string]any{{"index": 0, "comment": "Good", "better": "I live in Bhaktapur."}}}
	default:
		out = map[string]any{"title": "Free time", "instructions": "The examiner asks you about yourself.",
			"topics": []map[string]any{{"title": "Music", "questions": []string{"Do you like music?"}}}, "cue": map[string]any{"topic": "", "points": []string{}, "followUp": ""}}
	}
	raw, _ := json.Marshal(out)
	text, _ := json.Marshal(string(raw))
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":%s}],"stop_reason":"end_turn","usage":{"input_tokens":100,"output_tokens":50}}`, text)
}

func ieltsSampleSections() []map[string]any {
	reading := ielts.Section{
		Title: "The Honeybee", Intro: "You should spend about 20 minutes on Questions 1–3.",
		Paragraphs: []ielts.Paragraph{{Label: "A", Text: "A honeybee visits around 5,000 flowers in a single day. Its colony can hold 50,000 bees."}, {Label: "B", Text: "Honey never spoils if it is sealed."}},
		Groups: []ielts.Group{
			{Type: "gap", From: 1, To: 1, Instructions: "Write ONE NUMBER.", Template: "- Flowers visited daily: [[1]]"},
			{Type: "tfng", From: 2, To: 3, Instructions: "TRUE, FALSE or NOT GIVEN", Items: []ielts.Item{{N: 2, Text: "Sealed honey keeps."}, {N: 3, Text: "Bees sleep at night."}}},
		},
		Answers: map[string][]string{"1": {"5000", "5,000"}, "2": {"TRUE"}, "3": {"NOT GIVEN"}},
		Guide:   map[string]ielts.GuideRef{"1": {Para: 0, Quote: "around 5,000 flowers"}},
		Vocab:   []ielts.VocabItem{{Word: "colony", Definition: "a group of insects living together"}},
	}
	listening := ielts.Section{Title: "Booking a room", Script: []ielts.ScriptLine{{Speaker: "WOMAN", Text: "Hello, I'd like to book a room."}, {Speaker: "MAN", Text: "Certainly. It's the Garden Room."}},
		Groups:  []ielts.Group{{Type: "gap", From: 1, To: 1, Instructions: "ONE WORD", Template: "| Room | [[1]] Room |"}},
		Answers: map[string][]string{"1": {"Garden"}}}
	writing := ielts.Section{Title: "Phones", Writing: &ielts.WritingTask{Prompt: "Some people think phones harm children.", Instructions: "Write at least 250 words.", MinWords: 250, Minutes: 40,
		Sample: []string{"Model answer."}}}
	writing1 := ielts.Section{Title: "Sales", Writing: &ielts.WritingTask{Prompt: "The chart shows sales.", MinWords: 150, Minutes: 20,
		Chart: &ielts.Chart{Type: "bar", Title: "Sales", Categories: []string{"2020", "2021"}, Series: []ielts.ChartSeries{{Name: "Tea", Values: []float64{1, 2}}}}}}
	speaking := ielts.Section{Speaking: &ielts.SpeakingPart{Instructions: "About you", Topics: []ielts.SpeakingTopic{{Title: "Home", Questions: []string{"Where do you live?", "Do you like it?"}}}}}
	return []map[string]any{
		{"skill": "reading", "part": 1, "data": reading, "published": true},
		{"skill": "listening", "part": 1, "data": listening, "published": true},
		{"skill": "writing", "part": 1, "data": writing1, "published": true},
		{"skill": "writing", "part": 2, "data": writing, "published": true},
		{"skill": "speaking", "part": 1, "data": speaking, "published": true},
	}
}

func TestIELTS(t *testing.T) {
	st := testDB(t)
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(t.Context(), "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	// The seed migrations add the built-in Academic 1 tests; check they are
	// complete, then start from an empty library.
	var seeded int
	if err := st.Pool().QueryRow(t.Context(), `SELECT count(*) FROM ielts_sections s JOIN ielts_tests t ON t.id = s.test_id
		JOIN ielts_books b ON b.id = t.book_id WHERE b.kind = 'academic' AND b.number = 1 AND b.published AND s.published`).Scan(&seeded); err != nil || seeded != 24 {
		t.Fatalf("seeded sections: %d %v", seeded, err)
	}
	if _, err := st.Pool().Exec(t.Context(), `DELETE FROM ielts_books`); err != nil {
		t.Fatal(err)
	}
	claude := &fakeIELTSClaude{}
	fake := httptest.NewServer(claude)
	defer fake.Close()
	dict := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/colony") {
			io.WriteString(w, `[{"word":"colony","phonetic":"/ˈkɒləni/","meanings":[{"partOfSpeech":"noun","definitions":[{"definition":"A group of organisms.","example":"a bee colony"}]}]}]`) //nolint:errcheck
			return
		}
		w.WriteHeader(404)
	}))
	defer dict.Close()
	oldDict := dictionaryURL
	dictionaryURL = dict.URL + "/"
	defer func() { dictionaryURL = oldDict }()

	aiClient := ai.New("test-key", "", option.WithBaseURL(fake.URL), option.WithMaxRetries(0))
	srv := httptest.NewServer(New(st, Config{PublicURL: "https://kansas.test", InternalSecret: "s3cret", AI: aiClient, AIModel: ai.DefaultModel},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	pub := &client{t: t, base: srv.URL, http: &http.Client{}}
	ajar, _ := cookiejar.New(nil)
	adm := &client{t: t, base: srv.URL, http: &http.Client{Jar: ajar}}
	if code, _ := adm.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatalf("admin login: %d", code)
	}

	// --- Admin builds a book ---
	if code, out := adm.call("POST", "/api/admin/ielts/books", `{"kind":"academic","number":0,"title":""}`); code != 400 || out["fields"].(map[string]any)["number"] == nil {
		t.Fatalf("bad book: %d %v", code, out)
	}
	code, book := adm.call("POST", "/api/admin/ielts/books", `{"kind":"academic","number":1,"title":"Kansas IELTS 1","year":2026,"published":true}`)
	if code != 200 {
		t.Fatalf("book: %d %v", code, book)
	}
	if code, _ := adm.call("POST", "/api/admin/ielts/books", `{"kind":"academic","number":1,"title":"Again"}`); code != 400 {
		t.Fatalf("duplicate book: %d", code)
	}
	code, test := adm.call("POST", "/api/admin/ielts/tests", fmt.Sprintf(`{"bookId":%s,"number":1}`, jsonNum(book["id"])))
	if code != 200 {
		t.Fatalf("test: %d %v", code, test)
	}
	tid := jsonNum(test["id"])
	// Publishing an incomplete section is refused; saving it as a draft works.
	if code, out := adm.call("PUT", "/api/admin/ielts/tests/"+tid+"/sections/reading/2", `{"data":{"title":"Draft"},"published":true}`); code != 400 || out["fields"].(map[string]any)["paragraphs"] == nil {
		t.Fatalf("publish incomplete: %d %v", code, out)
	}
	if code, out := adm.call("PUT", "/api/admin/ielts/tests/"+tid+"/sections/reading/2", `{"data":{"title":"Draft"},"published":false}`); code != 200 || out["problems"].(map[string]any)["paragraphs"] == nil {
		t.Fatalf("save draft: %d %v", code, out)
	}
	imp, _ := json.Marshal(map[string]any{"sections": ieltsSampleSections()})
	if code, out := adm.call("POST", "/api/admin/ielts/tests/"+tid+"/import", string(imp)); code != 200 || len(out["sections"].([]any)) != 6 {
		t.Fatalf("import: %d %v", code, out)
	}

	// --- Signed out: nothing is served ---
	for _, path := range []string{"/api/ielts/library", "/api/ielts/home", "/api/ielts/vocabulary", "/api/ielts/dictionary?word=colony", "/api/ielts/media/1/audio"} {
		if code, _ := pub.call("GET", path, ""); code != 401 {
			t.Fatalf("%s signed out: %d", path, code)
		}
	}
	if code, _ := pub.call("POST", "/api/ielts/check", `{"sectionId":1,"n":1,"answer":"x"}`); code != 401 {
		t.Fatalf("check signed out: %d", code)
	}
	if code, _ := pub.call("GET", "/api/ielts/practice/academic/1/1/reading/1", ""); code != 401 {
		t.Fatalf("section signed out: %d", code)
	}

	// --- A student practises ---
	req, _ := http.NewRequest("POST", srv.URL+"/api/internal/student-session", strings.NewReader(`{"email":"ram@example.com","emailVerified":true,"sub":"g-9","name":"Ram"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Secret", "s3cret")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("student session: %v", err)
	}
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(srv.URL + "/api")
	jar.SetCookies(u, res.Cookies())
	stu := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	if code, _ := stu.call("PUT", "/api/student/phone", `{"phone":"9841000000"}`); code != 200 {
		t.Fatalf("phone: %d", code)
	}
	// --- Library, home and vocabulary ---
	code, lib := stu.call("GET", "/api/ielts/library", "")
	tests := lib["books"].([]any)[0].(map[string]any)["tests"].([]any)
	if code != 200 || len(tests[0].(map[string]any)["sections"].([]any)) != 5 { // the unpublished draft is hidden
		t.Fatalf("library: %d %v", code, lib)
	}
	code, home := stu.call("GET", "/api/ielts/home", "")
	if code != 200 || len(home["vocab"].([]any)) != 1 || len(home["passages"].([]any)) != 1 || home["listening"] == nil {
		t.Fatalf("home: %d %v", code, home)
	}
	try := home["listening"].(map[string]any)
	if try["before"] != "Room ·" || try["after"] != "Room ·" && try["after"] != "Room" {
		t.Logf("listening try: %v", try)
	}
	if code, out := stu.call("POST", "/api/ielts/check", fmt.Sprintf(`{"sectionId":%s,"n":1,"answer":"garden"}`, jsonNum(try["sectionId"]))); code != 200 || out["correct"] != true {
		t.Fatalf("check: %d %v", code, out)
	}
	if code, out := stu.call("GET", "/api/ielts/dictionary?word=Colony", ""); code != 200 || out["entry"].(map[string]any)["phonetic"] != "/ˈkɒləni/" ||
		len(out["curated"].([]any)) != 1 || len(out["contexts"].([]any)) != 1 {
		t.Fatalf("dictionary: %d %v", code, out)
	}
	if code, out := stu.call("GET", "/api/ielts/dictionary?word=zzzz", ""); code != 200 || out["entry"].(map[string]any)["notFound"] != true {
		t.Fatalf("unknown word: %d %v", code, out)
	}
	code, page := stu.call("GET", "/api/ielts/practice/academic/1/1/reading/1", "")
	if code != 200 || page["section"].(map[string]any)["data"].(map[string]any)["answers"] != nil {
		t.Fatalf("reading page must not include answers: %d %v", code, page)
	}
	if o := page["outline"].(map[string]any)["reading"].([]any); len(o) != 1 || o[0].(map[string]any)["to"] != float64(3) {
		t.Fatalf("outline: %v", page["outline"])
	}
	if code, _ := stu.call("GET", "/api/ielts/practice/academic/1/1/reading/2", ""); code != 404 {
		t.Fatalf("unpublished part: %d", code)
	}
	if code, _ := stu.call("PUT", "/api/ielts/tests/"+tid+"/answers/reading", `{"answers":{"41":"x"}}`); code != 400 {
		t.Fatalf("bad question number: %d", code)
	}
	if code, _ := stu.call("PUT", "/api/ielts/tests/"+tid+"/answers/reading", `{"answers":{"1":"5,000","2":"false","3":""}}`); code != 200 {
		t.Fatalf("save answers: %d", code)
	}
	if code, _ := stu.call("PUT", "/api/ielts/tests/"+tid+"/answers/listening", `{"answers":{"1":"garden"}}`); code != 200 {
		t.Fatalf("save listening: %d", code)
	}
	_, page = stu.call("GET", "/api/ielts/practice/academic/1/1/reading/1", "")
	if page["answers"].(map[string]any)["1"] != "5,000" {
		t.Fatalf("saved answers: %v", page["answers"])
	}
	secID := jsonNum(page["section"].(map[string]any)["id"])
	if code, out := stu.call("PUT", "/api/ielts/sections/"+secID+"/notes", `{"notes":[{"para":0,"start":2,"end":10,"note":"key","color":"green"},{"para":9,"start":0,"end":1}]}`); code != 200 || len(out["notes"].([]any)) != 1 {
		t.Fatalf("notes: %d %v", code, out)
	}
	if code, _ := stu.call("PUT", "/api/ielts/last", `{"path":"/ielts/practice/academic/1/1/reading/1","label":"Academic 1 Test 1 Reading 1"}`); code != 200 {
		t.Fatalf("last: %d", code)
	}
	if code, _ := stu.call("PUT", "/api/ielts/last", `{"path":"https://evil.example","label":"x"}`); code != 400 {
		t.Fatalf("bad last: %d", code)
	}
	if code, me := stu.call("GET", "/api/ielts/me", ""); code != 200 || me["last"].(map[string]any)["label"] != "Academic 1 Test 1 Reading 1" || len(me["attempts"].([]any)) != 1 {
		t.Fatalf("me: %d %v", code, me)
	}
	if code, out := stu.call("PUT", "/api/ielts/starred", `{"word":"Colony","definition":"a group","context":"Its colony can hold 50,000 bees.","sectionId":`+secID+`}`); code != 200 ||
		out["words"].([]any)[0].(map[string]any)["source"] != "/ielts/practice/academic/1/1/reading/1" {
		t.Fatalf("star: %d %v", code, out)
	}
	if code, out := stu.call("DELETE", "/api/ielts/starred?word=colony", ""); code != 200 || len(out["words"].([]any)) != 0 {
		t.Fatalf("unstar: %d %v", code, out)
	}

	// Writing feedback (2 per 20 minutes)
	code, wpage := stu.call("GET", "/api/ielts/practice/academic/1/1/writing/2", "")
	if code != 200 || wpage["limits"].(map[string]any)["available"] != true || wpage["draft"] != "" {
		t.Fatalf("writing page: %d %v", code, wpage)
	}
	wid := jsonNum(wpage["section"].(map[string]any)["id"])
	if code, _ := stu.call("POST", "/api/ielts/sections/"+wid+"/feedback", `{"text":"Too short."}`); code != 400 {
		t.Fatalf("short essay: %d", code)
	}
	essay := strings.Repeat("Phones are useful for children but they can also cause harm. ", 6)
	waitDone := func(id string) map[string]any {
		for i := 0; i < 50; i++ {
			_, out := stu.call("GET", "/api/ielts/feedback/"+id, "")
			if f := out["feedback"].(map[string]any); f["status"] != "scoring" {
				return f
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("feedback never finished")
		return nil
	}
	code, fb := stu.call("POST", "/api/ielts/sections/"+wid+"/feedback", `{"text":"`+essay+`"}`)
	if code != 202 {
		t.Fatalf("writing feedback: %d %v", code, fb)
	}
	f := waitDone(jsonNum(fb["feedback"].(map[string]any)["id"]))
	if f["status"] != "done" || f["band"] != 6.5 { // (6.5+7+6+6.5)/4 = 6.5; 6.3 is clamped to 6.5
		t.Fatalf("writing result: %v", f)
	}
	if !claude.sawPrompt("<answer>Phones are useful") {
		t.Fatalf("essay not in prompt")
	}
	w1 := ""
	{
		_, p := stu.call("GET", "/api/ielts/practice/academic/1/1/writing/1", "")
		w1 = jsonNum(p["section"].(map[string]any)["id"])
	}
	code, fb1 := stu.call("POST", "/api/ielts/sections/"+w1+"/feedback", `{"text":"`+essay+`"}`)
	if code != 202 {
		t.Fatalf("task 1 feedback: %d", code)
	}
	waitDone(jsonNum(fb1["feedback"].(map[string]any)["id"]))
	if !claude.sawPrompt("Tea: 2020 1, 2021 2") {
		t.Fatal("chart data not in the task 1 prompt")
	}
	if code, out := stu.call("POST", "/api/ielts/sections/"+wid+"/feedback", `{"text":"`+essay+`"}`); code != 429 {
		t.Fatalf("writing limit: %d %v", code, out)
	}

	// Speaking feedback
	_, sp := stu.call("GET", "/api/ielts/practice/academic/1/1/speaking/1", "")
	sid := jsonNum(sp["section"].(map[string]any)["id"])
	if code, _ := stu.call("POST", "/api/ielts/sections/"+sid+"/feedback", `{"responses":[{"index":5,"transcript":"hi","seconds":3}]}`); code != 400 {
		t.Fatalf("bad speaking index: %d", code)
	}
	code, fb = stu.call("POST", "/api/ielts/sections/"+sid+"/feedback", `{"responses":[{"index":0,"transcript":"I live in Bhaktapur which is an old city near Kathmandu with many temples","seconds":12}]}`)
	if code != 202 {
		t.Fatalf("speaking feedback: %d %v", code, fb)
	}
	if f := waitDone(jsonNum(fb["feedback"].(map[string]any)["id"])); f["band"] != 6.0 {
		t.Fatalf("speaking result: %v", f)
	}

	// --- Scores ---
	if code, byNum := stu.call("GET", "/api/ielts/score/academic/1/1", ""); code != 200 || jsonNum(byNum["test"].(map[string]any)["testId"]) != tid {
		t.Fatalf("score by number: %d %v", code, byNum)
	}
	if code, _ := stu.call("GET", "/api/ielts/score/general-training/1/1", ""); code != 404 {
		t.Fatalf("score for a missing test: %d", code)
	}
	code, score := stu.call("GET", "/api/ielts/tests/"+tid+"/score", "")
	if code != 200 {
		t.Fatalf("score: %d %v", code, score)
	}
	sc := score["scores"].(map[string]any)
	rd := sc["reading"].(map[string]any)
	if rd["correct"] != float64(1) || rd["wrong"] != float64(1) || rd["blank"] != float64(1) || rd["raw"] != float64(1) {
		t.Fatalf("reading score: %v", rd)
	}
	if l := sc["listening"].(map[string]any); l["correct"] != float64(1) || l["band"] != float64(9) { // 1 of 1 scales to 40/40
		t.Fatalf("listening score: %v", l)
	}
	if wr := sc["writing"].(map[string]any); wr["band"] != 6.5 {
		t.Fatalf("writing score: %v", wr)
	}
	if score["overall"] == nil {
		t.Fatalf("overall missing: %v", score)
	}

	// --- Admin AI draft ---
	code, job := adm.call("POST", "/api/admin/ielts/draft", `{"kind":"academic","skill":"speaking","part":1,"topic":"Free time"}`)
	if code != 202 {
		t.Fatalf("draft: %d %v", code, job)
	}
	jobID := job["id"].(string)
	for i := 0; i < 50; i++ {
		_, job = adm.call("GET", "/api/admin/ielts/draft/"+jobID, "")
		if job["status"] != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if job["status"] != "done" || job["problems"] != nil || job["section"].(map[string]any)["speaking"] == nil {
		t.Fatalf("draft result: %v", job)
	}
	if code, _ := adm.call("DELETE", "/api/admin/ielts/books/"+jsonNum(book["id"]), ""); code != 204 {
		t.Fatalf("delete book: %d", code)
	}
	if code, lib := stu.call("GET", "/api/ielts/library", ""); code != 200 || len(lib["books"].([]any)) != 0 {
		t.Fatalf("library after delete: %v", lib)
	}
}
