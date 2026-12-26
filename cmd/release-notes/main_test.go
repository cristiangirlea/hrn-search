package main

import (
	"os"
	"strings"
	"testing"
)

func TestExtractNotesOnlyForExactTag(t *testing.T) {
	changelog := "# Changelog\n\n## [Unreleased]\n\nfuture\n\n" +
		"## [1.2.3-rc.1] - 2026-12-04\n\n### Fixed\n\n- prerelease [details][guide]\n\n" +
		"## [1.2.2] - 2026-12-03\n\n### Added\n\n- older\n\n" +
		"[Unreleased]: https://example.invalid/compare\n" +
		"[1.2.3-rc.1]: https://example.invalid/latest\n" +
		"[1.2.2]: https://example.invalid/older\n" +
		"[guide]: https://example.invalid/guide\n"
	for _, tc := range []struct {
		tag, want string
	}{
		{"v1.2.3-rc.1", "### Fixed\n\n- prerelease [details][guide]\n\n[guide]: https://example.invalid/guide\n"},
		{"v1.2.2", "### Added\n\n- older\n"},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			got, err := extractNotes(strings.ReplaceAll(changelog, "\n", "\r\n"), tc.tag)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, err=%v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestExtractNotesPreservesMarkdownAndFenceContents(t *testing.T) {
	body := "### Changed\n\n- See [Docs][] and [guide].\n\n" +
		"~~~text\n## [1.2.3] - 2026-12-04\n[example]: not a footer\n~~~\n\n" +
		"    indented example\n"
	changelog := "## [1.2.3] - 2026-12-04\n\n" + body + "\n" +
		"[Unreleased]: https://example.invalid/compare\n" +
		"[docs]: https://example.invalid/docs\n[guide]: https://example.invalid/guide\n"
	want := strings.TrimSuffix(body, "\n") + "\n\n" +
		"[docs]: https://example.invalid/docs\n[guide]: https://example.invalid/guide\n"
	got, err := extractNotes(changelog, "v1.2.3")
	if err != nil || got != want {
		t.Fatalf("got %q, err=%v; want %q", got, err, want)
	}
}

func TestExtractNotesRejectsMissingEmptyDuplicateAndMalformedRelease(t *testing.T) {
	section := "## [1.2.3] - 2026-12-04\n\n- entry\n"
	for _, tc := range []struct {
		name, tag, changelog, reason string
	}{
		{"missing", "v1.2.4", section, "missing"},
		{"wrong prerelease", "v1.2.3-rc.1", section, "missing"},
		{"empty", "v1.2.3", "## [1.2.3] - 2026-12-04\n\n[1.2.3]: https://example.invalid/\n", "empty"},
		{"heading only", "v1.2.3", "## [1.2.3] - 2026-12-04\n\n### Fixed\n", "empty"},
		{"duplicate", "v1.2.3", section + section, "duplicate"},
		{"invalid date", "v1.2.3", "## [1.2.3] - 2026-99-99\n- entry\n", "invalid changelog"},
		{"missing date", "v1.2.3", "## [1.2.3]\n- entry\n", "invalid changelog"},
		{"unclosed fence", "v1.2.3", section + "~~~\nexample\n", "unclosed"},
		{"missing v", "1.2.3", section, "invalid release"},
		{"leading zero", "v01.2.3", section, "invalid release"},
		{"leading zero prerelease", "v1.2.3-01", section, "invalid release"},
		{"metadata", "v1.2.3+build", section, "invalid release"},
		{"overlong", "v1.2.3-" + strings.Repeat("a", 64), section, "invalid release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := extractNotes(tc.changelog, tc.tag)
			if got != "" || err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("got %q, err=%v; want %s error and no notes", got, err, tc.reason)
			}
		})
	}
}

func TestExtractNotesCountsActualProseAndKeepsComments(t *testing.T) {
	body := "<!-- details kept with real notes; [unused] is not a link -->\n\n#123 fixes the search bug\n" +
		"- Literal `<!-- not an HTML comment` in code.\n\n" +
		"<!--\n## [1.2.3] - 2026-12-04\nnot a duplicate heading\n-->\n"
	changelog := "## [1.2.3] - 2026-12-04\n\n" + body + "\n" +
		"   [unused]:https://example.invalid/unused\n"
	got, err := extractNotes(changelog, "v1.2.3")
	if err != nil || got != body {
		t.Fatalf("got %q, err=%v; want %q", got, err, body)
	}
}

func TestExtractNotesRejectsCommentAndReferenceOnlySections(t *testing.T) {
	for _, body := range []string{
		"<!-- TODO -->\n",
		"<!--\n#123 hidden\n## [1.2.3] - 2026-12-04\n-->\n",
		"### Fixed\n<!-- TODO -->\n   [guide]: https://example.invalid/guide\n",
		"[guide]:https://example.invalid/guide\n",
		"~~~\n\n~~~\n",
	} {
		got, err := extractNotes("## [1.2.3] - 2026-12-04\n\n"+body, "v1.2.3")
		if got != "" || err == nil || !strings.Contains(err.Error(), "empty") {
			t.Fatalf("body %q yielded %q, err=%v; want empty error", body, got, err)
		}
	}
}

func TestExtractNotesRetainsUsedSingleLineReferenceForms(t *testing.T) {
	body := "### Fixed\n\n- See [the guide][guide] and [docs][].\n"
	footer := "  [guide]:https://example.invalid/guide\n" +
		"   [docs]: https://example.invalid/docs\n" +
		"[Unreleased]:https://example.invalid/unreleased\n"
	changelog := "## [1.2.3] - 2026-12-04\n\n" + body + "\n" + footer
	want := body + "\n  [guide]:https://example.invalid/guide\n   [docs]: https://example.invalid/docs\n"
	got, err := extractNotes(changelog, "v1.2.3")
	if err != nil || got != want {
		t.Fatalf("got %q, err=%v; want %q", got, err, want)
	}
}

func TestExtractNotesRejectsUnsupportedMultilineDefinitionAndIndentedDuplicate(t *testing.T) {
	section := "## [1.2.3] - 2026-12-04\n\n- entry\n"
	for _, tc := range []struct {
		extra, reason string
	}{
		{"[guide]:\n  https://example.invalid/guide\n", "unsupported multiline"},
		{"   ## [1.2.3] - 2026-12-04\n- another\n", "duplicate"},
		{"<!-- unclosed\n", "unclosed HTML comment"},
	} {
		got, err := extractNotes(section+tc.extra, "v1.2.3")
		if got != "" || err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("got %q, err=%v; want %s error", got, err, tc.reason)
		}
	}
}

func TestExtractNotesRepositoryChangelogV010(t *testing.T) {
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	want := "### Changed\n\n- search: the hrn-search plugin behind capability search, with held-out validation, a benchmark gate, CI and releases (#1)\n"
	got, err := extractNotes(string(data), "v0.1.0")
	if err != nil || got != want {
		t.Fatalf("got %q, err=%v; want %q", got, err, want)
	}
}

func TestExtractNotesCountsHashPrefixedProseAlone(t *testing.T) {
	body := "#123 fixes the search bug\n"
	got, err := extractNotes("## [1.2.3] - 2026-12-04\n\n"+body, "v1.2.3")
	if err != nil || got != body {
		t.Fatalf("got %q, err=%v; want %q", got, err, body)
	}
}

func TestExtractNotesTreatsIndentedCodeAsLiteral(t *testing.T) {
	body := "    <!-- sample\n    ## [1.2.3] - 2026-12-04\n\t[example]: not a definition\n"
	changelog := "## [1.2.3] - 2026-12-04\n\n" + body + "\n" +
		"[Unused]: https://example.invalid/unused\n"
	got, err := extractNotes(changelog, "v1.2.3")
	if err != nil || got != body {
		t.Fatalf("got %q, err=%v; want literal %q", got, err, body)
	}
}

func TestExtractNotesRejectsMultilineReferenceTitles(t *testing.T) {
	for _, definition := range []string{
		"[guide]: https://example.invalid/guide\n  \"title\"\n",
		"[guide]: https://example.invalid/guide\n 'title'\n",
		"[guide]: https://example.invalid/guide\n   (title)\n",
		"[guide]: https://example.invalid/guide \"split\ncontinued title\"\n",
	} {
		changelog := "## [1.2.3] - 2026-12-04\n\n- [Guide]\n\n" + definition
		got, err := extractNotes(changelog, "v1.2.3")
		if got != "" || err == nil || !strings.Contains(err.Error(), "unsupported multiline") {
			t.Fatalf("definition %q yielded %q, err=%v; want multiline rejection", definition, got, err)
		}
	}
}

func TestExtractNotesRetainsSingleLineReferenceTitles(t *testing.T) {
	for _, definition := range []string{
		"[guide]: https://example.invalid/guide \"title\"",
		"  [guide]:<https://example.invalid/guide> 'title'",
		"[guide]:https://example.invalid/guide (title)",
	} {
		body := "- See [Guide].\n"
		changelog := "## [1.2.3] - 2026-12-04\n\n" + body + "\n" + definition + "\n"
		got, err := extractNotes(changelog, "v1.2.3")
		want := body + "\n" + definition + "\n"
		if err != nil || got != want {
			t.Fatalf("got %q, err=%v; want %q", got, err, want)
		}
	}
}
