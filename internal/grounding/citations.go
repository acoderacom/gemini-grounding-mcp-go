// Package grounding renders Gemini grounding metadata into inline citation
// markers and a Sources block, mirroring the TypeScript reference
// implementation. Gemini segment indices are UTF-8 byte offsets, so all
// splicing operates on []byte rather than UTF-16 string indices.
package grounding

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"google.golang.org/genai"
)

// Result is the output of ApplyCitations: the answer text with [n] markers
// inserted at byte-accurate positions, plus a formatted Sources block.
type Result struct {
	Text         string
	SourcesBlock string
}

// ApplyCitations inserts [n] markers at the end byte offset of each grounding
// support segment and appends a Sources block listing each grounding chunk.
// A nil metadata or empty supports/chunks slice yields the input text
// unchanged with an empty SourcesBlock.
func ApplyCitations(text string, meta *genai.GroundingMetadata) Result {
	if meta == nil {
		return Result{Text: text}
	}

	out := []byte(text)

	if len(meta.GroundingSupports) > 0 {
		type insertion struct {
			index  int
			marker string
		}
		insertions := make([]insertion, 0, len(meta.GroundingSupports))
		for _, s := range meta.GroundingSupports {
			if s == nil || s.Segment == nil || len(s.GroundingChunkIndices) == 0 {
				continue
			}
			var buf bytes.Buffer
			for _, idx := range s.GroundingChunkIndices {
				fmt.Fprintf(&buf, "[%d]", idx+1)
			}
			insertions = append(insertions, insertion{
				index:  int(s.Segment.EndIndex),
				marker: buf.String(),
			})
		}

		// Insert from highest to lowest offset so earlier offsets stay valid.
		sort.Slice(insertions, func(i, j int) bool {
			return insertions[i].index > insertions[j].index
		})

		for _, ins := range insertions {
			pos := ins.index
			if pos > len(out) {
				pos = len(out)
			}
			if pos < 0 {
				pos = 0
			}
			next := make([]byte, 0, len(out)+len(ins.marker))
			next = append(next, out[:pos]...)
			next = append(next, ins.marker...)
			next = append(next, out[pos:]...)
			out = next
		}
	}

	var sourcesBlock string
	if len(meta.GroundingChunks) > 0 {
		var sb bytes.Buffer
		sb.WriteString("\n\nSources:\n")
		for i, c := range meta.GroundingChunks {
			title := "Untitled"
			uri := "No URI"
			if c != nil && c.Web != nil {
				if c.Web.Title != "" {
					title = c.Web.Title
				}
				if c.Web.URI != "" {
					uri = c.Web.URI
				}
			}
			fmt.Fprintf(&sb, "[%d] %s (%s)\n", i+1, title, uri)
		}
		// Trim trailing newline for parity with TS implementation (joins with \n).
		sourcesBlock = strings.TrimRight(sb.String(), "\n")
	}

	return Result{Text: string(out), SourcesBlock: sourcesBlock}
}
