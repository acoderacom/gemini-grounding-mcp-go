package grounding

import (
	"strings"
	"testing"

	"google.golang.org/genai"
)

func ptrChunk(title, uri string) *genai.GroundingChunk {
	return &genai.GroundingChunk{Web: &genai.GroundingChunkWeb{Title: title, URI: uri}}
}

func ptrSupport(end int32, idxs ...int32) *genai.GroundingSupport {
	return &genai.GroundingSupport{
		Segment:               &genai.Segment{EndIndex: end},
		GroundingChunkIndices: idxs,
	}
}

func TestApplyCitations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		text        string
		meta        *genai.GroundingMetadata
		wantText    string
		wantSources string
	}{
		{
			name:     "nil metadata returns text unchanged",
			text:     "hello",
			meta:     nil,
			wantText: "hello",
		},
		{
			name:        "empty supports yields only sources block",
			text:        "hello",
			meta:        &genai.GroundingMetadata{GroundingChunks: []*genai.GroundingChunk{ptrChunk("T", "https://x")}},
			wantText:    "hello",
			wantSources: "\n\nSources:\n[1] T (https://x)",
		},
		{
			name: "single insertion at end",
			text: "abc",
			meta: &genai.GroundingMetadata{
				GroundingChunks:   []*genai.GroundingChunk{ptrChunk("S1", "https://a")},
				GroundingSupports: []*genai.GroundingSupport{ptrSupport(3, 0)},
			},
			wantText:    "abc[1]",
			wantSources: "\n\nSources:\n[1] S1 (https://a)",
		},
		{
			name: "multiple insertions inserted right-to-left",
			text: "one two three",
			meta: &genai.GroundingMetadata{
				GroundingChunks: []*genai.GroundingChunk{ptrChunk("A", "https://a"), ptrChunk("B", "https://b")},
				GroundingSupports: []*genai.GroundingSupport{
					ptrSupport(3, 0),
					ptrSupport(7, 1),
					ptrSupport(13, 0, 1),
				},
			},
			wantText: "one[1] two[2] three[1][2]",
		},
		{
			name: "out-of-range end clamps to length",
			text: "abc",
			meta: &genai.GroundingMetadata{
				GroundingChunks:   []*genai.GroundingChunk{ptrChunk("X", "https://x")},
				GroundingSupports: []*genai.GroundingSupport{ptrSupport(999, 0)},
			},
			wantText: "abc[1]",
		},
		{
			name: "multibyte UTF-8 byte offset",
			// "héllo" = 6 bytes (h=1, é=2, l=1, l=1, o=1). EndIndex=3 → after "hé".
			text: "héllo",
			meta: &genai.GroundingMetadata{
				GroundingChunks:   []*genai.GroundingChunk{ptrChunk("U", "https://u")},
				GroundingSupports: []*genai.GroundingSupport{ptrSupport(3, 0)},
			},
			wantText: "hé[1]llo",
		},
		{
			name: "missing web chunk falls back to placeholders",
			text: "x",
			meta: &genai.GroundingMetadata{
				GroundingChunks: []*genai.GroundingChunk{{}},
			},
			wantText:    "x",
			wantSources: "\n\nSources:\n[1] Untitled (No URI)",
		},
		{
			name: "support with empty indices is skipped",
			text: "abc",
			meta: &genai.GroundingMetadata{
				GroundingChunks:   []*genai.GroundingChunk{ptrChunk("A", "https://a")},
				GroundingSupports: []*genai.GroundingSupport{{Segment: &genai.Segment{EndIndex: 1}}},
			},
			wantText: "abc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ApplyCitations(tt.text, tt.meta)
			if got.Text != tt.wantText {
				t.Errorf("Text = %q, want %q", got.Text, tt.wantText)
			}
			if tt.wantSources != "" && got.SourcesBlock != tt.wantSources {
				t.Errorf("SourcesBlock = %q, want %q", got.SourcesBlock, tt.wantSources)
			}
			if tt.wantSources == "" && tt.meta != nil && len(tt.meta.GroundingChunks) == 0 && got.SourcesBlock != "" {
				t.Errorf("SourcesBlock = %q, want empty", got.SourcesBlock)
			}
		})
	}
}

func TestApplyCitations_OrderingStable(t *testing.T) {
	t.Parallel()
	text := "aaaa"
	meta := &genai.GroundingMetadata{
		GroundingChunks: []*genai.GroundingChunk{ptrChunk("X", "https://x")},
		GroundingSupports: []*genai.GroundingSupport{
			ptrSupport(2, 0),
			ptrSupport(4, 0),
		},
	}
	got := ApplyCitations(text, meta)
	if !strings.Contains(got.Text, "aa[1]aa[1]") {
		t.Errorf("ordering broken: %q", got.Text)
	}
}
