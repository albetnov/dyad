package previewtui

import tea "charm.land/bubbletea/v2"

func (m *Model) openActions() {
	task, ok := m.selectedTask()
	if !ok {
		m.message = "Select a task first"
		return
	}
	if m.data.CoordinatorErr != nil {
		m.message = m.data.CoordinatorErr.Remediation
		return
	}
	actions := make([]operation, 0, 6)
	add := func(action Action) { actions = append(actions, operation{action: action, taskID: task.Document.ID}) }
	if task.Lease != nil {
		if task.ClaimStale {
			add(ActionRecoverTask)
		} else {
			add(ActionHeartbeat)
			if task.RevisionChanged {
				add(ActionAcceptRevision)
			} else {
				add(ActionRelease)
				if task.Status == "in_progress" || task.Status == "awaiting_review" {
					add(ActionReview)
					add(ActionBlock)
					add(ActionComplete)
					add(ActionCancel)
				}
			}
		}
	} else if task.Ready || task.Status == "awaiting_review" {
		add(ActionClaim)
	} else if task.Status == "done" || task.Status == "cancelled" {
		add(ActionReopen)
	}
	if len(actions) == 0 {
		m.message = "No guarded action is available for this task state"
		return
	}
	m.actions = actions
	m.selected = 0
	m.page = pageActions
}

func (m Model) chooseAction(op operation) (tea.Model, tea.Cmd) {
	confirm := func(title, body string) (tea.Model, tea.Cmd) {
		m.page = pageTask
		m.actions = nil
		m.confirm = &confirmation{title: title, body: body, then: op}
		return m, nil
	}
	switch op.action {
	case ActionComplete:
		return confirm("COMPLETE TASK", "Mark this task done only if every criterion and dependency is satisfied? Current validation and the live lease are checked again before the write.")
	case ActionBlock:
		return confirm("BLOCK TASK", "Move this task to blocked through the coordinator? The current document digest and lease are checked before the write.")
	case ActionCancel:
		return confirm("CANCEL TASK", "Move this task to cancelled? This is a guarded terminal transition.")
	case ActionReopen:
		return confirm("REOPEN TASK", "Return this terminal task to the unassigned queue using its current reviewed digest?")
	case ActionAcceptRevision:
		return confirm("ACCEPT CURRENT REVISION", "The task file changed outside Dyad. Confirm that you reviewed the current file; the coordinator will bind your lease to its exact digest without rewriting the source.")
	case ActionRecoverTask:
		return confirm("RECOVER STALE CLAIM", "Confirm the former owner has stopped. The stale lease will be released and the task returned to unassigned.")
	case ActionReview:
		return confirm("SEND TO REVIEW", "Move this task to awaiting_review through the coordinator?")
	case ActionClaim:
		m.message = "Claiming task…"
	case ActionHeartbeat:
		m.message = "Renewing claim…"
	case ActionRelease:
		m.message = "Releasing claim…"
	}
	m.actions = nil
	m.page = pageTask
	m.busy = true
	return m, m.operationCmd(op)
}

func (m Model) selectActionKey(key string, task Task) (tea.Model, tea.Cmd) {
	if m.data.CoordinatorErr != nil {
		m.message = m.data.CoordinatorErr.Remediation
		return m, nil
	}
	if task.ClaimStale {
		m.message = "Task claim is stale; open actions and recover it after confirming the former owner stopped"
		return m, nil
	}
	var action Action
	switch key {
	case "c":
		if !task.Ready && task.Status != "awaiting_review" {
			m.message = "Only ready or awaiting-review tasks can be claimed"
			return m, nil
		}
		action = ActionClaim
	case "h":
		if task.Lease == nil {
			m.message = "Task has no active claim to renew"
			return m, nil
		}
		action = ActionHeartbeat
	case "e":
		if task.Lease == nil || !task.RevisionChanged {
			m.message = "No externally changed task revision is awaiting review"
			return m, nil
		}
		action = ActionAcceptRevision
	case "u":
		if task.Lease == nil || task.RevisionChanged {
			m.message = "Review and accept the current task revision before releasing its claim"
			return m, nil
		}
		action = ActionRelease
	case "x":
		if task.Lease == nil || task.RevisionChanged {
			m.message = "Review and accept the current task revision before completion"
			return m, nil
		}
		action = ActionComplete
	case "b":
		if task.Lease == nil || task.RevisionChanged {
			m.message = "Review and accept the current task revision before changing its status"
			return m, nil
		}
		action = ActionBlock
	case "v":
		if task.Lease == nil || task.RevisionChanged {
			m.message = "Review and accept the current task revision before changing its status"
			return m, nil
		}
		action = ActionReview
	case "o":
		action = ActionReopen
	default:
		return m, nil
	}
	op := operation{action: action, taskID: task.Document.ID}
	return m.chooseAction(op)
}

func (m Model) actionKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.page = pageTask
		m.actions = nil
		return m, nil
	case "up", "k":
		m.selected = max(0, m.selected-1)
		return m, nil
	case "down", "j":
		m.selected = min(max(0, len(m.actions)-1), m.selected+1)
		return m, nil
	case "enter":
		if len(m.actions) > 0 {
			return m.chooseAction(m.actions[max(0, min(m.selected, len(m.actions)-1))])
		}
	}
	return m, nil
}
