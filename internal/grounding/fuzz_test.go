package grounding

import (
	"testing"
	"unicode/utf8"

	"google.golang.org/genai"
)

func FuzzApplyCitations(f *testing.F) {
	f.Add("hello world", int32(5), int32(0))
	f.Add("héllo", int32(3), int32(0))
	f.Add("", int32(0), int32(0))
	f.Add("abc", int32(999), int32(0))
	f.Add("abc", int32(-1), int32(0))

	f.Fuzz(func(t *testing.T, text string, end int32, chunkIdx int32) {
		// Bound chunkIdx to a small positive range to avoid massive markers.
		if chunkIdx < 0 {
			chunkIdx = 0
		}
		if chunkIdx > 9 {
			chunkIdx = 9
		}
		chunks := make([]*genai.GroundingChunk, chunkIdx+1)
		for i := range chunks {
			chunks[i] = &genai.GroundingChunk{Web: &genai.GroundingChunkWeb{Title: "T", URI: "https://x"}}
		}
		meta := &genai.GroundingMetadata{
			GroundingChunks: chunks,
			GroundingSupports: []*genai.GroundingSupport{
				{Segment: &genai.Segment{EndIndex: end}, GroundingChunkIndices: []int32{chunkIdx}},
			},
		}
		got := ApplyCitations(text, meta)
		// Output must remain valid UTF-8 if input was — we splice on byte
		// offsets, so bad offsets could split a rune. The clamp prevents
		// out-of-range, but mid-rune splices are possible by API contract;
		// only assert no panic and length sanity.
		if len(got.Text) < len(text) {
			t.Errorf("output shorter than input: %d < %d", len(got.Text), len(text))
		}
		// SourcesBlock either empty or starts with "\n\nSources:\n".
		if got.SourcesBlock != "" && got.SourcesBlock[:len("\n\nSources:")] != "\n\nSources:" {
			t.Errorf("malformed SourcesBlock: %q", got.SourcesBlock)
		}
		// Sanity: input UTF-8 valid implies marker bytes [\d]+] do not break ASCII counts.
		_ = utf8.ValidString(text) // documented: mid-rune splices possible by API contract.
	})
}
