package app

import (
	"context"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestHistoryWhitespacePreservesOriginalContent(t *testing.T) {
	previousTrusted := inputTrusted
	inputTrusted = func() bool { return true }
	t.Cleanup(func() { inputTrusted = previousTrusted })

	for _, test := range []struct {
		name    string
		payload clipboard.Payload
		row     string
		blank   bool
	}{
		{name: "plain whitespace", payload: clipboard.Payload{Text: " \t\r\n"}, row: "␠␉␍␊", blank: true},
		{name: "html whitespace", payload: clipboard.Payload{Text: "\t", HTML: "<span>\t</span>"}, row: "␉", blank: true},
		{name: "rtf whitespace", payload: clipboard.Payload{Text: "\r\n", RTF: `{\rtf1\ansi \par}`}, row: "␍␊", blank: true},
		{name: "padded plain text", payload: clipboard.Payload{Text: " \tbody\t \n"}, row: "body"},
		{name: "padded html text", payload: clipboard.Payload{Text: " \tbody\t \n", HTML: "<pre> \tbody\t \n</pre>"}, row: "body"},
		{name: "padded rtf text", payload: clipboard.Payload{Text: " \tbody\t \n", RTF: `{\rtf1\ansi  \tab body\tab \par}`}, row: "body"},
	} {
		t.Run(test.name, func(t *testing.T) {
			model, db := actionModel(t)
			writer := &recordingWriter{}
			model.runtime.service = &clipboard.Service{DB: db, Images: model.runtime.images, Writer: writer}
			ctx := context.Background()
			id, captured, err := model.runtime.service.Capture(ctx, test.payload, clipboard.SourceApp{})
			if err != nil || !captured {
				t.Fatalf("capture changed=%t err=%v", captured, err)
			}
			page, err := model.List(ctx, presentation.HistoryQuery{Filter: "text", Limit: 10})
			if err != nil || page.Total != 1 || len(page.Items) != 1 {
				t.Fatalf("list total=%d items=%d err=%v", page.Total, len(page.Items), err)
			}
			rows := presentation.HistoryRows(page.Items)
			if rows[0].ID != id || rows[0].Title != test.row || rows[0].Preview != "" || !rows[0].CanDelete {
				t.Fatal("history row lost its readable title or ordinary delete policy")
			}

			preview, err := model.Preview(ctx, id)
			if err != nil || !preview.Enabled || preview.Text != test.payload.Text {
				t.Fatalf("preview changed the original fallback, err=%v", err)
			}
			wantTitle := i18n.T(i18n.PreviewTitleText)
			wantRich, wantFormat := test.payload.HTML, "html"
			if wantRich == "" {
				wantRich, wantFormat = test.payload.RTF, "rtf"
			}
			if wantRich == "" {
				wantFormat = ""
			}
			if test.blank {
				wantTitle = test.row
				wantRich, wantFormat = "", ""
			}
			if preview.Title != wantTitle || preview.RichText != wantRich || preview.RichFormat != wantFormat {
				t.Fatal("preview lost its visible whitespace title or changed ordinary rich text")
			}

			drag, err := model.Drag(ctx, id)
			if err != nil || drag.Text != test.payload.Text || drag.HTML != test.payload.HTML || drag.RTF != test.payload.RTF || drag.URL != "" {
				t.Fatalf("drag changed the original representations, err=%v", err)
			}
			for _, plain := range []bool{false, true} {
				if plain {
					_, err = model.CopyPlain(ctx, id)
				} else {
					_, err = model.Copy(ctx, id)
				}
				wantHTML, wantRTF := test.payload.HTML, test.payload.RTF
				if plain {
					wantHTML, wantRTF = "", ""
				}
				if err != nil || writer.payload.Text != test.payload.Text || writer.payload.HTML != wantHTML || writer.payload.RTF != wantRTF {
					t.Fatalf("plain=%t: copy changed the original content, err=%v", plain, err)
				}
			}
			paste, hide, err := model.Activate(ctx, id)
			if err != nil || !paste || !hide || writer.payload.Text != test.payload.Text || writer.payload.HTML != test.payload.HTML || writer.payload.RTF != test.payload.RTF {
				t.Fatalf("activate changed the original representations: paste=%t hide=%t err=%v", paste, hide, err)
			}
			if err := model.Delete(ctx, id); err != nil {
				t.Fatal(err)
			}
			if item, err := db.FindByID(ctx, id); err != nil || item != nil {
				t.Fatalf("whitespace item was not deleted, err=%v", err)
			}
		})
	}
}
