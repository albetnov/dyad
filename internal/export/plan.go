package export

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/pathscope"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

type parsedSnapshot struct {
	projectDescription string
	releases           []release.Release
	decisions          []decision.Decision
	tasks              []task.Task
	questions          []question.Question
	attachments        []attachment.Attachment
	files              []string
	source             snapshotSource
}

func validateHeader(snapshot Snapshot) error {
	if snapshot.Format != FormatName {
		return fmt.Errorf("%w: unsupported snapshot format %q", core.ErrInvalidInput, snapshot.Format)
	}
	if snapshot.Version != FormatVersion {
		return fmt.Errorf(
			"%w: unsupported snapshot version %d; this Dyad reads version %d",
			core.ErrInvalidInput,
			snapshot.Version,
			FormatVersion,
		)
	}
	if strings.TrimSpace(snapshot.Project.Name) == "" {
		return fmt.Errorf("%w: snapshot project name is required", core.ErrInvalidInput)
	}
	return nil
}

func parseSnapshot(snapshot Snapshot, source snapshotSource) (*parsedSnapshot, error) {
	parsed := &parsedSnapshot{source: source, projectDescription: snapshot.Project.Description}

	if source.open == nil && len(snapshot.Attachments) > 0 {
		return nil, fmt.Errorf(
			"%w: sanitized JSON snapshots cannot restore attachments; use a .dyadpack archive",
			core.ErrInvalidInput,
		)
	}

	releaseIDs := make(map[core.ReleaseID]bool, len(snapshot.Releases))
	versionTags := make(map[string]bool, len(snapshot.Releases))
	for _, item := range snapshot.Releases {
		parsedRelease, err := parseRelease(item)
		if err != nil {
			return nil, err
		}
		if releaseIDs[parsedRelease.ID] {
			return nil, fmt.Errorf("%w: duplicate release id %s", core.ErrInvalidInput, parsedRelease.ID)
		}
		if versionTags[parsedRelease.VersionTag] {
			return nil, fmt.Errorf(
				"%w: duplicate release version tag %q",
				core.ErrInvalidInput,
				parsedRelease.VersionTag,
			)
		}
		releaseIDs[parsedRelease.ID] = true
		versionTags[parsedRelease.VersionTag] = true
		parsed.releases = append(parsed.releases, parsedRelease)
	}

	decisionIDs := make(map[core.DecisionID]bool, len(snapshot.Decisions))
	for _, item := range snapshot.Decisions {
		parsedDecision, err := parseDecision(item)
		if err != nil {
			return nil, err
		}
		if decisionIDs[parsedDecision.ID] {
			return nil, fmt.Errorf("%w: duplicate decision id %s", core.ErrInvalidInput, parsedDecision.ID)
		}
		decisionIDs[parsedDecision.ID] = true
		parsed.decisions = append(parsed.decisions, parsedDecision)
	}

	taskIDs := make(map[core.TaskID]bool, len(snapshot.Tasks))
	for _, item := range snapshot.Tasks {
		parsedTask, err := parseTask(item)
		if err != nil {
			return nil, err
		}
		if taskIDs[parsedTask.ID] {
			return nil, fmt.Errorf("%w: duplicate task id %s", core.ErrInvalidInput, parsedTask.ID)
		}
		taskIDs[parsedTask.ID] = true
		parsed.tasks = append(parsed.tasks, parsedTask)
	}

	questionIDs := make(map[core.QuestionID]bool, len(snapshot.Questions))
	for _, item := range snapshot.Questions {
		parsedQuestion, err := parseQuestion(item)
		if err != nil {
			return nil, err
		}
		if questionIDs[parsedQuestion.ID] {
			return nil, fmt.Errorf("%w: duplicate question id %s", core.ErrInvalidInput, parsedQuestion.ID)
		}
		questionIDs[parsedQuestion.ID] = true
		parsed.questions = append(parsed.questions, parsedQuestion)
	}

	attachmentIDs := make(map[core.AttachmentID]bool, len(snapshot.Attachments))
	for _, item := range snapshot.Attachments {
		parsedAttachment, file, err := parseAttachment(item, source)
		if err != nil {
			return nil, err
		}
		if attachmentIDs[parsedAttachment.ID] {
			return nil, fmt.Errorf(
				"%w: duplicate attachment id %s",
				core.ErrInvalidInput,
				parsedAttachment.ID,
			)
		}
		attachmentIDs[parsedAttachment.ID] = true
		parsed.attachments = append(parsed.attachments, parsedAttachment)
		parsed.files = append(parsed.files, file)
	}

	if err := validateReferences(parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func parseRelease(item ReleaseSnapshot) (release.Release, error) {
	id, err := core.ParseReleaseID(item.ID)
	if err != nil {
		return release.Release{}, fmt.Errorf("snapshot release id: %w", err)
	}
	status, err := release.ParseStatus(item.Status)
	if err != nil {
		return release.Release{}, fmt.Errorf("snapshot release %s: %w", id, err)
	}
	name := strings.TrimSpace(item.Name)
	if name == "" {
		return release.Release{}, fmt.Errorf("%w: release %s name is required", core.ErrInvalidInput, id)
	}
	versionTag := strings.TrimSpace(item.VersionTag)
	if versionTag == "" {
		return release.Release{}, fmt.Errorf("%w: release %s version tag is required", core.ErrInvalidInput, id)
	}
	created, updated, err := parseTimes(id.String(), item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return release.Release{}, err
	}
	return release.Release{
		ID:           id,
		Number:       core.ReleaseNumber(id),
		Name:         name,
		VersionTag:   versionTag,
		GitCommit:    strings.TrimSpace(item.GitCommit),
		GitTag:       strings.TrimSpace(item.GitTag),
		GitRemoteURL: strings.TrimSpace(item.GitRemoteURL),
		Status:       status,
		Forced:       item.Forced,
		CutAt:        item.CutAt,
		CreatedAt:    created,
		UpdatedAt:    updated,
	}, nil
}

func parseDecision(item DecisionSnapshot) (decision.Decision, error) {
	id, err := core.ParseDecisionID(item.ID)
	if err != nil {
		return decision.Decision{}, fmt.Errorf("snapshot decision id: %w", err)
	}
	status, err := decision.ParseStatus(item.Status)
	if err != nil {
		return decision.Decision{}, fmt.Errorf("snapshot decision %s: %w", id, err)
	}
	title := strings.TrimSpace(item.Title)
	if title == "" {
		return decision.Decision{}, fmt.Errorf("%w: decision %s title is required", core.ErrInvalidInput, id)
	}
	chosen := strings.TrimSpace(item.Decision)
	if chosen == "" {
		return decision.Decision{}, fmt.Errorf("%w: decision %s text is required", core.ErrInvalidInput, id)
	}
	options, err := parseOptions(item.OptionsConsidered)
	if err != nil {
		return decision.Decision{}, fmt.Errorf("snapshot decision %s: %w", id, err)
	}
	scopes, err := pathscope.Normalize(item.PathScopes)
	if err != nil {
		return decision.Decision{}, fmt.Errorf("snapshot decision %s: %w", id, err)
	}
	supersedes, err := parseOptionalDecisionID(item.SupersedesID)
	if err != nil {
		return decision.Decision{}, fmt.Errorf("snapshot decision %s supersedes: %w", id, err)
	}
	supersededBy, err := parseOptionalDecisionID(item.SupersededByID)
	if err != nil {
		return decision.Decision{}, fmt.Errorf("snapshot decision %s superseded_by: %w", id, err)
	}
	if supersedes != nil && *supersedes == id {
		return decision.Decision{}, fmt.Errorf("%w: decision %s cannot supersede itself", core.ErrInvalidInput, id)
	}
	if supersededBy != nil && *supersededBy == id {
		return decision.Decision{}, fmt.Errorf("%w: decision %s cannot be superseded by itself", core.ErrInvalidInput, id)
	}
	created, updated, err := parseTimes(id.String(), item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return decision.Decision{}, err
	}
	return decision.Decision{
		ID:                id,
		Number:            core.DecisionNumber(id),
		Title:             title,
		Context:           strings.TrimSpace(item.Context),
		OptionsConsidered: options,
		Decision:          chosen,
		Consequences:      strings.TrimSpace(item.Consequences),
		PathScopes:        scopes,
		Status:            status,
		SupersedesID:      supersedes,
		SupersededByID:    supersededBy,
		DecidedAt:         item.DecidedAt,
		SupersededAt:      item.SupersededAt,
		CreatedAt:         created,
		UpdatedAt:         updated,
	}, nil
}

func parseTask(item TaskSnapshot) (task.Task, error) {
	id, err := core.ParseTaskID(item.ID)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task id: %w", err)
	}
	status, err := task.ParseStatus(item.Status)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task %s: %w", id, err)
	}
	title := strings.TrimSpace(item.Title)
	if title == "" {
		return task.Task{}, fmt.Errorf("%w: task %s title is required", core.ErrInvalidInput, id)
	}
	scopes, err := pathscope.Normalize(item.PathScopes)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task %s: %w", id, err)
	}
	criteria, err := parseCriteria(item.AcceptanceCriteria)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task %s: %w", id, err)
	}
	parent, err := parseOptionalTaskID(item.ParentID)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task %s parent: %w", id, err)
	}
	releaseID, err := parseOptionalReleaseID(item.ReleaseID)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task %s release: %w", id, err)
	}
	partialReason, err := parseOptionalDecisionID(item.PartialReasonDecisionID)
	if err != nil {
		return task.Task{}, fmt.Errorf("snapshot task %s partial reason: %w", id, err)
	}
	decisionIDs := make([]core.DecisionID, 0, len(item.DecisionIDs))
	seenDecisions := make(map[core.DecisionID]bool)
	for _, value := range item.DecisionIDs {
		parsed, err := core.ParseDecisionID(value)
		if err != nil {
			return task.Task{}, fmt.Errorf("snapshot task %s decision: %w", id, err)
		}
		if seenDecisions[parsed] {
			return task.Task{}, fmt.Errorf("%w: duplicate task decision %s", core.ErrInvalidInput, value)
		}
		seenDecisions[parsed] = true
		decisionIDs = append(decisionIDs, parsed)
	}
	if item.CompletionRatio == nil {
		if partialReason != nil {
			return task.Task{}, fmt.Errorf(
				"%w: task %s has a partial reason without a completion ratio",
				core.ErrInvalidInput,
				id,
			)
		}
	} else {
		if err := task.ValidateCompletionRatio(*item.CompletionRatio); err != nil {
			return task.Task{}, fmt.Errorf("snapshot task %s: %w", id, err)
		}
		if task.IsTerminal(status) {
			return task.Task{}, fmt.Errorf(
				"%w: terminal task %s cannot carry partial delivery",
				core.ErrInvalidInput,
				id,
			)
		}
	}
	created, updated, err := parseTimes(id.String(), item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return task.Task{}, err
	}
	return task.Task{
		ID:                      id,
		DecisionIDs:             decisionIDs,
		Number:                  core.TaskNumber(id),
		ParentID:                parent,
		Title:                   title,
		Description:             strings.TrimSpace(item.Description),
		PathScopes:              scopes,
		AcceptanceCriteria:      criteria,
		ReleaseID:               releaseID,
		Status:                  status,
		CompletionRatio:         cloneFloat(item.CompletionRatio),
		PartialReasonDecisionID: partialReason,
		ClaimedBy:               optionalText(item.ClaimedBy),
		ClaimedByHarness:        optionalText(item.ClaimedByHarness),
		ClaimedByModel:          optionalText(item.ClaimedByModel),
		ClaimedBySession:        optionalText(item.ClaimedBySession),
		ClaimedAt:               item.ClaimedAt,
		LastSummary:             strings.TrimSpace(item.LastSummary),
		CreatedAt:               created,
		UpdatedAt:               updated,
	}, nil
}

func parseQuestion(item QuestionSnapshot) (question.Question, error) {
	id, err := core.ParseQuestionID(item.ID)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question id: %w", err)
	}
	status, err := question.ParseStatus(item.Status)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question %s: %w", id, err)
	}
	priority, err := question.ParsePriority(item.Priority)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question %s: %w", id, err)
	}
	text := strings.TrimSpace(item.Question)
	if text == "" {
		return question.Question{}, fmt.Errorf("%w: question %s text is required", core.ErrInvalidInput, id)
	}
	scopes, err := pathscope.Normalize(item.PathScopes)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question %s: %w", id, err)
	}
	taskID, err := parseOptionalTaskID(item.TaskID)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question %s task: %w", id, err)
	}
	releaseID, err := parseOptionalReleaseID(item.ReleaseID)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question %s release: %w", id, err)
	}
	resolution, err := parseOptionalDecisionID(item.ResolutionDecisionID)
	if err != nil {
		return question.Question{}, fmt.Errorf("snapshot question %s resolution: %w", id, err)
	}
	switch status {
	case question.StatusOpen:
		if resolution != nil || item.ResolvedAt != nil {
			return question.Question{}, fmt.Errorf(
				"%w: open question %s cannot carry a resolution",
				core.ErrInvalidInput,
				id,
			)
		}
	case question.StatusResolved:
		if resolution == nil || item.ResolvedAt == nil {
			return question.Question{}, fmt.Errorf(
				"%w: resolved question %s requires a decision and resolved_at",
				core.ErrInvalidInput,
				id,
			)
		}
	}
	created, updated, err := parseTimes(id.String(), item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return question.Question{}, err
	}
	return question.Question{
		ID:                   id,
		Number:               core.QuestionNumber(id),
		TaskID:               taskID,
		ReleaseID:            releaseID,
		PathScopes:           scopes,
		Question:             text,
		Context:              strings.TrimSpace(item.Context),
		Priority:             priority,
		Status:               status,
		ResolutionDecisionID: resolution,
		ResolvedAt:           item.ResolvedAt,
		CreatedAt:            created,
		UpdatedAt:            updated,
	}, nil
}

func parseAttachment(item AttachmentSnapshot, source snapshotSource) (attachment.Attachment, string, error) {
	id, err := core.ParseAttachmentID(item.ID)
	if err != nil {
		return attachment.Attachment{}, "", fmt.Errorf("snapshot attachment id: %w", err)
	}
	var taskID *core.TaskID
	if item.TaskID != nil && strings.TrimSpace(*item.TaskID) != "" {
		parsed, err := core.ParseTaskID(*item.TaskID)
		if err != nil {
			return attachment.Attachment{}, "", fmt.Errorf("snapshot attachment %s task: %w", id, err)
		}
		taskID = &parsed
	}
	filename := strings.TrimSpace(item.Filename)
	if filename == "" {
		return attachment.Attachment{}, "", fmt.Errorf(
			"%w: attachment %s filename is required",
			core.ErrInvalidInput,
			id,
		)
	}
	created, _, err := parseTimes(id.String(), item.CreatedAt, item.CreatedAt)
	if err != nil {
		return attachment.Attachment{}, "", err
	}

	var supersededBy *core.AttachmentID
	if value := strings.TrimSpace(item.SupersededBy); value != "" {
		parsed, err := core.ParseAttachmentID(value)
		if err != nil {
			return attachment.Attachment{}, "", fmt.Errorf(
				"snapshot attachment %s successor: %w",
				id,
				err,
			)
		}
		if parsed == id {
			return attachment.Attachment{}, "", fmt.Errorf(
				"%w: attachment %s cannot supersede itself",
				core.ErrInvalidInput,
				id,
			)
		}
		supersededBy = &parsed
	}

	file := strings.TrimSpace(item.File)
	if source.open == nil && file != "" {
		return attachment.Attachment{}, "", fmt.Errorf(
			"%w: attachment %s carries a file in a JSON snapshot",
			core.ErrInvalidInput,
			id,
		)
	}
	if source.open != nil {
		if file == "" {
			return attachment.Attachment{}, "", fmt.Errorf(
				"%w: attachment %s has no payload in the archive",
				core.ErrInvalidInput,
				id,
			)
		}
		if !strings.HasPrefix(file, attachmentsEntry) || path.IsAbs(file) || strings.Contains(file, "..") {
			return attachment.Attachment{}, "", fmt.Errorf(
				"%w: attachment %s has an unsafe snapshot path %q",
				core.ErrInvalidInput,
				id,
				file,
			)
		}
	}

	return attachment.Attachment{
		ID:             id,
		TaskID:         taskID,
		Filename:       filename,
		MediaType:      strings.TrimSpace(item.MediaType),
		Size:           item.Size,
		Caption:        strings.TrimSpace(item.Caption),
		CreatedAt:      created,
		SupersededByID: supersededBy,
	}, file, nil
}

func validateReferences(parsed *parsedSnapshot) error {
	releases := make(map[core.ReleaseID]bool, len(parsed.releases))
	for _, item := range parsed.releases {
		releases[item.ID] = true
	}
	decisions := make(map[core.DecisionID]bool, len(parsed.decisions))
	decisionRecords := make(map[core.DecisionID]decision.Decision, len(parsed.decisions))
	for _, item := range parsed.decisions {
		decisions[item.ID] = true
		decisionRecords[item.ID] = item
	}
	tasks := make(map[core.TaskID]bool, len(parsed.tasks))
	for _, item := range parsed.tasks {
		for _, id := range item.DecisionIDs {
			if !decisions[id] {
				return fmt.Errorf("%w: task %s references missing decision %s", core.ErrInvalidInput, item.ID, id)
			}
			seen := make(map[core.DecisionID]bool)
			for {
				if seen[id] {
					return fmt.Errorf("%w: task %s references a decision supersession cycle", core.ErrInvalidInput, item.ID)
				}
				seen[id] = true
				current, ok := decisionRecords[id]
				if !ok {
					return fmt.Errorf("%w: task %s references missing decision %s", core.ErrInvalidInput, item.ID, id)
				}
				if current.Status == decision.StatusAccepted && current.SupersededByID == nil {
					break
				}
				if current.Status != decision.StatusSuperseded || current.SupersededByID == nil {
					return fmt.Errorf("%w: task %s references a decision without an accepted successor", core.ErrInvalidInput, item.ID)
				}
				id = *current.SupersededByID
			}
		}
		tasks[item.ID] = true
	}

	for _, item := range parsed.decisions {
		if item.SupersedesID != nil && !decisions[*item.SupersedesID] {
			return fmt.Errorf(
				"%w: decision %s references missing decision %s",
				core.ErrInvalidInput,
				item.ID,
				*item.SupersedesID,
			)
		}
		if item.SupersededByID != nil && !decisions[*item.SupersededByID] {
			return fmt.Errorf(
				"%w: decision %s references missing decision %s",
				core.ErrInvalidInput,
				item.ID,
				*item.SupersededByID,
			)
		}
	}
	for _, item := range parsed.tasks {
		if item.ParentID != nil && !tasks[*item.ParentID] {
			return fmt.Errorf(
				"%w: task %s references missing parent %s",
				core.ErrInvalidInput,
				item.ID,
				*item.ParentID,
			)
		}
		if item.ReleaseID != nil && !releases[*item.ReleaseID] {
			return fmt.Errorf(
				"%w: task %s references missing release %s",
				core.ErrInvalidInput,
				item.ID,
				*item.ReleaseID,
			)
		}
		if item.PartialReasonDecisionID != nil && !decisions[*item.PartialReasonDecisionID] {
			return fmt.Errorf(
				"%w: task %s references missing decision %s",
				core.ErrInvalidInput,
				item.ID,
				*item.PartialReasonDecisionID,
			)
		}
	}
	for _, item := range parsed.questions {
		if item.TaskID != nil && !tasks[*item.TaskID] {
			return fmt.Errorf(
				"%w: question %s references missing task %s",
				core.ErrInvalidInput,
				item.ID,
				*item.TaskID,
			)
		}
		if item.ReleaseID != nil && !releases[*item.ReleaseID] {
			return fmt.Errorf(
				"%w: question %s references missing release %s",
				core.ErrInvalidInput,
				item.ID,
				*item.ReleaseID,
			)
		}
		if item.ResolutionDecisionID != nil && !decisions[*item.ResolutionDecisionID] {
			return fmt.Errorf(
				"%w: question %s references missing decision %s",
				core.ErrInvalidInput,
				item.ID,
				*item.ResolutionDecisionID,
			)
		}
	}
	attachmentIDs := make(map[core.AttachmentID]bool, len(parsed.attachments))
	for _, item := range parsed.attachments {
		attachmentIDs[item.ID] = true
	}
	for _, item := range parsed.attachments {
		if item.TaskID != nil && !tasks[*item.TaskID] {
			return fmt.Errorf(
				"%w: attachment %s references missing task %s",
				core.ErrInvalidInput,
				item.ID,
				*item.TaskID,
			)
		}
		if item.SupersededByID != nil && !attachmentIDs[*item.SupersededByID] {
			return fmt.Errorf(
				"%w: attachment %s references missing successor %s",
				core.ErrInvalidInput,
				item.ID,
				*item.SupersededByID,
			)
		}
	}
	return validateParentCycles(parsed.tasks)
}

func validateParentCycles(tasks []task.Task) error {
	parents := make(map[core.TaskID]core.TaskID, len(tasks))
	for _, item := range tasks {
		if item.ParentID != nil {
			parents[item.ID] = *item.ParentID
		}
	}
	for _, item := range tasks {
		seen := map[core.TaskID]bool{item.ID: true}
		current := item.ID
		for {
			parent, ok := parents[current]
			if !ok {
				break
			}
			if seen[parent] {
				return fmt.Errorf(
					"%w: task parent cycle reaches %s",
					core.ErrInvalidInput,
					parent,
				)
			}
			seen[parent] = true
			current = parent
		}
	}
	return nil
}

func buildPlan(parsed *parsedSnapshot, inventory Inventory, target core.ProjectID, strategy Strategy) (importPlan, error) {
	plan := importPlan{
		Plan: Plan{
			ProjectID: target,
			Replace:   strategy == StrategyOverwrite,
		},
		attachmentFiles: make([]string, 0, len(parsed.attachments)),
	}
	if strategy == StrategyOverwrite ||
		(strategy == StrategyUpsert && strings.TrimSpace(parsed.projectDescription) != "") {
		description := parsed.projectDescription
		plan.ProjectDescription = &description
	}

	releaseIDs := make(map[core.ReleaseID]core.ReleaseID, len(parsed.releases))
	nextRelease := int64(inventory.MaxReleaseID) + 1
	for _, item := range parsed.releases {
		original := item.ID
		finalID, action := assignNumber(core.ReleaseNumber(original), inventory.ReleaseNumbers, &nextRelease, strategy)
		releaseIDs[original] = finalID
		item.ID = finalID
		item.Number = core.ReleaseNumber(original)
		item.ProjectID = target
		plan.Releases = append(plan.Releases, Record[release.Release]{Action: action, Value: item})
	}

	decisionIDs := make(map[core.DecisionID]core.DecisionID, len(parsed.decisions))
	nextDecision := int64(inventory.MaxDecisionID) + 1
	decisions := make([]Record[decision.Decision], 0, len(parsed.decisions))
	for _, item := range parsed.decisions {
		original := item.ID
		finalID, action := assignNumber(core.DecisionNumber(original), inventory.DecisionNumbers, &nextDecision, strategy)
		decisionIDs[original] = finalID
		item.ID = finalID
		item.Number = core.DecisionNumber(original)
		item.ProjectID = target
		decisions = append(decisions, Record[decision.Decision]{Action: action, Value: item})
	}
	for index := range decisions {
		item := &decisions[index].Value
		item.SupersedesID = mapOptionalDecisionID(item.SupersedesID, decisionIDs)
		item.SupersededByID = mapOptionalDecisionID(item.SupersededByID, decisionIDs)
	}
	plan.Decisions = decisions

	taskIDs := make(map[core.TaskID]core.TaskID, len(parsed.tasks))
	nextTask := int64(inventory.MaxTaskID) + 1
	tasks := make([]Record[task.Task], 0, len(parsed.tasks))
	for _, item := range parsed.tasks {
		original := item.ID
		finalID, action := assignNumber(core.TaskNumber(original), inventory.TaskNumbers, &nextTask, strategy)
		taskIDs[original] = finalID
		item.ID = finalID
		item.Number = core.TaskNumber(original)
		item.ProjectID = target
		tasks = append(tasks, Record[task.Task]{Action: action, Value: item})
	}
	for index := range tasks {
		item := &tasks[index].Value
		item.ParentID = mapOptionalTaskID(item.ParentID, taskIDs)
		item.ReleaseID = mapOptionalReleaseID(item.ReleaseID, releaseIDs)
		item.PartialReasonDecisionID = mapOptionalDecisionID(item.PartialReasonDecisionID, decisionIDs)
		for i, id := range item.DecisionIDs {
			item.DecisionIDs[i] = decisionIDs[id]
		}
	}
	plan.Tasks = tasks

	nextQuestion := int64(inventory.MaxQuestionID) + 1
	for _, item := range parsed.questions {
		original := item.ID
		finalID, action := assignNumber(core.QuestionNumber(original), inventory.QuestionNumbers, &nextQuestion, strategy)
		item.ID = finalID
		item.Number = core.QuestionNumber(original)
		item.ProjectID = target
		item.TaskID = mapOptionalTaskID(item.TaskID, taskIDs)
		item.ReleaseID = mapOptionalReleaseID(item.ReleaseID, releaseIDs)
		item.ResolutionDecisionID = mapOptionalDecisionID(item.ResolutionDecisionID, decisionIDs)
		plan.Questions = append(plan.Questions, Record[question.Question]{Action: action, Value: item})
	}

	nextAttachment := int64(inventory.MaxAttachmentID) + 1
	for index, item := range parsed.attachments {
		finalID, action := assignID(item.ID, inventory.AttachmentOwners, target, &nextAttachment, strategy)
		item.ID = finalID
		item.ProjectID = target
		if item.TaskID != nil {
			mapped := taskIDs[*item.TaskID]
			item.TaskID = &mapped
		}
		plan.Attachments = append(plan.Attachments, AttachmentRecord{
			Action: action,
			Value:  item,
		})
		plan.attachmentFiles = append(plan.attachmentFiles, parsed.files[index])
	}

	return plan, nil
}

func assignNumber[N ~int64, K ~int64](
	number N,
	existing map[N]K,
	next *int64,
	strategy Strategy,
) (K, Action) {
	key, exists := existing[number]
	if !exists {
		allocated := K(*next)
		*next++
		return allocated, ActionInsert
	}
	switch strategy {
	case StrategySkip:
		return key, ActionSkip
	case StrategyOverwrite:
		allocated := K(*next)
		*next++
		return allocated, ActionInsert
	default:
		return key, ActionUpdate
	}
}

func assignID[T ~int64](
	id T,
	owners map[T]core.ProjectID,
	target core.ProjectID,
	next *int64,
	strategy Strategy,
) (T, Action) {
	owner, exists := owners[id]
	if !exists {
		return id, ActionInsert
	}
	if owner == target {
		switch strategy {
		case StrategySkip:
			return id, ActionSkip
		case StrategyOverwrite:
			return id, ActionInsert
		default:
			return id, ActionUpdate
		}
	}

	allocated := T(*next)
	*next++
	return allocated, ActionInsert
}

func mapOptionalDecisionID(id *core.DecisionID, mapping map[core.DecisionID]core.DecisionID) *core.DecisionID {
	if id == nil {
		return nil
	}
	return new(mapping[*id])
}

func mapOptionalTaskID(id *core.TaskID, mapping map[core.TaskID]core.TaskID) *core.TaskID {
	if id == nil {
		return nil
	}
	return new(mapping[*id])
}

func mapOptionalReleaseID(id *core.ReleaseID, mapping map[core.ReleaseID]core.ReleaseID) *core.ReleaseID {
	if id == nil {
		return nil
	}
	return new(mapping[*id])
}

func parseOptionalTaskID(value *string) (*core.TaskID, error) {
	if value == nil {
		return nil, nil
	}
	id, err := core.ParseTaskID(*value)
	if err != nil {
		return nil, err
	}
	return new(id), nil
}

func parseOptionalDecisionID(value *string) (*core.DecisionID, error) {
	if value == nil {
		return nil, nil
	}
	id, err := core.ParseDecisionID(*value)
	if err != nil {
		return nil, err
	}
	return new(id), nil
}

func parseOptionalReleaseID(value *string) (*core.ReleaseID, error) {
	if value == nil {
		return nil, nil
	}
	id, err := core.ParseReleaseID(*value)
	if err != nil {
		return nil, err
	}
	return new(id), nil
}

func parseOptions(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	options := make([]string, 0, len(values))
	for _, value := range values {
		option := strings.TrimSpace(value)
		if option == "" {
			return nil, fmt.Errorf("%w: considered option text is required", core.ErrInvalidInput)
		}
		options = append(options, option)
	}
	return options, nil
}

func parseCriteria(values []AcceptanceCriterionSnapshot) ([]task.AcceptanceCriterion, error) {
	if len(values) == 0 {
		return nil, nil
	}
	criteria := make([]task.AcceptanceCriterion, 0, len(values))
	for _, value := range values {
		text := strings.TrimSpace(value.Text)
		if text == "" {
			return nil, fmt.Errorf("%w: acceptance criterion text is required", core.ErrInvalidInput)
		}
		criteria = append(criteria, task.AcceptanceCriterion{Text: text, Satisfied: value.Satisfied})
	}
	return criteria, nil
}

func parseTimes(id string, created, updated time.Time) (time.Time, time.Time, error) {
	if created.IsZero() {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"%w: record %s created_at is required",
			core.ErrInvalidInput,
			id,
		)
	}
	created = created.UTC()
	if updated.IsZero() {
		updated = created
	} else {
		updated = updated.UTC()
	}
	if updated.Before(created) {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"%w: record %s updated_at is before created_at",
			core.ErrInvalidInput,
			id,
		)
	}
	return created, updated, nil
}

func optionalText(value *string) *string {
	if value == nil {
		return nil
	}
	text := strings.TrimSpace(*value)
	if text == "" {
		return nil
	}
	return new(text)
}
