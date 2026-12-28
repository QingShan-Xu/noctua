package assist

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
)

type Sentence struct {
	Text       string
	Start, End int // half-open rune offsets in the original text
}

func SplitSentences(s string) []Sentence {
	runes := []rune(s)
	var result []Sentence
	start := 0
	emit := func(end int) {
		left, right := start, end
		for left < right && unicode.IsSpace(runes[left]) {
			left++
		}
		for right > left && unicode.IsSpace(runes[right-1]) {
			right--
		}
		if left < right {
			result = append(result, Sentence{string(runes[left:right]), left, right})
		}
		start = end
	}
	const stops = "。！？!?…."
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\n' || runes[i] == '\r' {
			emit(i + 1)
			continue
		}
		if !strings.ContainsRune(stops, runes[i]) {
			continue
		}
		if runes[i] == '.' {
			if i > 0 && i+1 < len(runes) && unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1]) {
				continue
			}
			if i+1 < len(runes) && unicode.IsLetter(runes[i+1]) && runes[i+1] < 128 {
				continue
			}
			word := i
			for word > start && unicode.IsLetter(runes[word-1]) {
				word--
			}
			switch strings.ToLower(string(runes[word:i])) {
			case "mr", "ms", "mrs", "dr", "prof", "sr", "jr":
				continue
			}
		}
		for i+1 < len(runes) && strings.ContainsRune(stops+"”’」』】）)]\"'", runes[i+1]) {
			i++
		}
		emit(i + 1)
	}
	emit(len(runes))
	return result
}

// TTSEngine returns a stream in the configured output format. The caller
// owns the stream and closes it when playback ends or is interrupted.
type TTSEngine interface {
	Synthesize(context.Context, string) (io.ReadCloser, error)
}

type OpenAITTSEngine struct {
	BaseURL, Model, Voice, Format string
	APIKey                        string `json:"-"`
	Transport                     http.RoundTripper
}

func (e OpenAITTSEngine) Synthesize(ctx context.Context, text string) (io.ReadCloser, error) {
	if e.Model == "" || e.Voice == "" || strings.TrimSpace(text) == "" {
		return nil, errors.New("missing TTS model, voice or text")
	}
	body := object{"model": e.Model, "voice": e.Voice, "input": text}
	if e.Format != "" {
		body["response_format"] = e.Format
	}
	return CustomHTTPTTS{URL: strings.TrimRight(e.BaseURL, "/") + "/v1/audio/speech", APIKey: e.APIKey, Transport: e.Transport, Payload: func(string) any { return body }}.Synthesize(ctx, text)
}

// CustomHTTPTTS targets local bridges that return audio directly.
// Payload can adapt the default {"text": ...} to a bridge-specific JSON schema.
type CustomHTTPTTS struct {
	URL       string
	APIKey    string `json:"-"`
	Transport http.RoundTripper
	Payload   func(string) any `json:"-"`
}

func (e CustomHTTPTTS) Synthesize(ctx context.Context, text string) (io.ReadCloser, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("empty TTS input")
	}
	var body any = object{"text": text}
	if e.Payload != nil {
		body = e.Payload(text)
	}
	headers := map[string]string{}
	if e.APIKey != "" {
		headers["Authorization"] = "Bearer " + e.APIKey
	}
	return post(ctx, e.Transport, e.URL, headers, body)
}
