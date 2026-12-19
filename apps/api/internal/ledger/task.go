package ledger

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// TaskState is a per-Studio continuation, never an authority for ledger access.
// Only the live confirmation rows may be edited. Queries are hints, not calls.
type TaskState struct {
	Allocation *Allocation         `json:"allocation,omitempty"`
	Active     string              `json:"active,omitempty"`
	Focus      string              `json:"focus,omitempty"`
	Account    string              `json:"account,omitempty"`
	Query      []ToolCall          `json:"query,omitempty"`
	Waiting    map[string][]string `json:"waiting,omitempty"`
}

type taskEdit struct {
	Row    *int            `json:"row"`
	Remove bool            `json:"remove"`
	Set    json.RawMessage `json:"set"`
}

func (t *TaskState) advance(skill, output, request string, plan ChatPlan) {
	t.Active = skill
	if plan.Accounts == nil && plan.Drafts == nil && plan.Calls == nil {
		if t.Waiting == nil {
			t.Waiting = map[string][]string{}
		}
		turns := t.Waiting[skill]
		if len(turns) > 4 {
			turns = append(turns[:1], turns[len(turns)-3:]...)
		}
		t.Waiting[skill] = append(turns, request, plan.Notes)
		return
	}
	delete(t.Waiting, skill)
	switch output {
	case "calls":
		t.Query = plan.Calls
	case "drafts":
		t.Focus = plan.Task.Focus
	case "accounts":
		t.Account = plan.Task.Account
	}
}

// row 0 appends; positive numbers refer to the snapshot before any removals.
func applyEdits[T any](old []T, edits []taskEdit) ([]T, int, error) {
	rows := append([]T{}, old...)
	seen := map[int]bool{}
	removed := map[int]bool{}
	focus := -1
	for _, op := range edits {
		if op.Row == nil {
			return nil, 0, fmt.Errorf("请明确指定修改的行号。")
		}
		row := *op.Row
		if row < 0 || row > len(old) || seen[row] {
			return nil, 0, fmt.Errorf("待确认编号无效或重复，请重新指定第几项。")
		}
		if row > 0 {
			seen[row] = true
		}
		if op.Remove {
			if row == 0 || len(op.Set) > 0 {
				return nil, 0, fmt.Errorf("删除时请明确指定待确认编号。")
			}
			removed[row] = true
			continue
		}
		if len(op.Set) == 0 || op.Set[0] != '{' || string(op.Set) == "{}" {
			return nil, 0, fmt.Errorf("请具体说明需要修改的字段。")
		}
		i := row - 1
		if row == 0 {
			var blank T
			rows = append(rows, blank)
			i = len(rows) - 1
		}
		if draft, ok := any(&rows[i]).(*aiTxnDraft); ok {
			// A replacement postings array must not inherit omitted fields by position.
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(op.Set, &fields); err != nil || len(fields) == 0 {
				return nil, 0, fmt.Errorf("请说明需要修改的字段。")
			}
			for field := range fields {
				if strings.EqualFold(field, "postings") {
					draft.Postings = nil
				}
			}
			draft.Tags = append([]string(nil), draft.Tags...)
		}
		decoder := json.NewDecoder(strings.NewReader(string(op.Set)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&rows[i]); err != nil {
			return nil, 0, fmt.Errorf("修改字段无效，请核对待确认内容。")
		}
		focus = i
	}
	target := focus
	out := make([]T, 0, len(rows))
	for i, row := range rows {
		if removed[i+1] {
			if i < target {
				focus--
			}
			continue
		}
		out = append(out, row)
	}
	return out, focus, nil
}

func currentDrafts(rows []Transaction) []aiTxnDraft {
	result := make([]aiTxnDraft, len(rows))
	for i, row := range rows {
		d := aiTxnDraft{ID: row.ID, Date: row.Date, Payee: row.Payee, Narration: row.Narration, Tags: row.Tags}
		for _, p := range row.Postings {
			item := aiPosting{Account: p.Account}
			if p.Units != nil {
				item.Units.Number = p.Units.Number
				item.Units.Currency = p.Units.Currency
			}
			d.Postings = append(d.Postings, item)
		}
		result[i] = d
	}
	return result
}

func mergeChanges(output string, plan *ChatPlan, old []aiTxnDraft, accounts []AccountSuggestion) error {
	if plan.Edits != nil && (len(plan.Edits) == 0 || plan.Drafts != nil || plan.Accounts != nil || plan.Calls != nil || output == "calls") {
		return fmt.Errorf("修改请求不明确，请一次处理一种任务。")
	}
	if plan.Edits == nil {
		if len(old) > 0 && plan.Drafts != nil || len(accounts) > 0 && plan.Accounts != nil {
			return fmt.Errorf("为保留现有清单，请指定要新增、修改或删除的条目。")
		}
		return nil
	}
	if output == "drafts" {
		rows, focus, err := applyEdits(old, plan.Edits)
		if err != nil {
			return err
		}
		for i := range rows {
			if rows[i].ID == "" {
				rows[i].ID = uuid.NewString()
			}
		}
		if focus >= 0 {
			plan.Task.Focus = rows[focus].ID
		}
		plan.Drafts = rows
	} else {
		rows, focus, err := applyEdits(accounts, plan.Edits)
		if err != nil {
			return err
		}
		if focus >= 0 {
			plan.Task.Account = rows[focus].Account
		}
		plan.Accounts = rows
	}
	return nil
}
