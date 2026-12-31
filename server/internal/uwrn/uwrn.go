// Package uwrn defines how every UniWorker resource is uniquely identified and addressed.
//
// Four layers (see docs/RESOURCE_IDENTITY.md):
//
//	uid    immutable UUIDv7 primary key; used by grants, audit, runs, foreign keys. Never reused.
//	code   short human code (PC-0001, AG-0007 ...); workspace-unique, immutable, never reused.
//	handle readable address segment; unique inside its scope; renamable (old handle stays as alias).
//	name   display text only; duplicates are allowed unless Spec.Name says otherwise.
//
// Two locator forms:
//
//	ID form    uw:<workspace>:<type>:<uid>                       machine form, stored in grants/audit
//	Path form  uw://<workspace>/host/<h>/agent/<h>               human form, resolved to uid on read
package uwrn

import (
	"crypto/rand"
	"crypto/sha1"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Type string

const (
	Host     Type = "host"
	Employee Type = "employee"
	Agent    Type = "agent"
	MCP      Type = "mcp"
	Tool     Type = "tool"
	Skill    Type = "skill"
	Project  Type = "project"
	Task     Type = "task"
	Run      Type = "run"
	Plan     Type = "plan"
	Channel  Type = "channel"
	Provider Type = "provider"
	Member   Type = "member"
	Rule     Type = "rule"
)

// NameRule says whether the display name may repeat inside the resource's scope.
type NameRule int

const (
	NameFree   NameRule = iota // duplicates allowed silently
	NameWarn                   // duplicates allowed, UI warns and shows disambiguator
	NameUnique                 // duplicates rejected inside the scope
)

// Spec is the single source of truth for per-type identity rules.
type Spec struct {
	Type       Type
	CodePrefix string   // "" when the type has no short code
	Parent     Type     // handle is unique inside one Parent; "" means whole workspace
	Name       NameRule // display-name rule inside Parent (or workspace)
	Versioned  bool     // locator may carry @version, versions are immutable
}

var Specs = map[Type]Spec{
	Host:     {Host, "PC", "", NameWarn, false},
	Employee: {Employee, "SE", "", NameUnique, false},
	Agent:    {Agent, "AG", Host, NameWarn, false},
	MCP:      {MCP, "MCP", Host, NameWarn, false},
	Tool:     {Tool, "", MCP, NameUnique, false},
	Skill:    {Skill, "SK", "", NameWarn, true},
	Project:  {Project, "PR", "", NameUnique, false},
	Task:     {Task, "UW", "", NameFree, false},
	Run:      {Run, "RUN", "", NameFree, false},
	Plan:     {Plan, "PLAN", "", NameFree, false},
	Channel:  {Channel, "IMB", "", NameWarn, false},
	Provider: {Provider, "PRV", "", NameUnique, false},
	Member:   {Member, "U", "", NameWarn, false},
	Rule:     {Rule, "RED", "", NameUnique, false},
}

var (
	uidRe     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	handleRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	toolRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
	versionRe = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){0,2}([-+][0-9A-Za-z.-]+)?$`)
	wsRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)
)

// NewUID returns a UUIDv7 (48-bit unix-ms prefix, so ids sort by creation time).
func NewUID() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		panic(err) // crypto/rand failure is not recoverable
	}
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	return format(b)
}

// DeriveUID builds a reproducible UUIDv5-style uid from a legacy id. Only for migrations:
// re-running the backfill must yield the same uid for the same (workspace, type, legacy id).
func DeriveUID(workspace string, t Type, legacyID string) string {
	ns := [16]byte{0x55, 0x6e, 0x69, 0x57, 0x6f, 0x72, 0x6b, 0x65, 0x72, 0x2d, 0x75, 0x69, 0x64, 0x2d, 0x76, 0x35}
	h := sha1.New()
	h.Write(ns[:])
	h.Write([]byte(workspace + "\x00" + string(t) + "\x00" + legacyID))
	sum := h.Sum(nil)
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = b[6]&0x0f | 0x50
	b[8] = b[8]&0x3f | 0x80
	return format(b)
}

func format(b [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func ValidUID(s string) bool { return uidRe.MatchString(s) }

// ValidHandle enforces the readable segment. "__" is forbidden because legacy grant keys join
// host/mcp/tool with "__" (tool:<host>__<mcp>__<tool>); a handle containing it would be ambiguous.
func ValidHandle(s string) bool { return handleRe.MatchString(s) && !strings.Contains(s, "__") }

// ValidToolName follows the MCP rule: tool names are unique inside one MCP server.
func ValidToolName(s string) bool { return toolRe.MatchString(s) }

// Slugify turns a display name into a handle candidate. Non-ASCII runes are dropped, so a purely
// Chinese name yields "" and the caller must fall back to the code (pc-0001) or ask the user.
func Slugify(name string) string {
	var sb strings.Builder
	dash := true
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			sb.WriteRune(r)
			dash = false
		} else if !dash {
			sb.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(sb.String(), "-")
	if len(s) > 63 {
		s = strings.Trim(s[:63], "-")
	}
	return strings.ReplaceAll(s, "__", "-")
}

// UniqueHandle appends -2, -3 ... until taken() stops reporting a collision.
func UniqueHandle(base string, taken func(string) bool) string {
	if base == "" {
		base = "item"
	}
	h := base
	for i := 2; taken(h); i++ {
		h = fmt.Sprintf("%s-%d", base, i)
	}
	return h
}

// Seg is one "type/handle" pair of a path locator.
type Seg struct {
	Type   Type
	Handle string
}

// Ref is a parsed locator. Exactly one of UID (ID form) or Path (path form) is set.
type Ref struct {
	Workspace string
	Type      Type
	UID       string
	Path      []Seg
	Version   string
}

func (r Ref) IDForm() string { return "uw:" + r.Workspace + ":" + string(r.Type) + ":" + r.UID }

func (r Ref) PathForm() string {
	var sb strings.Builder
	sb.WriteString("uw://" + r.Workspace)
	for _, s := range r.Path {
		sb.WriteString("/" + string(s.Type) + "/" + s.Handle)
	}
	if r.Version != "" {
		sb.WriteString("@" + r.Version)
	}
	return sb.String()
}

var ErrBadLocator = errors.New("uwrn: invalid locator")

// Parse accepts both forms. Path form: skills carry their namespace as part of the handle
// ("import/schema-grounding"), everything else is strictly type/handle pairs.
func Parse(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "uw://"); ok {
		ver := ""
		if i := strings.LastIndex(rest, "@"); i >= 0 {
			rest, ver = rest[:i], rest[i+1:]
			if !versionRe.MatchString(ver) {
				return Ref{}, ErrBadLocator
			}
		}
		parts := strings.Split(rest, "/")
		if len(parts) < 3 || !wsRe.MatchString(parts[0]) {
			return Ref{}, ErrBadLocator
		}
		ref := Ref{Workspace: parts[0], Version: ver}
		for i := 1; i < len(parts); {
			t := Type(parts[i])
			if _, ok := Specs[t]; !ok || i+1 >= len(parts) {
				return Ref{}, ErrBadLocator
			}
			handle := parts[i+1]
			next := i + 2
			if t == Skill {
				if i+2 >= len(parts) {
					return Ref{}, ErrBadLocator
				}
				handle = parts[i+1] + "/" + parts[i+2]
				next = i + 3
			}
			check := handle
			if t == Skill {
				check = strings.Replace(handle, "/", "-", 1)
			}
			if t == Tool {
				if !ValidToolName(handle) {
					return Ref{}, ErrBadLocator
				}
			} else if !ValidHandle(check) {
				return Ref{}, ErrBadLocator
			}
			ref.Path = append(ref.Path, Seg{t, handle})
			ref.Type = t
			i = next
		}
		if ver != "" && !Specs[ref.Type].Versioned {
			return Ref{}, ErrBadLocator
		}
		return ref, nil
	}
	if strings.HasPrefix(s, "uw:") {
		p := strings.Split(s, ":")
		if len(p) != 4 || !wsRe.MatchString(p[1]) || !ValidUID(p[3]) {
			return Ref{}, ErrBadLocator
		}
		if _, ok := Specs[Type(p[2])]; !ok {
			return Ref{}, ErrBadLocator
		}
		return Ref{Workspace: p[1], Type: Type(p[2]), UID: p[3]}, nil
	}
	return Ref{}, ErrBadLocator
}

// ToolCallName is the function name shown to a model. It is <mcp>__<tool> when that is unique in
// the set the model can see, otherwise <host>__<mcp>__<tool>. Result is capped at 64 chars with a
// stable hash suffix, which is the limit most model APIs impose on tool names.
func ToolCallName(host, mcp, tool string, taken map[string]bool) string {
	name := mcp + "__" + tool
	if taken[name] {
		name = host + "__" + name
	}
	if len(name) > 64 {
		sum := sha1.Sum([]byte(name))
		name = name[:55] + "_" + fmt.Sprintf("%x", sum[:4])
	}
	return name
}
