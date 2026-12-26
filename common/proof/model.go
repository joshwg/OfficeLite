// The grammar model (preview): corrections from a small open language
// model (package llm, run by package engine), merged with the rules'.
//
// The model is optional. It is used when its pack is installed (a
// folder: ModelDir; download.go fetches it when the user agrees);
// otherwise nothing here does anything. It takes about a third of a
// second a sentence, too slow for Check, which runs while a window draws. So
// Check answers at once with what is known: the rules, and the model's
// corrections for each sentence it has already read. A sentence it has
// not read is queued, and a goroutine reads the queue, newest first (what
// is on screen now), and when it has news raises the shared generation
// and calls OnModelResults, so that the windows check again and draw.
// Results are kept by sentence text, so an edit costs one sentence.
//
// Where a rule and the model mark the same characters (or both put
// something in at one place), the rule wins: the rules were scored as
// the first tier, and the model's thresholds were tuned with them on.

package proof

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"officelite/common/proof/engine"
	"officelite/common/proof/grammar"
	"officelite/common/proof/llm"
	"officelite/common/proof/spell"
)

// ModelDir is the folder of the grammar model pack: the one named by
// OFFICELITE_GRAMMAR_MODEL, else the downloaded one if it is complete
// (download.go); "" if there is none. Under go test it is "" (a pack
// installed for use would change every test's grammar), unless a test
// points it elsewhere.
var ModelDir = func() string {
	if flag.Lookup("test.v") != nil { // go test: testing.Testing, without the testing package in the program
		return ""
	}
	if dir := os.Getenv("OFFICELITE_GRAMMAR_MODEL"); dir != "" {
		return dir
	}
	return installedPack()
}

// packDir is ModelDir, looked at no more than every few seconds: Check
// and the settings page ask on every frame, and the answer is a file
// system call. The caller holds model's lock.
func packDir() string {
	if model.looked.IsZero() || time.Since(model.looked) > modelLookEvery {
		model.dir, model.looked = ModelDir(), time.Now()
	}
	return model.dir
}

// OnModelResults, when set, is called (on the model's goroutine) when
// the model has read more sentences: the program redraws its windows.
var OnModelResults func()

// sentenceModel is what reads a sentence: package llm's Checker, or a
// stand-in in tests.
type sentenceModel interface {
	CheckSentence(s string) ([]llm.Edit, error)
	Shown(e llm.Edit) bool
}

// loadModel makes the model for the pack in dir. Tests replace it.
var loadModel = func(dir string) (sentenceModel, error) {
	// More threads help it: about 0.3 s a sentence on eight.
	lm, err := engine.LoadLM(filepath.Join(dir, llm.LibDir), filepath.Join(dir, llm.ModelFile), min(max(runtime.NumCPU()/2, 1), 8), 0)
	if err != nil {
		return nil, err
	}
	sp, err := spell.New(spell.US, nil)
	if err != nil {
		return nil, err
	}
	// A misspelled word is the speller's: an edit on one is not the
	// model's to show.
	return llm.Load(dir, lm, func(w string) bool { return !sp.Correct(w) })
}

// The model's limits.
const (
	modelCacheSentences = 50000 // sentences kept; past it the cache starts again
	modelQueueSentences = 2000  // sentences waiting; past it the oldest are dropped
	modelNotifyEvery    = 150 * time.Millisecond
	modelLookEvery      = 5 * time.Second // how long a "no pack" answer is kept
	modelStaleLook      = 50              // queued sentences compared with a new one (typing)
)

var model struct {
	sync.Mutex
	started  bool
	tagger   sentenceModel // nil until loaded, or if it failed
	status   string        // for the settings page
	cache    map[string][]llm.Edit
	queued   map[string]bool
	queue    []string // the newest last
	wake     chan struct{}
	busy     bool
	manifest llm.Manifest
	epoch    int // raised by resetModel: an older modelLoop stops
	// How long the sentences took, for the settings page and the log.
	read  int
	spent time.Duration
	// packDir's last answer and when.
	dir    string
	looked time.Time
}

// ModelInstalled reports whether a grammar model pack is in place.
func ModelInstalled() bool {
	model.Lock()
	defer model.Unlock()
	return packDir() != ""
}

// ModelStatus says, for the settings page, whether the grammar model is
// in use.
func ModelStatus() string {
	if st := modelDownloadStatus(); st != "" {
		return st
	}
	model.Lock()
	defer model.Unlock()
	if model.status != "" {
		if model.read > 0 {
			return fmt.Sprintf("%s (%d sentences read, %.1f ms each)", model.status, model.read,
				float64(model.spent.Microseconds())/1000/float64(model.read))
		}
		return model.status
	}
	if packDir() == "" {
		return "not installed"
	}
	return "installed, not loaded yet"
}

// modelSentences returns the model's corrections (those likely enough
// to show) in paragraph s, from the sentences it has read, and queues
// the others. ok is false if there is no model.
func modelSentences(s string) (edits []llm.Edit, ok bool) {
	model.Lock()
	defer model.Unlock()
	if !model.started {
		dir := packDir()
		if dir == "" {
			return nil, false
		}
		model.started = true
		model.cache, model.queued = map[string][]llm.Edit{}, map[string]bool{}
		model.wake = make(chan struct{}, 1)
		model.status = "loading"
		go modelLoop(dir, model.epoch, model.wake)
	}
	if model.status != "loading" && model.tagger == nil {
		return nil, false // it failed to load
	}
	rs := []rune(s)
	added := false
	for _, sen := range llm.Sentences(s) {
		text := string(rs[sen.Start:sen.End])
		if strings.TrimSpace(text) == "" {
			continue
		}
		es, done := model.cache[text]
		if !done {
			if !model.queued[text] {
				dropStale(text)
				model.queued[text] = true
				model.queue = append(model.queue, text)
				if len(model.queue) > modelQueueSentences {
					delete(model.queued, model.queue[0])
					model.queue = model.queue[1:]
				}
				added = true
			}
			continue
		}
		for _, e := range es {
			e.Start += sen.Start
			e.End += sen.Start
			edits = append(edits, e)
		}
	}
	if added {
		select {
		case model.wake <- struct{}{}:
		default:
		}
	}
	return edits, true
}

// dropStale takes out of the queue the sentences that text grew from or
// was cut back to, among the newest few: while a sentence is typed, each
// keystroke makes a new one, and only the last is worth reading. The
// caller holds model's lock.
func dropStale(text string) {
	q := model.queue
	for k := len(q) - 1; k >= 0 && k >= len(q)-modelStaleLook; k-- {
		if old := q[k]; strings.HasPrefix(text, old) || strings.HasPrefix(old, text) {
			delete(model.queued, old)
			q = append(q[:k], q[k+1:]...)
		}
	}
	model.queue = q
}

// modelLoop loads the model, then reads the queue for as long as the
// program runs.
func modelLoop(dir string, epoch int, wake chan struct{}) {
	t0 := time.Now()
	tg, err := loadModel(dir)
	m, _ := llm.ReadManifest(dir)
	model.Lock()
	if model.epoch != epoch {
		model.Unlock()
		return
	}
	model.manifest = m
	if err != nil {
		model.status = "could not be loaded: " + err.Error()
		model.queue, model.queued = nil, map[string]bool{}
		model.Unlock()
		log.Printf("grammar model: %v", err)
		return
	}
	model.tagger = tg
	model.status = fmt.Sprintf("%s, in use", strings.TrimSpace(m.Name+" "+m.Version))
	model.Unlock()
	log.Printf("grammar model %s loaded from %s in %v", m.Name, dir, time.Since(t0).Round(time.Millisecond))
	last := time.Now()
	news := false
	burst, burstStart := 0, time.Time{} // sentences read since the queue was last empty
	for {
		model.Lock()
		if model.epoch != epoch {
			model.Unlock()
			return
		}
		if len(model.queue) == 0 {
			if burst >= 20 {
				log.Printf("grammar model: read %d sentences in %v", burst, time.Since(burstStart).Round(time.Millisecond))
			}
			burst = 0
			if news { // still busy until the windows are told
				model.Unlock()
				modelNews()
				news, last = false, time.Now()
				continue
			}
			model.busy = false
			model.Unlock()
			<-wake
			continue
		}
		model.busy = true
		text := model.queue[len(model.queue)-1]
		model.queue = model.queue[:len(model.queue)-1]
		model.Unlock()

		if burst == 0 {
			burstStart = time.Now()
		}
		burst++
		t1 := time.Now()
		all, err := checkSafely(tg, text)
		took := time.Since(t1)
		if _, crashed := err.(modelPanic); crashed {
			model.Lock()
			if model.epoch == epoch {
				model.tagger, model.status = nil, "stopped: "+err.Error()
				model.queue, model.queued = nil, map[string]bool{}
			}
			model.Unlock()
			log.Printf("grammar model: %v", err)
			modelNews() // the windows drop the model's marks
			model.Lock()
			if model.epoch == epoch {
				model.busy = false // only now, so WaitModel waits for the news
			}
			model.Unlock()
			return
		}
		var shown []llm.Edit
		for _, e := range all {
			if tg.Shown(e) {
				shown = append(shown, e)
			}
		}
		if err != nil {
			log.Printf("grammar model: %v", err)
		}
		model.Lock()
		if model.epoch != epoch {
			model.Unlock()
			return
		}
		delete(model.queued, text)
		model.read++
		model.spent += took
		if len(model.cache) >= modelCacheSentences {
			model.cache = map[string][]llm.Edit{}
		}
		model.cache[text] = shown
		model.Unlock()
		news = news || len(shown) > 0
		if news && time.Since(last) >= modelNotifyEvery {
			modelNews()
			news, last = false, time.Now()
		}
	}
}

// modelPanic is a panic in the model, as an error.
type modelPanic struct{ v any }

func (p modelPanic) Error() string { return fmt.Sprintf("the model failed: %v", p.v) }

// checkSafely reads one sentence. A panic in the model (native code
// through purego, or a damaged pack) stops the model, not the program,
// which has documents open.
func checkSafely(tg sentenceModel, text string) (es []llm.Edit, err error) {
	defer func() {
		if r := recover(); r != nil {
			es, err = nil, modelPanic{r}
		}
	}()
	return tg.CheckSentence(text)
}

// modelNews tells the windows that the model has more to show.
func modelNews() {
	shared.Lock()
	shared.gen++
	shared.Unlock()
	if f := OnModelResults; f != nil {
		f()
	}
}

// WaitModel returns when the model has read every sentence queued, or
// after timeout: for tests and the evaluation tool.
func WaitModel(timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		model.Lock()
		idle := !model.started || (model.status != "loading" && len(model.queue) == 0 && !model.busy)
		model.Unlock()
		if idle {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return false
}

// resetModel forgets the model, for tests.
func resetModel() {
	model.Lock()
	defer model.Unlock()
	if model.wake != nil {
		close(model.wake) // an old modelLoop waiting wakes, sees the epoch and stops
	}
	model.epoch++
	model.wake = nil
	model.started, model.tagger, model.status = false, nil, ""
	model.cache, model.queued, model.queue, model.busy = nil, nil, nil, false
	model.read, model.spent = 0, 0
	model.dir, model.looked = "", time.Time{}
}

// modelKinds are the kinds of mistake the model reports, with what the
// settings page and the menu say about them. A kind turned off is in
// Options.RulesOff as "model:" and its name.
var modelKinds = []struct{ kind, title, about string }{
	{"grammar", "Grammar", "a mistake the grammar model found"},
}

// ModelRules are the grammar model's kinds of mistake as rules, for the
// settings page, when the model is installed.
func ModelRules() []*grammar.Rule {
	model.Lock()
	dir := packDir()
	model.Unlock()
	if dir == "" {
		return nil
	}
	var out []*grammar.Rule
	for _, k := range modelKinds {
		out = append(out, &grammar.Rule{Name: "model:" + k.kind, Title: k.title + " (model)", Group: "Grammar model", About: k.about})
	}
	return out
}

// modelIssues returns the model's corrections in paragraph s as grammar
// issues, leaving out any kind turned off and any that clashes with a
// rule's issue in ruled (both marking a character, or both putting
// something in at one place) or with an earlier model issue.
func (c *Checker) modelIssues(s string, ruled []grammar.Issue) []grammar.Issue {
	edits, ok := modelSentences(s)
	if !ok || len(edits) == 0 {
		return nil
	}
	rs := []rune(s)
	var out []grammar.Issue
	clash := func(a, b int, list []grammar.Issue) bool {
		return slices.ContainsFunc(list, func(r grammar.Issue) bool { return a < r.End && r.Start < b || a == r.Start })
	}
	for _, e := range edits {
		if c.modelOff["model:"+e.Kind] || clash(e.Start, e.End, ruled) {
			continue
		}
		is, ok := shownEdit(rs, e)
		if !ok || clash(is.Start, is.End, ruled) || clash(is.Start, is.End, out) {
			continue
		}
		out = append(out, is)
	}
	return out
}

// shownEdit makes a model correction into an issue a reader can see and
// take: something to put in, or a word to delete, takes in the word
// before it (or, at the start, the word after), so that the underline
// covers a word and the correction is what the words become.
func shownEdit(rs []rune, e llm.Edit) (grammar.Issue, bool) {
	title := ""
	for _, k := range modelKinds {
		if k.kind == e.Kind {
			title = k.title
		}
	}
	if title == "" {
		return grammar.Issue{}, false
	}
	is := grammar.Issue{Start: e.Start, End: e.End, Rule: "model:" + e.Kind, Suggestions: []string{e.Suggestion}}
	pct := fmt.Sprintf(" (grammar model, %.0f%% sure)", 100*e.Prob)
	title += " (model)"
	wordBefore := func(at int) int {
		k := at
		for k > 0 && !unicode.IsSpace(rs[k-1]) {
			k--
		}
		return k
	}
	switch {
	case e.Start == e.End: // put something in
		ws := wordBefore(e.Start)
		if ws == e.Start {
			return grammar.Issue{}, false
		}
		is.Start = ws
		is.Suggestions = []string{string(rs[ws:e.Start]) + e.Suggestion}
		is.Title = "Add “" + strings.TrimSpace(e.Suggestion) + "” (model)"
		is.Message = "A word may be missing: “" + strings.TrimSpace(e.Suggestion) + "” after “" + string(rs[ws:e.Start]) + "”" + pct + "."
	case e.Suggestion == "": // delete a word, with a space
		word := strings.TrimSpace(string(rs[e.Start:e.End]))
		is.Title = "Delete “" + word + "” (model)"
		is.Message = "“" + word + "” may not belong here" + pct + "."
		if e.Start > 0 && rs[e.Start] == ' ' { // the space before went with it
			ws := wordBefore(e.Start)
			if ws == e.Start {
				return grammar.Issue{}, false
			}
			is.Start = ws
			is.Suggestions = []string{string(rs[ws:e.Start])}
		} else { // the space after: take in the next word
			we := e.End
			for we < len(rs) && !unicode.IsSpace(rs[we]) {
				we++
			}
			if we == e.End {
				return grammar.Issue{}, false
			}
			is.End = we
			next := string(rs[e.End:we])
			if r, _ := utf8.DecodeRuneInString(word); unicode.IsUpper(r) {
				f, size := utf8.DecodeRuneInString(next)
				next = string(unicode.ToUpper(f)) + next[size:]
			}
			is.Suggestions = []string{next}
		}
	default:
		old := string(rs[e.Start:e.End])
		is.Title = title
		is.Message = "“" + e.Suggestion + "” may be meant for “" + old + "”" + pct + "."
	}
	return is, true
}
