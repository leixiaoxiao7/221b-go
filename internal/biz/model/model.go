package model

import (
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

type Name struct{ Text, Lang string }

type Subject struct {
	Names    []Name
	IDNoHash string
	Accounts []string
}

type Txn struct {
	TxnID, From, To string
	AmountMinor     int64
	Currency        string
	BookedAt        time.Time
}

type Document struct {
	DocID     string
	Languages []string
}

type Alert struct {
	AlertID, TenantID, Source, CaseKey string
	OccurredAt                         time.Time
	Subjects                           []Subject
	Txns                               []Txn
	Documents                          []Document
}

type CaseState string

const (
	StateNew             CaseState = "NEW"
	StateInvestigating   CaseState = "INVESTIGATING"
	StatePendingReview   CaseState = "PENDING_REVIEW"
	StatePendingApproval CaseState = "PENDING_APPROVAL"
	StateClosedSTR       CaseState = "CLOSED_STR"
	StateClosedFP        CaseState = "CLOSED_FP"
)

// Open reports whether s is not a terminal state.
func (s CaseState) Open() bool {
	return s != StateClosedSTR && s != StateClosedFP
}

type Evidence struct {
	ID, Kind, RefID   string
	Summary           map[string]string
	Status, CreatedBy string
	CreatedAt         time.Time
}

type Ref struct{ Kind, ID string }

type Claim struct {
	Text      string
	Refs      []Ref
	ProblemID string
}

type Finding struct {
	RunID, Typology string
	Claims          []Claim
	ReportDraftMD   string
}

type Case struct {
	ID, TenantID, CaseKey       string
	State                       CaseState
	Version                     int64
	Evidence                    []Evidence
	Finding                     *Finding
	SubmittedBy, Recommendation string
	CreatedAt, UpdatedAt        time.Time
}

type CaseAck struct {
	CaseID  string
	Outcome string
	At      time.Time
}

type Event struct {
	Seq                      int64
	TenantID, CaseID         string
	Type, ActorSub, ActorAct string
	Payload                  map[string]any
	PrevHash, Hash           []byte
	Ephemeral                bool
	At                       time.Time
}

type Node struct {
	ID, Kind, Label string
	Attrs           map[string]string
}

type Edge struct {
	ID, Kind, From, To, TxnID string
	AmountMinor               int64
	Currency                  string
	BookedAt                  time.Time
	Attrs                     map[string]string
}

type Path struct{ NodeIDs, EdgeIDs, TxnIDs []string }

type AgentRun struct {
	RunID, CaseID, ThreadID, Status, StartedBy string
	StartedAt                                  time.Time
}

// Clock supplies the current time.
type Clock interface{ Now() time.Time }

// IDGen mints ids. Production uses UUIDGen. Tests return case-1, run-1, and so on.
type IDGen interface{ New(prefix string) string }

// SystemClock is the wall clock in UTC.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

// UUIDGen prefixes a random id.
type UUIDGen struct{}

func (UUIDGen) New(prefix string) string { return prefix + "-" + uuid.NewString() }

// NormLatin lowercases s and drops spaces and punctuation. CJK characters stay.
func NormLatin(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func AccountNodeID(account string) string { return "acct:" + account }

func SubjectIDNode(idNoHash string) string { return "subj:id:" + idNoHash }

func SubjectNameNode(enName string) string { return "subj:name:" + NormLatin(enName) }

func TxnEdgeID(txnID string) string { return "txn:" + txnID }

func OwnsEdgeID(subjNodeID, acctNodeID string) string {
	return "owns:" + subjNodeID + "->" + acctNodeID
}

// CandEdgeID joins the two node ids in lexicographic order.
func CandEdgeID(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return "cand:" + a + b
}

// FirstEN returns the first English name on the subject.
func FirstEN(sub Subject) string {
	for _, n := range sub.Names {
		if n.Lang == "en" && n.Text != "" {
			return n.Text
		}
	}
	return ""
}

// SubjectNodeID chooses the frozen id for a subject. The bool is false when
// the subject has neither an id hash nor an English name.
func SubjectNodeID(sub Subject) (string, bool) {
	if sub.IDNoHash != "" {
		return SubjectIDNode(sub.IDNoHash), true
	}
	if en := FirstEN(sub); en != "" {
		return SubjectNameNode(en), true
	}
	return "", false
}
