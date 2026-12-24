package diagnostics

import (
	"fmt"
	"strings"
	"testing"
)

func TestInspectFrontmatter_ValidBlock(t *testing.T) {
	inspection := InspectFrontmatter("---\ntitle: Test\n---\nBody")

	if !inspection.HasFrontmatter {
		t.Fatal("InspectFrontmatter() did not find frontmatter")
	}
	if inspection.Frontmatter != "title: Test" {
		t.Fatalf("Frontmatter = %q, want %q", inspection.Frontmatter, "title: Test")
	}
	if inspection.Body != "Body" {
		t.Fatalf("Body = %q, want %q", inspection.Body, "Body")
	}
	if inspection.OpeningLine != 1 || inspection.ClosingLine != 3 {
		t.Fatalf("delimiter lines = %d, %d; want 1, 3", inspection.OpeningLine, inspection.ClosingLine)
	}
}

func TestAnalyzeFrontmatter_DelimiterProblems(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		wantCode  string
		wantRange Range
	}{
		{
			name:     "suspicious opening delimiter",
			content:  "----\ntitle: Test\n---\nBody",
			wantCode: ReasonFrontmatterSuspiciousDelimiter,
			wantRange: Range{
				StartLine: 0,
				EndLine:   0,
				EndCol:    4,
			},
		},
		{
			name:     "leading whitespace",
			content:  " ---\ntitle: Test\n---\nBody",
			wantCode: ReasonFrontmatterLeadingWhitespace,
			wantRange: Range{
				StartLine: 0,
				EndLine:   0,
				EndCol:    4,
			},
		},
		{
			name:     "malformed closing delimiter",
			content:  "---\ntitle: Test\n--- \nBody",
			wantCode: ReasonFrontmatterMalformedClosing,
			wantRange: Range{
				StartLine: 2,
				EndLine:   2,
				EndCol:    4,
			},
		},
		{
			name:     "missing closing delimiter",
			content:  "---\ntitle: Test\nBody",
			wantCode: ReasonFrontmatterMissingClosing,
			wantRange: Range{
				StartLine: 0,
				EndLine:   0,
				EndCol:    3,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := AnalyzeFrontmatter("post.md", tt.content)
			issue := issueWithCode(analysis.Issues, tt.wantCode)
			if issue == nil {
				t.Fatalf("AnalyzeFrontmatter() did not return %q: %#v", tt.wantCode, analysis.Issues)
			}
			if issue.Range != tt.wantRange {
				t.Errorf("issue range = %+v, want %+v", issue.Range, tt.wantRange)
			}
		})
	}
}

func TestInspectFrontmatter_TrailingOpeningWhitespaceIsNotLeading(t *testing.T) {
	inspection := InspectFrontmatter("--- \ntitle: Test\n---\nBody")
	if inspection.LeadingWhitespace {
		t.Fatal("trailing opening whitespace was reported as leading whitespace")
	}
	if inspection.HasFrontmatter {
		t.Fatal("non-exact opening delimiter was treated as frontmatter")
	}
}

func TestAnalyzeFrontmatter_InvalidYAML(t *testing.T) {
	analysis := AnalyzeFrontmatter("post.md", "---\ntitle: [\n---\nBody")

	issue := issueWithCode(analysis.Issues, ReasonFrontmatterParseError)
	if issue == nil {
		t.Fatalf("AnalyzeFrontmatter() did not report invalid YAML: %#v", analysis.Issues)
	}
	if analysis.Valid {
		t.Error("AnalyzeFrontmatter() marked invalid YAML as valid")
	}
	if issue.Range.StartLine != 1 {
		t.Errorf("parse issue line = %d, want 1", issue.Range.StartLine)
	}
}

func TestAnalyzeFrontmatter_MetadataTypes(t *testing.T) {
	analysis := AnalyzeFrontmatter("post.md", "---\ntitle: [Test]\npublished: 1\ntags: [ok, 2]\n---\nBody")

	for _, code := range []string{ReasonFrontmatterInvalidType} {
		if issueWithCode(analysis.Issues, code) == nil {
			t.Fatalf("AnalyzeFrontmatter() did not report %q: %#v", code, analysis.Issues)
		}
	}
	if countIssuesWithCode(analysis.Issues, ReasonFrontmatterInvalidType) != 3 {
		t.Errorf("invalid type issue count = %d, want 3", countIssuesWithCode(analysis.Issues, ReasonFrontmatterInvalidType))
	}
	issue := issueWithCode(analysis.Issues, ReasonFrontmatterInvalidType)
	if issue.Range.StartLine != 1 {
		t.Errorf("invalid type issue line = %d, want 1", issue.Range.StartLine)
	}
}

func TestAnalyzeFrontmatter_ScalarTagsWarning(t *testing.T) {
	tests := []struct {
		name, value, wantMessage string
		wantIssues               int
	}{
		{
			name: "scalar shorthand", value: "go", wantIssues: 1,
			wantMessage: `frontmatter field "tags" uses scalar shorthand; use a list of strings`,
		},
		{
			name: "numeric tags", value: "42", wantIssues: 1,
			wantMessage: `frontmatter field "tags" must be a list of strings, got "42"`,
		},
		{name: "list", value: "[go, rust]", wantIssues: 0},
		{name: "empty", value: "null", wantIssues: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := AnalyzeFrontmatter("post.md", "---\ntags: "+tt.value+"\n---\nBody")
			if !analysis.Valid {
				t.Fatal("valid YAML frontmatter rejected")
			}
			if got := countIssuesWithCode(analysis.Issues, ReasonFrontmatterInvalidType); got != tt.wantIssues {
				t.Fatalf("invalid type issues = %d, want %d: %#v", got, tt.wantIssues, analysis.Issues)
			}
			if tt.wantIssues == 0 {
				return
			}
			issue := issueWithCode(analysis.Issues, ReasonFrontmatterInvalidType)
			if issue.Message != tt.wantMessage || issue.Severity != SeverityWarning || issue.Range.StartLine != 1 {
				t.Errorf("issue = %+v, want message %q, warning on second line", *issue, tt.wantMessage)
			}
		})
	}
}

func TestAnalyzeFrontmatter_InvalidDate(t *testing.T) {
	analysis := AnalyzeFrontmatter("post.md", "---\ndate: 2020-1-15T00:00:00\n---\nBody")

	issue := issueWithCode(analysis.Issues, "invalid-date")
	if issue == nil {
		t.Fatalf("AnalyzeFrontmatter() did not report invalid date: %#v", analysis.Issues)
	}
	if ReasonForDiagnosticCode(issue.Code) != ReasonFrontmatterInvalidDate {
		t.Errorf("ReasonForDiagnosticCode(%q) = %q, want %q", issue.Code, ReasonForDiagnosticCode(issue.Code), ReasonFrontmatterInvalidDate)
	}
}

func issueWithCode(issues []Issue, code string) *Issue {
	for index := range issues {
		if issues[index].Code == code {
			return &issues[index]
		}
	}
	return nil
}

func countIssuesWithCode(issues []Issue, code string) int {
	count := 0
	for _, issue := range issues {
		if issue.Code == code {
			count++
		}
	}
	return count
}

func TestAnalyzeFrontmatter_ParseErrorKeepsParserMessageAndSourceLine(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantLine    int // 1-based file line
		wantMessage string
	}{
		{
			name:        "unterminated quote on first field",
			content:     "---\ntitle: \"Broken\ndate: 2026-01-01\npublished: true\n---\nBody",
			wantLine:    2,
			wantMessage: "found unexpected end of stream",
		},
		{
			name:        "unterminated quote on later field",
			content:     "---\na: 1\nb: 2\ntitle: 'Broken\ndate: 2026-01-01\n---\nBody",
			wantLine:    4,
			wantMessage: "found unexpected end of stream",
		},
		{
			name:        "unclosed flow sequence",
			content:     "---\na: 1\nb: 2\ntags: [a, b\ndate: x\n---\nBody",
			wantLine:    4,
			wantMessage: "did not find expected ',' or ']'",
		},
		{
			name:        "unquoted colon on first line",
			content:     "---\ntitle: a: b\ndate: x\n---\nBody",
			wantLine:    2,
			wantMessage: "mapping values are not allowed in this context",
		},
		{
			name:        "bad indentation",
			content:     "---\na: 1\nb: 2\nc: 3\n  bad: indent\ndate: x\n---\nBody",
			wantLine:    5,
			wantMessage: "mapping values are not allowed in this context",
		},
		{
			name:        "tab indentation",
			content:     "---\na: 1\nb: 2\nc:\n\t- tab\nd: 2\n---\nBody",
			wantLine:    5,
			wantMessage: "found character that cannot start any token",
		},
		{
			name:        "stray list item",
			content:     "---\na: 1\n- b\nc: 2\n---\nBody",
			wantLine:    3,
			wantMessage: "did not find expected key",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := AnalyzeFrontmatter("post.md", tt.content)
			issue := issueWithCode(analysis.Issues, ReasonFrontmatterParseError)
			if issue == nil {
				t.Fatalf("no parse issue: %#v", analysis.Issues)
			}
			if got := issue.Range.StartLine + 1; got != tt.wantLine {
				t.Errorf("parse issue line = %d, want %d (message %q)", got, tt.wantLine, issue.Message)
			}
			if !strings.Contains(issue.Message, tt.wantMessage) {
				t.Errorf("message = %q, want parser detail %q", issue.Message, tt.wantMessage)
			}
			if strings.Contains(issue.Message, "yaml: line") {
				t.Errorf("message = %q, must not repeat the frontmatter-relative YAML line", issue.Message)
			}
			if wantRef := fmt.Sprintf("line %d", tt.wantLine); !strings.Contains(issue.Message, wantRef) {
				t.Errorf("message = %q, want file line reference %q", issue.Message, wantRef)
			}
		})
	}
}

func TestAnalyzeFrontmatter_ExcludingProblemsAreErrors(t *testing.T) {
	tests := []struct {
		name         string
		frontmatter  string
		code         string
		wantSeverity Severity
		wantMessage  string
	}{
		{
			name: "unparseable date excludes the page", frontmatter: "date: 24/12/2026",
			code: "invalid-date", wantSeverity: SeverityError, wantMessage: "unable to parse date: 24/12/2026",
		},
		{
			name: "unparseable modified date excludes the page", frontmatter: "lastmod: someday",
			code: "invalid-date", wantSeverity: SeverityError, wantMessage: "unable to parse date: someday",
		},
		{
			name: "unparseable alias shadowed by a valid date", frontmatter: "date: 2026-01-01\npubdate: someday",
			code: "invalid-date", wantSeverity: SeverityWarning, wantMessage: "unable to parse date: someday",
		},
		{
			name: "unparseable alias that the loader reads first", frontmatter: "date: 2026-01-01\npublishdate: someday",
			code: "invalid-date", wantSeverity: SeverityError, wantMessage: "unable to parse date: someday",
		},
		{
			name: "list-valued alias shadowed by a valid modified date", frontmatter: "lastmod: 2026-01-01\nupdated: [a]",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityWarning, wantMessage: "must be a supported date",
		},
		{
			name: "list-valued active date", frontmatter: "date: [a]",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityError, wantMessage: "excluded from the build",
		},
		{
			name: "capitalized published is not read by the loader", frontmatter: "Published: yes please",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityWarning, wantMessage: `"yes please"`,
		},
		{
			name: "unparseable date in a field the loader ignores", frontmatter: "created: someday",
			code: "invalid-date", wantSeverity: SeverityWarning, wantMessage: "unable to parse date: someday",
		},
		{
			name: "non-boolean published unpublishes the page", frontmatter: "published: yes please",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityError, wantMessage: `"yes please"`,
		},
		{
			name: "non-boolean private excludes the page", frontmatter: "private: sometimes",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityError, wantMessage: `"sometimes"`,
		},
		{
			name: "non-boolean draft keeps the page", frontmatter: "draft: maybe",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityWarning, wantMessage: `"maybe"`,
		},
		{
			name: "list title keeps the page", frontmatter: "title: [a]",
			code: ReasonFrontmatterInvalidType, wantSeverity: SeverityWarning, wantMessage: `must be a string`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analysis := AnalyzeFrontmatter("post.md", "---\n"+tt.frontmatter+"\n---\nBody")
			issue := issueWithCode(analysis.Issues, tt.code)
			if issue == nil {
				t.Fatalf("missing %s issue: %#v", tt.code, analysis.Issues)
			}
			if issue.Severity != tt.wantSeverity {
				t.Errorf("severity = %s, want %s (%q)", issue.Severity, tt.wantSeverity, issue.Message)
			}
			if !strings.Contains(issue.Message, tt.wantMessage) {
				t.Errorf("message = %q, want it to contain %q", issue.Message, tt.wantMessage)
			}
		})
	}
}
