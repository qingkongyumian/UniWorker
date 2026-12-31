package guard

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// RedactionRule represents a runtime PII redaction pattern.
type RedactionRule struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement"`
	Enabled     bool   `json:"enabled"`
	HitsToday   int64  `json:"hitsToday"`
}

// RedactionResult returns sanitized text and per-rule match counts.
type RedactionResult struct {
	Text       string           `json:"text"`
	TotalHits  int64            `json:"totalHits"`
	RuleCounts map[string]int64 `json:"ruleCounts"`
}

type compiledRule struct {
	rule RedactionRule
	re   *regexp.Regexp
}

// DefaultRules matches the 6 enterprise PII rules in the architecture design.
var DefaultRules = []RedactionRule{
	{
		ID:          "r1",
		Name:        "中国大陆手机号",
		Pattern:     `\b(1[3-9]\d)\d{4}(\d{4})\b`,
		Replacement: `$1****$2`,
		Enabled:     true,
		HitsToday:   0,
	},
	{
		ID:          "r2",
		Name:        "居民身份证号 (18位)",
		Pattern:     `\b(\d{6})(?:19|20)\d{6}(\d{3}[\dXx])\b`,
		Replacement: `$1********$2`,
		Enabled:     true,
		HitsToday:   0,
	},
	{
		ID:          "r3",
		Name:        "银行卡号",
		Pattern:     `\b(\d{4})[ -]?\d{4}[ -]?\d{4}[ -]?(\d{4})\b`,
		Replacement: `$1 **** **** $2`,
		Enabled:     true,
		HitsToday:   0,
	},
	{
		ID:          "r4",
		Name:        "API Key / Secret / Bearer",
		Pattern:     `\b(?:sk-[A-Za-z0-9_-]{8,}|Bearer\s+[A-Za-z0-9._-]{10,})\b`,
		Replacement: `[SECRET_REDACTED]`,
		Enabled:     true,
		HitsToday:   0,
	},
	{
		ID:          "r5",
		Name:        "内网 IPv4 地址",
		Pattern:     `\b(10)\.\d{1,3}\.\d{1,3}\.(\d{1,3})\b`,
		Replacement: `$1.**.**.$2`,
		Enabled:     true,
		HitsToday:   0,
	},
	{
		ID:          "r6",
		Name:        "电子邮箱地址",
		Pattern:     `\b([A-Za-z0-9._%+-])[A-Za-z0-9._%+-]*@([A-Za-z0-9.-]+\.[A-Za-z]{2,})\b`,
		Replacement: `$1***@$2`,
		Enabled:     true,
		HitsToday:   0,
	},
}

// Redactor applies active PII rules prior to LLM calls and Trace/log persistence.
type Redactor struct {
	rules []compiledRule
}

func NewRedactor(rules []RedactionRule) *Redactor {
	if len(rules) == 0 {
		rules = DefaultRules
	}
	cr := make([]compiledRule, 0, len(rules))
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			continue
		}
		cr = append(cr, compiledRule{rule: r, re: re})
	}
	return &Redactor{rules: cr}
}

func (rd *Redactor) Redact(input string) RedactionResult {
	res := RedactionResult{
		Text:       input,
		RuleCounts: map[string]int64{},
	}
	if input == "" {
		return res
	}
	out := input
	for _, cr := range rd.rules {
		matches := cr.re.FindAllStringIndex(out, -1)
		if len(matches) == 0 {
			continue
		}
		res.RuleCounts[cr.rule.ID] += int64(len(matches))
		res.TotalHits += int64(len(matches))
		out = cr.re.ReplaceAllString(out, cr.rule.Replacement)
	}
	res.Text = out
	return res
}

func (rd *Redactor) RedactString(input string) string {
	return rd.Redact(input).Text
}

// ============================================================
// SQL Read-Only Guard (AST-style tokenizer + strict policy)
// ============================================================

var (
	reLineComment  = regexp.MustCompile(`--[^\n]*`)
	reBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reSingleQuoted = regexp.MustCompile(`'(?:\\.|''|[^'])*'`)
	reDollarQuoted = regexp.MustCompile(`\$[A-Za-z_][A-Za-z0-9_]*\$`)
	reForLocking   = regexp.MustCompile(`(?i)\bfor\s+(update|share)\b`)
	reLimitClause  = regexp.MustCompile(`(?i)\blimit\s+(\d+)\b`)
	forbiddenSQL   = map[string]bool{
		"INSERT": true, "UPDATE": true, "DELETE": true, "DROP": true,
		"ALTER": true, "TRUNCATE": true, "CREATE": true, "REPLACE": true,
		"ATTACH": true, "DETACH": true, "PRAGMA": true, "VACUUM": true,
		"REINDEX": true, "GRANT": true, "REVOKE": true, "EXEC": true,
		"EXECUTE": true, "CALL": true, "COPY": true, "LOAD": true,
		"INTO": true, "OUTFILE": true, "DUMPFILE": true, "LOCK": true,
		"UNLOCK": true, "SET": true, "HANDLER": true, "MERGE": true,
		"IMPORT": true, "EXPORT": true,
	}
)

// ValidateReadOnlySQL rejects DML/DDL/multi-statement queries and enforces LIMIT <= maxRows.
func ValidateReadOnlySQL(raw string, maxRows int) (string, error) {
	if maxRows <= 0 {
		maxRows = 1000
	}
	q := strings.TrimSpace(raw)
	if q == "" {
		return "", errors.New("SQL 不能为空")
	}
	// Strip comments and trailing single semicolon
	stripped := reBlockComment.ReplaceAllString(q, " ")
	stripped = reLineComment.ReplaceAllString(stripped, " ")
	stripped = strings.TrimSpace(stripped)
	stripped = strings.TrimSuffix(stripped, ";")
	stripped = strings.TrimSpace(stripped)

	// Remove string literals before checking semicolons and keywords
	noLiterals := reSingleQuoted.ReplaceAllString(stripped, "''")
	if strings.Contains(noLiterals, "$$") || reDollarQuoted.MatchString(noLiterals) {
		return "", errors.New("安全拦截：禁止美元引号语句")
	}
	if strings.Contains(noLiterals, ";") {
		return "", errors.New("安全拦截：禁止多语句拼接执行")
	}
	if reForLocking.MatchString(noLiterals) {
		return "", errors.New("安全拦截：禁止 FOR UPDATE / FOR SHARE 锁定读")
	}

	upper := strings.ToUpper(strings.TrimSpace(noLiterals))
	if !strings.HasPrefix(upper, "SELECT ") && !strings.HasPrefix(upper, "WITH ") && !strings.HasPrefix(upper, "SELECT\n") && !strings.HasPrefix(upper, "WITH\n") {
		return "", errors.New("安全拦截：仅允许只读 SELECT / WITH 查询")
	}

	// Tokenize word boundaries
	wordRe := regexp.MustCompile(`[A-Z_]+`)
	for _, tok := range wordRe.FindAllString(upper, -1) {
		if forbiddenSQL[tok] {
			return "", fmt.Errorf("安全拦截：检测到禁止关键字 %s", tok)
		}
	}

	// Enforce LIMIT cap
	if m := reLimitClause.FindStringSubmatch(noLiterals); len(m) == 2 {
		var lim int
		_, _ = fmt.Sscanf(m[1], "%d", &lim)
		if lim > maxRows {
			return "", fmt.Errorf("安全拦截：LIMIT %d 超过最大上限 %d", lim, maxRows)
		}
		return stripped, nil
	}
	return fmt.Sprintf("%s LIMIT %d", stripped, maxRows), nil
}
