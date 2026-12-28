package canvas

import (
	"encoding/base64"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

// WebDocument limits a publisher's CSS to a document without scripts,
// navigation, file access or remote subresources. Only IR images are inlined.
func (r *Reader) WebDocument() string {
	sheet := reader.SurfaceFor(r.Preferences().Surface)
	pg, _ := r.CurrentPage()
	ch := r.IR.Chapters[pg.ChapterIndex]
	var out strings.Builder
	out.WriteString(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:"><style>`)
	// Keep the cascade deterministic across runs. The book engine supplies
	// external stylesheets as resources and inline styles on the chapter.
	for _, key := range slices.Sorted(maps.Keys(r.IR.Resources)) {
		res := r.IR.Resources[key]
		if res.MediaType == "text/css" {
			out.WriteString(strings.ReplaceAll(string(res.Data), "<", ""))
			out.WriteByte('\n')
		}
	}
	out.WriteString(strings.ReplaceAll(ch.RawCSS, "<", ""))
	fmt.Fprintf(&out, " body { background:%s!important;color:%s!important;margin:6em auto;padding:0 6vw;max-width:40em;line-height:1.8;font-size:%gpx } img{max-width:100%%}</style>", sheet.Background, sheet.PrimaryInk, r.Preferences().FontSize)
	for _, b := range ch.Blocks {
		if res, ok := r.IR.Resources[b.ImageRef]; ok && strings.HasPrefix(res.MediaType, "image/") {
			fmt.Fprintf(&out, `<img alt="%s" src="data:%s;base64,%s">`, html.EscapeString(b.Alt), html.EscapeString(res.MediaType), base64.StdEncoding.EncodeToString(res.Data))
			continue
		}
		tag := map[model.IRBlockKind]string{model.IRBlockHeading: "h2", model.IRBlockCode: "pre", model.IRBlockQuote: "blockquote"}[b.Kind]
		if tag == "" {
			tag = "p"
		}
		fmt.Fprintf(&out, "<%s>%s</%s>", tag, html.EscapeString(b.Text), tag)
	}
	return out.String()
}
