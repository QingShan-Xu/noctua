package knowledge

import (
	"context"
	"errors"
	"html"
	"strings"
)

type Flashcard struct {
	Front, Back string
	Tags        []string
}

func Flashcards(d Document) []Flashcard {
	var cards []Flashcard
	for _, a := range d.notes() {
		front, back := a.SelectedText, a.NoteMarkdown
		if front == "" {
			front, back = back, ""
		}
		if front == "" {
			continue
		}
		if back == "" {
			back = d.Book.Title
		}
		cards = append(cards, Flashcard{front, back, a.Tags})
	}
	return cards
}

func field(s string) string {
	return strings.NewReplacer("\r\n", "<br>", "\n", "<br>", "\r", "<br>", "\t", "&#9;").Replace(html.EscapeString(s))
}

func ankiTags(tags []string) string { return strings.ReplaceAll(hashtags(tags), "#", "") }

// ExportAnkiTSV uses Anki's HTML import mode so newlines and tabs round-trip.
func ExportAnkiTSV(cards []Flashcard) []byte {
	var b strings.Builder
	b.WriteString("#separator:tab\n#html:true\n#tags column:3\n")
	for _, card := range cards {
		b.WriteString(field(card.Front) + "\t" + field(card.Back) + "\t" + ankiTags(card.Tags) + "\n")
	}
	return []byte(b.String())
}

// PushAnki implements AnkiConnect v6 addNotes, including per-note failures.
func (e Endpoint) PushAnki(ctx context.Context, deck string, cards []Flashcard) ([]int64, error) {
	if len(cards) == 0 {
		return nil, nil
	}
	if deck == "" {
		deck = "Default"
	}
	notes := make([]map[string]any, 0, len(cards))
	for _, card := range cards {
		notes = append(notes, map[string]any{"deckName": deck, "modelName": "Basic", "fields": map[string]string{"Front": field(card.Front), "Back": field(card.Back)}, "tags": strings.Fields(ankiTags(card.Tags))})
	}
	body := map[string]any{"action": "addNotes", "version": 6, "params": map[string]any{"notes": notes}}
	if e.APIKey != "" {
		body["key"] = e.APIKey
	}
	var response struct {
		Result []*int64
		Error  *string
	}
	if err := e.push(ctx, "POST", "", nil, body, &response); err != nil {
		return nil, err
	}
	if response.Error != nil || len(response.Result) != len(notes) {
		return nil, errors.New("AnkiConnect rejected addNotes")
	}
	ids := make([]int64, len(notes))
	var err error
	for i, id := range response.Result {
		if id == nil {
			err = errors.New("AnkiConnect rejected one or more notes")
			continue
		}
		ids[i] = *id
	}
	return ids, err
}
