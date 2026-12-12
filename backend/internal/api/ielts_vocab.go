package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// dictionaryURL is the free dictionary used for words our passages don't
// define. Only the word is sent. A variable so tests can use a fake.
var (
	dictionaryURL    = "https://api.dictionaryapi.dev/api/v2/entries/en/"
	dictionaryClient = &http.Client{Timeout: 6 * time.Second}
	wordRe           = regexp.MustCompile(`^[a-z][a-z'-]{0,39}$`)
)

type dictDefinition struct {
	Definition string `json:"definition"`
	Example    string `json:"example,omitempty"`
}

type dictMeaning struct {
	PartOfSpeech string           `json:"partOfSpeech"`
	Definitions  []dictDefinition `json:"definitions"`
}

type dictEntry struct {
	Word     string        `json:"word"`
	Phonetic string        `json:"phonetic,omitempty"`
	Meanings []dictMeaning `json:"meanings"`
	NotFound bool          `json:"notFound,omitempty"`
}

type wordContext struct {
	Sentence   string `json:"sentence"`
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
	SectionID  int64  `json:"sectionId"`
}

type curatedDef struct {
	Word       string `json:"word"`
	Definition string `json:"definition"`
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
	SectionID  int64  `json:"sectionId"`
}

func cleanWord(w string) (string, bool) {
	w = strings.ToLower(strings.Trim(strings.TrimSpace(w), `.,;:!?"'()[]“”‘’`))
	w = strings.ReplaceAll(w, "’", "'")
	return w, wordRe.MatchString(w)
}

// stems are forms to try when a word isn't in the dictionary as written.
func stems(w string) []string {
	out := []string{w}
	add := func(s string) {
		if len(s) >= 3 {
			out = append(out, s)
		}
	}
	switch {
	case strings.HasSuffix(w, "ies"), strings.HasSuffix(w, "ied"):
		add(w[:len(w)-3] + "y")
	case strings.HasSuffix(w, "ing"):
		add(w[:len(w)-3])
		add(w[:len(w)-3] + "e")
	case strings.HasSuffix(w, "ed"):
		add(w[:len(w)-2])
		add(w[:len(w)-1])
	case strings.HasSuffix(w, "es"):
		add(w[:len(w)-2])
		add(w[:len(w)-1])
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		add(w[:len(w)-1])
	}
	return out
}

// lookupWord returns a dictionary entry, from the cache when possible.
func (s *Server) lookupWord(ctx context.Context, word string) dictEntry {
	for i, w := range stems(word) {
		if i > 2 {
			break
		}
		e, err := s.fetchWord(ctx, w)
		if err != nil {
			s.log.Warn("dictionary lookup", "err", err)
			return dictEntry{Word: word, NotFound: true}
		}
		if !e.NotFound {
			return e
		}
	}
	return dictEntry{Word: word, NotFound: true}
}

func (s *Server) fetchWord(ctx context.Context, word string) (dictEntry, error) {
	var e dictEntry
	if raw, err := s.store.GetIELTSDictionary(ctx, word); err == nil {
		return e, json.Unmarshal(raw, &e)
	} else if !errors.Is(err, store.ErrNotFound) {
		return e, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dictionaryURL+url.PathEscape(word), nil)
	if err != nil {
		return e, err
	}
	req.Header.Set("User-Agent", "kansas-ielts/1.0")
	res, err := dictionaryClient.Do(req)
	if err != nil {
		return e, err
	}
	defer res.Body.Close()
	e.Word = word
	switch res.StatusCode {
	case http.StatusOK:
		var raw []struct {
			Word      string `json:"word"`
			Phonetic  string `json:"phonetic"`
			Phonetics []struct {
				Text string `json:"text"`
			} `json:"phonetics"`
			Meanings []struct {
				PartOfSpeech string `json:"partOfSpeech"`
				Definitions  []struct {
					Definition string `json:"definition"`
					Example    string `json:"example"`
				} `json:"definitions"`
			} `json:"meanings"`
		}
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&raw); err != nil {
			return e, fmt.Errorf("decode dictionary: %w", err)
		}
		for _, r := range raw {
			if e.Phonetic == "" {
				e.Phonetic = r.Phonetic
				for _, p := range r.Phonetics {
					if e.Phonetic == "" && p.Text != "" {
						e.Phonetic = p.Text
					}
				}
			}
			for _, m := range r.Meanings {
				if len(e.Meanings) == 4 {
					break
				}
				dm := dictMeaning{PartOfSpeech: m.PartOfSpeech}
				for _, d := range m.Definitions {
					if len(dm.Definitions) == 3 {
						break
					}
					dm.Definitions = append(dm.Definitions, dictDefinition{clip(d.Definition, 400), clip(d.Example, 300)})
				}
				if len(dm.Definitions) > 0 {
					e.Meanings = append(e.Meanings, dm)
				}
			}
		}
		e.NotFound = len(e.Meanings) == 0
	case http.StatusNotFound:
		e.NotFound = true
	default:
		return e, fmt.Errorf("dictionary status %d", res.StatusCode)
	}
	raw, _ := json.Marshal(e)
	if err := s.store.SaveIELTSDictionary(ctx, word, raw); err != nil {
		s.log.Error("cache dictionary", "err", err)
	}
	return e, nil
}

// passageMatches finds our own definitions of a word and sentences that use it.
func (s *Server) passageMatches(ctx context.Context, word string, limit int) ([]curatedDef, []wordContext, error) {
	reading, err := s.store.ListPublishedIELTSSections(ctx, "reading")
	if err != nil {
		return nil, nil, err
	}
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(word))
	curated, contexts := []curatedDef{}, []wordContext{}
	for _, sec := range reading {
		for _, v := range sec.Data.Vocab {
			if strings.EqualFold(v.Word, word) {
				curated = append(curated, curatedDef{v.Word, v.Definition, sectionPath(sec), sectionName(sec), sec.ID})
			}
		}
		if len(contexts) >= limit {
			continue
		}
		for _, p := range sec.Data.Paragraphs {
			for _, sn := range sentences(p.Text) {
				if len(contexts) < limit && re.MatchString(sn) {
					contexts = append(contexts, wordContext{sn, sectionPath(sec), sectionName(sec), sec.ID})
				}
			}
		}
	}
	return curated, contexts, nil
}

func (s *Server) ieltsDictionary(w http.ResponseWriter, r *http.Request) {
	word, ok := cleanWord(r.URL.Query().Get("word"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a single English word."})
		return
	}
	curated, contexts, err := s.passageMatches(r.Context(), word, 8)
	if err != nil {
		s.serverError(w, "ielts vocab", err)
		return
	}
	entry := s.lookupWord(r.Context(), word)
	writeJSON(w, http.StatusOK, map[string]any{"word": word, "entry": entry, "curated": curated, "contexts": contexts})
}

// ieltsVocabulary lists the words our passages define, for browsing.
func (s *Server) ieltsVocabulary(w http.ResponseWriter, r *http.Request) {
	reading, err := s.store.ListPublishedIELTSSections(r.Context(), "reading")
	if err != nil {
		s.serverError(w, "ielts vocab", err)
		return
	}
	out := []vocabCard{}
	for _, sec := range reading {
		for _, v := range sec.Data.Vocab {
			out = append(out, vocabCard{v.Word, v.Definition, contextFor(sec, v.Word), sectionPath(sec), sectionName(sec)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Word) < strings.ToLower(out[j].Word) })
	w.Header().Set("Cache-Control", "private, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{"words": out})
}

func (s *Server) ieltsStarred(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListIELTSStarred(r.Context(), currentStudent(r).ID)
	if err != nil {
		s.serverError(w, "ielts starred", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"words": items})
}

func (s *Server) ieltsStar(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Word       string `json:"word"`
		Definition string `json:"definition"`
		Context    string `json:"context"`
		SectionID  *int64 `json:"sectionId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	word, ok := cleanWord(req.Word)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a single English word."})
		return
	}
	if req.SectionID != nil {
		if sec, err := s.store.GetIELTSSectionByID(r.Context(), *req.SectionID); err != nil || !sec.Published {
			req.SectionID = nil
		}
	}
	err := s.store.StarIELTSWord(r.Context(), currentStudent(r).ID, store.IELTSStarred{Word: word, Definition: clip(req.Definition, 500),
		Context: clip(req.Context, 600), SectionID: req.SectionID})
	if err != nil {
		s.serverError(w, "star word", err)
		return
	}
	s.ieltsStarred(w, r)
}

func (s *Server) ieltsUnstar(w http.ResponseWriter, r *http.Request) {
	word, ok := cleanWord(r.URL.Query().Get("word"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a single English word."})
		return
	}
	if err := s.store.UnstarIELTSWord(r.Context(), currentStudent(r).ID, word); err != nil {
		s.serverError(w, "unstar word", err)
		return
	}
	s.ieltsStarred(w, r)
}
