package assist

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/model"
)

func TestSpoilerBoundaryOnWire(t *testing.T) {
	const sentinel = "FUTURE_ONLY_97"
	chapters := []model.IRChapter{
		{Index: 3, Title: sentinel, Href: sentinel, Blocks: []model.IRBlock{{Text: "lamp lamp lamp " + sentinel}}},
		{Index: 1, Blocks: []model.IRBlock{{Text: "First page."}}},
		{Index: 2, Href: "ch2", Blocks: []model.IRBlock{{Text: "夜。"}, {Text: "A lamp burns."}}},
	}
	passages := BuildSpoilerFreeContext(chapters, 2, "lamp", 1)
	if len(passages) != 1 || passages[0].Text != "A lamp burns." || passages[0].Locator.CharOffset != 3 || passages[0].Score <= 0 {
		t.Fatal(passages)
	}
	if got := BuildSpoilerFreeContext(chapters, -1, "lamp", 30); len(got) > 0 {
		t.Fatal(got)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, err := io.ReadAll(r.Body)
		if err != nil || bytes.Contains(raw, []byte(sentinel)) || !bytes.Contains(raw, []byte("A lamp burns.")) {
			t.Error("incorrect spoiler boundary")
		}
		answer := "The lamp is lit. [1]"
		if bytes.Contains(raw, []byte("chronological order")) {
			answer = "First [3], then [1], back to [3]."
		}
		if bytes.Contains(raw, []byte("first_appearance_chapter")) {
			answer = `{"characters":[{"name":"reader","first_appearance_chapter":1},{"name":"future","first_appearance_chapter":3}],"outline":[{"chapter_index":2,"text":"lit"},{"chapter_index":3,"text":"later"}]}`
		}
		if bytes.Contains(raw, []byte("invalid reference")) {
			answer = "Claim [999]"
		}
		json.NewEncoder(w).Encode(object{"message": object{"content": answer}})
	}))
	defer server.Close()
	req := ReaderRequest{Client: ChatClient{BaseURL: server.URL, Model: "test"}, Chapters: chapters, CurrentChapterIndex: 2, Selection: "lamp", Query: "Where is the lamp?"}
	ctx := t.Context()
	answer, err := AskBook(ctx, req)
	if err != nil || len(answer.Citations) != 1 || answer.Citations[0].ChapterIndex != 2 || answer.Citations[0].ChapterHref != "ch2" || answer.Citations[0].Quote.Exact != "A lamp burns." {
		t.Fatal(answer, err)
	}
	if recap, err := Recap(ctx, req); err != nil || recap.Text != "First [1], then [2], back to [1]." || len(recap.Citations) != 2 || recap.Citations[0].CharOffset != 3 {
		t.Fatal(recap, err)
	}
	if _, err := MarginGloss(ctx, req); err != nil {
		t.Fatal(err)
	}
	cards, outline, err := ExtractCharactersAndOutline(ctx, req)
	if err != nil || len(cards) != 1 || cards[0].Name != "reader" || len(outline) != 1 || outline[0] != "lit" {
		t.Fatal(cards, outline, err)
	}
	req.Selection = sentinel
	if _, err := MarginGloss(ctx, req); err == nil || calls.Load() != 4 {
		t.Fatal("sent an unavailable selection")
	}
	req.Query = "invalid reference"
	if _, err := AskBook(ctx, req); err == nil {
		t.Fatal("accepted an invented locator")
	}
}

func TestChatProviders(t *testing.T) {
	cases := []struct {
		provider                          Provider
		path, header, key, normal, stream string
	}{
		{OpenAI, "/v1/chat/completions", "Authorization", "Bearer fixture", `{"choices":[{"message":{"content":"hello"}}]}`, `data: {"choices":[{"delta":{"content":"he"}}]}

data: {"choices":[{"delta":{"content":"llo"}}]}

data: [DONE]

`},
		{Ollama, "/api/chat", "Authorization", "Bearer fixture", `{"message":{"content":"hello"}}`, `{"message":{"content":"he"}}
{"message":{"content":"llo"},"done":true}
`},
		{Anthropic, "/v1/messages", "x-api-key", "fixture", `{"content":[{"type":"text","text":"hello"}]}`, `event: message_start
data: {"type":"message_start","message":{"role":"assistant","content":[]}}

event: content_block_delta
data: {"type":"content_block_delta","delta":{"text":"he"}}

data: {"type":"content_block_delta","delta":{"text":"llo"}}

data: {"type":"message_stop"}

`},
		{Gemini, "/v1beta/models/test:generateContent", "x-goog-api-key", "fixture", `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`, `data: {"candidates":[{"content":{"parts":[{"text":"he"}]}}]}

data: {"candidates":[{"content":{"parts":[{"text":"llo"}]},"finishReason":"STOP"}]}

`},
	}
	for _, tc := range cases {
		t.Run(string(tc.provider), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var p struct {
					Model, System     string
					SystemInstruction struct{ Parts []part }
					Messages          []struct{ Role, Content string }
					Contents          []struct {
						Role  string
						Parts []part
					}
					MaxTokens int `json:"max_tokens"`
					Stream    bool
				}
				if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
					t.Error(err)
					return
				}
				path := tc.path
				switch tc.provider {
				case Gemini:
					if len(p.SystemInstruction.Parts) != 1 || p.SystemInstruction.Parts[0].Text != "guard" || len(p.Contents) != 1 || p.Contents[0].Role != "user" || p.Contents[0].Parts[0].Text != "hi" {
						t.Error("wrong Gemini payload")
					}
					if r.URL.Query().Get("alt") == "sse" {
						path = "/v1beta/models/test:streamGenerateContent"
						p.Stream = true
					}
				case Anthropic:
					if p.System != "guard" || len(p.Messages) != 1 || p.Messages[0].Content != "hi" || p.MaxTokens <= 0 || r.Header.Get("anthropic-version") == "" {
						t.Error("wrong Anthropic payload")
					}
				default:
					if p.Model != "test" || len(p.Messages) != 2 || p.Messages[0].Role != "system" || p.Messages[1].Content != "hi" {
						t.Error("wrong chat messages")
					}
				}
				if r.Method != "POST" || r.URL.Path != path || r.Header.Get(tc.header) != tc.key {
					t.Error("incorrect route or authentication")
				}
				if p.Stream {
					io.WriteString(w, tc.stream)
				} else {
					io.WriteString(w, tc.normal)
				}
			}))
			defer srv.Close()
			c := ChatClient{Provider: tc.provider, Model: "test", BaseURL: srv.URL, APIKey: "fixture"}
			messages := []Message{{Role: "system", Content: "guard"}, {Role: "user", Content: "hi"}}
			if out, err := c.Chat(t.Context(), messages, nil); err != nil || out != "hello" {
				t.Fatal(out, err)
			}
			var pieces []string
			out, err := c.Chat(t.Context(), messages, func(s string) error { pieces = append(pieces, s); return nil })
			if err != nil || out != "hello" || strings.Join(pieces, "/") != "he/llo" {
				t.Fatal(out, pieces, err)
			}
			stop := errors.New("stop")
			if _, err = c.Chat(t.Context(), messages, func(string) error { return stop }); !errors.Is(err, stop) {
				t.Fatal("ignored consumer cancellation")
			}
		})
	}
}

func TestSentenceOffsets(t *testing.T) {
	text := "  风起了。 “走吧！”\nDr. A paid 3.14. Ready?!   晚安"
	sentences := SplitSentences(text)
	want := []string{"风起了。", "“走吧！”", "Dr. A paid 3.14.", "Ready?!", "晚安"}
	if len(sentences) != len(want) {
		t.Fatal(sentences)
	}
	for i, s := range sentences {
		if s.Text != want[i] || string([]rune(text)[s.Start:s.End]) != s.Text {
			t.Fatal(i, s)
		}
	}
}

func TestTTSAndVision(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/v1/audio/speech":
			if !bytes.Contains(data, []byte(`"input":"hello"`)) || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Error("bad speech request")
			}
		case "/bridge":
			if !bytes.Contains(data, []byte(`"text":"hello"`)) {
				t.Error("bad bridge request")
			}
		case "/api/chat":
			if !bytes.Contains(data, []byte(`"images":["iVBORw0KGgo="`)) {
				t.Error("missing image")
			}
			io.WriteString(w, `{"message":{"content":"sign"}}`)
			return
		default:
			t.Error(r.URL.Path)
		}
		io.WriteString(w, "audio")
	}))
	defer srv.Close()
	for _, engine := range []TTSEngine{OpenAITTSEngine{BaseURL: srv.URL, APIKey: "fixture", Model: "test", Voice: "test"}, CustomHTTPTTS{URL: srv.URL + "/bridge"}} {
		stream, err := engine.Synthesize(t.Context(), "hello")
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		stream.Close()
		if err != nil || string(data) != "audio" {
			t.Fatal(err)
		}
	}
	var vision OCREngine = VisionLLMOCR{ChatClient{BaseURL: srv.URL, Model: "test"}}
	if text, err := vision.Recognize(t.Context(), []byte("\x89PNG\r\n\x1a\n")); err != nil || text != "sign" {
		t.Fatal(text, err)
	}
}

func TestStarDict(t *testing.T) {
	for _, compressed := range []bool{false, true} {
		base := filepath.Join(t.TempDir(), "words")
		var index, data bytes.Buffer
		for _, record := range [][2]string{{"bird", "winged animal"}, {"Moon", "natural satellite"}} {
			index.WriteString(record[0] + "\x00")
			binary.Write(&index, binary.BigEndian, uint32(data.Len()))
			binary.Write(&index, binary.BigEndian, uint32(len(record[1])))
			data.WriteString(record[1])
		}
		info := fmt.Sprintf("StarDict's dict ifo file\nversion=2.4.2\nbookname=words\nwordcount=2\nidxfilesize=%d\nsametypesequence=m\n", index.Len())
		write := func(ext string, data []byte) {
			if err := os.WriteFile(base+ext, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		write(".ifo", []byte(info))
		write(".idx", index.Bytes())
		if compressed {
			var buf bytes.Buffer
			z := gzip.NewWriter(&buf)
			z.Write(data.Bytes())
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			write(".dict.dz", buf.Bytes())
		} else {
			write(".dict", data.Bytes())
		}
		d, err := OpenStarDict(base + ".ifo")
		if err != nil {
			t.Fatal(err)
		}
		if out, err := d.Lookup("moon"); err != nil || out != "natural satellite" {
			t.Fatal(out, err)
		}
		if _, err := d.Lookup("absent"); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		write(".idx", index.Bytes()[:3])
		if _, err := OpenStarDict(base + ".ifo"); err == nil {
			t.Fatal("truncated index accepted")
		}
	}
}

func TestSM2(t *testing.T) {
	var card VocabularyCard
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	for i, days := range []int{1, 6, 15} {
		var err error
		card, err = card.Review(4, now)
		if err != nil || card.IntervalDays != days || card.Repetitions != i+1 || !card.Due.Equal(now.AddDate(0, 0, days)) {
			t.Fatal(card, err)
		}
		now = card.Due
	}
	for range 4 {
		card, _ = card.Review(0, now)
	}
	if card.Repetitions != 0 || card.IntervalDays != 1 || card.Ease != 1.3 {
		t.Fatal(card)
	}
	if _, err := card.Review(6, now); err == nil {
		t.Fatal("invalid grade accepted")
	}
}

func TestTesseractProcess(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("fixture requires a POSIX shell")
	}
	tool := filepath.Join(t.TempDir(), "ocr-fixture")
	script := "#!" + shell + "\n" + `[ "$1 $2 $3 $4" = "stdin stdout -l eng" ] || exit 1
read -r payload
[ "$payload" = "fixture" ] || exit 1
printf 'recognized\n'
`
	if err := os.WriteFile(tool, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var engine OCREngine = TesseractOCR{Executable: tool, Language: "eng"}
	got, err := engine.Recognize(t.Context(), []byte("fixture\n"))
	if err != nil || got != "recognized" {
		t.Fatal(got, err)
	}
}

func TestChatRejectsRedirectsAndPartialStreams(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			http.Redirect(w, r, "/untrusted", http.StatusTemporaryRedirect)
		case "/v1/chat/completions":
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"unfinished"}}]}`)
		default:
			t.Error("followed redirect with request body")
		}
	}))
	defer server.Close()
	c := ChatClient{BaseURL: server.URL, Model: "test", APIKey: "fixture"}
	messages := []Message{{Role: "user", Content: "sample"}}
	if _, err := c.Chat(t.Context(), messages, nil); err == nil {
		t.Fatal("redirect accepted")
	}
	c.Provider = OpenAI
	if _, err := c.Chat(t.Context(), messages, func(string) error { return nil }); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("accepted incomplete answer", err)
	}
}
