package ledger

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/beancount-gs/api/internal/agent"
	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/db"
)

type ChatMessage = agent.Message

func (s *Service) PlanChat(ctx context.Context, l db.Ledger, messages []ChatMessage, drafts []Transaction, accounts []AccountSuggestion, task TaskState, user string) (ChatPlan, error) {
	return s.planSkill(ctx, l, messages, drafts, accounts, "", task, user)
}

func (s *Service) planSkill(ctx context.Context, l db.Ledger, messages []ChatMessage, drafts []Transaction, accounts []AccountSuggestion, pinned string, task TaskState, user string) (ChatPlan, error) {
	var plan ChatPlan
	if s.AI == nil || !s.AI.Enabled() {
		return plan, ai.ErrNotConfigured
	}
	registry, _, err := s.SkillSnapshot(ctx, l.ID)
	if err != nil {
		return plan, err
	}
	skill, notes, err := registry.Select(ctx, s.AI, messages, pinned, len(drafts), len(accounts), agent.RoutingState{Active: task.Active, Waiting: task.Waiting, HasQuery: len(task.Query) > 0})
	if err != nil || notes != "" {
		return ChatPlan{Notes: notes, Task: task}, err
	}
	previous := currentDrafts(drafts)
	input := map[string]any{"history": messages, "clarification": task.Waiting[skill.ID]}
	if skill.Output == "allocation" {
		input["previousAllocation"] = task.Allocation
	}
	if skill.Output == "calls" {
		input["previousQuery"] = task.Query
	}
	if skill.Output == "drafts" {
		for i, d := range previous {
			if task.Focus != "" && d.ID == task.Focus {
				input["focusRow"] = i + 1
			}
		}
	}
	if skill.Output == "accounts" {
		for i, a := range accounts {
			if task.Account != "" && a.Account == task.Account {
				input["focusRow"] = i + 1
			}
		}
	}
	var book accountBook
	var names []string
	if skill.Output != "calls" {
		book, err = readBook(l.DataPath)
		if err != nil {
			return plan, err
		}
		input["pendingAccounts"] = accounts
		if skill.Output == "drafts" || skill.Output == "allocation" {
			input["currentDrafts"] = previous
			input["ledgerAccounts"] = book.context()
		} else {
			names = make([]string, 0, len(book))
			for name := range book {
				names = append(names, name)
			}
			sort.Strings(names)
			input["existingAccounts"] = names
		}
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	if skill.ID == "bookkeeping" && user != "" && s.Store != nil {
		date := now.Format("2006-01-02")
		memory, err := s.memory(ctx, l.ID, user, book, date)
		if err != nil {
			return ChatPlan{}, err
		}
		text := messages[len(messages)-1].Content
		for i, msg := range task.Waiting[skill.ID] {
			if i%2 == 0 {
				text += "\n" + msg
			}
		}
		if hints := memory.hints(book, date, text); len(hints) > 0 {
			input["memory"] = hints
		}
	}
	if err = skill.Run(ctx, s.AI, now.Format("2006-01-02"), l.OperatingCurrency, input, &plan); err != nil {
		return ChatPlan{}, err
	}
	if skill.Output == "allocation" {
		request := messages[len(messages)-1].Content
		if plan.Drafts != nil || plan.Edits != nil || plan.Calls != nil || plan.Accounts != nil {
			return ChatPlan{Task: task, Notes: "折旧插件只接受计划参数。"}, nil
		}
		if plan.Allocation != nil {
			plan, err = s.allocationPlan(ctx, l, *plan.Allocation, request, previous, book, now)
			if err != nil {
				return ChatPlan{}, err
			}
		}
		if plan.Allocation != nil {
			task.Active = skill.ID
			delete(task.Waiting, skill.ID)
			snapshot := *plan.Allocation
			snapshot.PostMonth = ""
			task.Allocation = &snapshot
			if plan.Task.Focus != "" {
				task.Focus = plan.Task.Focus
			}
		} else {
			if plan.Notes == "" {
				plan.Notes = "请补充折旧计划参数。"
			}
			task.advance(skill.ID, skill.Output, request, plan)
		}
		plan.Task = task
		return plan, nil
	}
	if plan.Allocation != nil {
		return ChatPlan{Task: task, Notes: "当前技能不支持折旧。"}, nil
	}
	if e := mergeChanges(skill.Output, &plan, previous, accounts); e != nil {
		plan = ChatPlan{Notes: e.Error()}
	} else {
		for i := range plan.Drafts {
			d := &plan.Drafts[i]
			if d.Date == "" {
				d.Date = now.Format("2006-01-02")
			}
			if d.ID == "" {
				d.ID = uuid.NewString()
			}
		}
		if len(plan.Drafts) == 1 {
			plan.Task.Focus = plan.Drafts[0].ID
		}
		if len(plan.Accounts) == 1 {
			plan.Task.Account = plan.Accounts[0].Account
		}
		plan = validatePlan(skill, plan, l, book, names)
	}
	task.advance(skill.ID, skill.Output, messages[len(messages)-1].Content, plan)
	plan.Task = task
	return plan, nil
}

func validatePlan(skill agent.Skill, plan ChatPlan, l db.Ledger, book accountBook, names []string) ChatPlan {
	reject := ChatPlan{Notes: "技能返回了不支持的操作，未执行。请重新描述需求。"}
	if plan.Drafts != nil && skill.Output != "drafts" || plan.Accounts != nil && skill.Output != "accounts" || plan.Calls != nil && skill.Output != "calls" {
		return reject
	}
	if plan.Drafts == nil && plan.Accounts == nil && plan.Calls == nil && strings.TrimSpace(plan.Notes) == "" {
		return reject
	}
	if plan.Calls != nil {
		if len(plan.Calls) == 0 || len(plan.Calls) > 6 {
			return reject
		}
		for _, call := range plan.Calls {
			if !slices.Contains(skill.Tools, call.Tool) {
				return reject
			}
		}
	}
	for _, d := range plan.Drafts {
		for i, p := range d.Postings {
			currency := p.Units.Currency
			if currency == "" {
				currency = l.OperatingCurrency
			}
			name, e := book.resolve(p.Account, d.Date, currency)
			if e != nil {
				return ChatPlan{Notes: e.Error()}
			}
			d.Postings[i].Account = name
		}
		txn, ok := buildAiTransaction(l, d)
		if !ok {
			return ChatPlan{Notes: "分录不完整，请补充交易信息。"}
		}
		if e := book.check(txn); e != nil {
			return ChatPlan{Notes: mapPostingError(e) + "。请补充或更正交易信息。"}
		}
	}
	if len(plan.Accounts) > 0 {
		for _, a := range plan.Accounts {
			if validateAccountName(strings.TrimSpace(a.Account)) != nil || !validCurrencies(strings.TrimSpace(a.Currency)) {
				return ChatPlan{Notes: "开户清单含无效账户名或币种，请核对后重试。"}
			}
		}
		filtered := filterSuggestions(plan.Accounts, names)
		if plan.Edits != nil && len(filtered) != len(plan.Accounts) {
			return ChatPlan{Notes: "修改后有账户重名或已开户，请核对名称，原清单已保留。"}
		}
		plan.Accounts = filtered
		if len(plan.Accounts) == 0 {
			return ChatPlan{Notes: "没有可新增的账户，请检查账户是否已经存在。"}
		}
	}
	return plan
}

// Legacy API routes use the same skill and validation as Studio.
func (s *Service) AiRecordBatch(ctx context.Context, l db.Ledger, text string, user string) ([]Transaction, string, error) {
	plan, err := s.planSkill(ctx, l, []ChatMessage{{Role: "user", Content: text}}, nil, nil, "bookkeeping", TaskState{}, user)
	if err != nil {
		return nil, "", err
	}
	if len(plan.Drafts) == 0 {
		return nil, "", proposalError(plan.Notes)
	}
	return plan.Transactions(l), plan.Notes, nil
}
func (s *Service) AiRecord(ctx context.Context, l db.Ledger, text string, user string) (Transaction, string, error) {
	txns, notes, err := s.AiRecordBatch(ctx, l, text, user)
	if err != nil {
		return Transaction{}, "", err
	}
	if len(txns) != 1 {
		return Transaction{}, "", errors.New("请只描述一笔交易或使用批量记账")
	}
	return txns[0], notes, nil
}
func (s *Service) AiAccounts(ctx context.Context, l db.Ledger, text string, user string) ([]AccountSuggestion, string, error) {
	plan, err := s.planSkill(ctx, l, []ChatMessage{{Role: "user", Content: text}}, nil, nil, "accounts", TaskState{}, user)
	if err != nil {
		return nil, "", err
	}
	if len(plan.Accounts) == 0 {
		return nil, "", proposalError(plan.Notes)
	}
	return plan.Accounts, plan.Notes, nil
}

func proposalError(notes string) error {
	if notes == "" {
		notes = "没有可用的建议，请补充信息"
	}
	return errors.New(notes)
}

func (s *Service) SkillSnapshot(ctx context.Context, id string) (*agent.Registry, []agent.Info, error) {
	if s.Store == nil {
		return s.Skills.Snapshot(nil, nil)
	}
	packages, flags, err := s.Store.SkillSettings(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return s.Skills.Snapshot(packages, flags)
}
