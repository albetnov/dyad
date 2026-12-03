import { Title } from '@solidjs/meta';
import { For, Show, createEffect, createMemo, createSignal } from 'solid-js';
import { attachments, createDecision, createQuestion, decisions, deleteAttachment, projects, questions, readAttachment, resolveQuestion, reviseAttachment, transitionDecision, uploadAttachment, type AttachmentRecord, type DecisionRecord, type Project, type QuestionRecord } from '../data/api';

const matchCountLabel = (count: number) => count === 1 ? '1 match' : `${count} matches`;

export default function Records() {
  const [projectList, setProjectList] = createSignal<Project[]>([]);
  const [selectedProject, setSelectedProject] = createSignal('');
  const [decisionRows, setDecisionRows] = createSignal<DecisionRecord[]>([]);
  const [questionRows, setQuestionRows] = createSignal<QuestionRecord[]>([]);
  const [attachmentRows, setAttachmentRows] = createSignal<AttachmentRecord[]>([]);
  const [searchQuery, setSearchQuery] = createSignal('');
  const [showDecision, setShowDecision] = createSignal(false);
  const [showQuestion, setShowQuestion] = createSignal(false);
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal('');
  const [decisionTitle, setDecisionTitle] = createSignal('');
  const [decisionText, setDecisionText] = createSignal('');
  const [decisionContext, setDecisionContext] = createSignal('');
  const [questionText, setQuestionText] = createSignal('');
  const [questionContext, setQuestionContext] = createSignal('');
  const [resolutionText, setResolutionText] = createSignal<Record<string, string>>({});
  const [resolutionConsequences, setResolutionConsequences] = createSignal<Record<string, string>>({});
  const [file, setFile] = createSignal<File>();
  const [caption, setCaption] = createSignal('');

  const refresh = async () => {
    try { setError(''); const list = await projects(); setProjectList(list); if (!selectedProject() && list[0]) setSelectedProject(list[0].id); }
    catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not load records.'); }
  };
  createEffect(() => undefined, () => { void refresh(); });
  createEffect(() => projectList().find((item) => item.id === selectedProject()), (project) => { if (!project) return;
    void loadRecords(project).catch((cause) => setError(cause instanceof Error ? cause.message : 'Could not load records.'));
  });
  const normalizedQuery = () => searchQuery().trim().toLowerCase();
  const matchesSearch = (...values: string[]) => { const query = normalizedQuery(); return !query || values.some((value) => value.toLowerCase().includes(query)); };
  const visibleDecisions = createMemo(() => decisionRows().filter((row) => matchesSearch(row.id, row.title, row.status, row.context, row.decision, row.consequences)));
  const visibleQuestions = createMemo(() => questionRows().filter((row) => matchesSearch(row.id, row.question, row.context, row.priority, row.status)));
  const visibleAttachments = createMemo(() => attachmentRows().filter((row) => matchesSearch(row.id, row.filename, row.caption, row.mediaType, row.superseded ? 'superseded' : 'current')));
  const project = () => projectList().find((item) => item.id === selectedProject());
  const addDecision = async (event: SubmitEvent) => { event.preventDefault(); const p = project(); if (!p) return; setBusy(true); try { await createDecision(p, { title:decisionTitle(), context:decisionContext(), options:[], decision:decisionText(), consequences:'', pathScopes:[] }); setDecisionTitle(''); setDecisionText(''); setDecisionContext(''); setShowDecision(false); await loadRecords(p); } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not create decision.'); } finally { setBusy(false); } };
  const addQuestion = async (event: SubmitEvent) => { event.preventDefault(); const p = project(); if (!p) return; setBusy(true); try { await createQuestion(p, { question:questionText(), context:questionContext(), priority:'medium', pathScopes:[] }); setQuestionText(''); setQuestionContext(''); setShowQuestion(false); await loadRecords(p); } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not create question.'); } finally { setBusy(false); } };
  const loadRecords = async (p: Project) => { const [d,q,a] = await Promise.all([decisions(p), questions(p), attachments(p)]); setDecisionRows(d); setQuestionRows(q); setAttachmentRows(a); };
  const resolve = async (row: QuestionRecord) => { const p = resolutionText()[row.id]?.trim(); if (!p) return; setBusy(true); try { await resolveQuestion(row,p,resolutionConsequences()[row.id] ?? ''); const project = projectList().find((item) => item.id === row.projectId); if (project) await loadRecords(project); } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not resolve question.'); } finally { setBusy(false); } };
  const upload = async (event: SubmitEvent) => { event.preventDefault(); const p=project(), selected=file(); if(!p || !selected) return; setBusy(true); try { await uploadAttachment(p,selected,caption()); setFile(undefined); setCaption(''); await loadRecords(p); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not upload attachment.'); } finally { setBusy(false); } };
  const download = async (row: AttachmentRecord) => { try { const item=await readAttachment(row.id); const url=URL.createObjectURL(item.blob); const link=document.createElement('a'); link.href=url; link.download=item.filename; link.click(); URL.revokeObjectURL(url); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not read attachment.'); } };

  return <main class="page secondary-page"><Title>Records · Dyad</Title>
    <section class="page-heading"><div><h1>Records</h1><p>Keep the why and the unknowns beside the work.</p></div><label class="project-filter"><span>Project</span><select aria-label="Choose project" value={selectedProject()} onChange={(e) => setSelectedProject(e.currentTarget.value)}><For each={projectList()}>{(item) => <option value={item.id}>{item.name}</option>}</For></select></label></section>
    <Show when={error()}><p class="form-error" role="alert">{error()}</p></Show>
    <label class="page-search"><span class="visually-hidden">Search decisions, questions, and attachments</span><input class="search-field" type="search" placeholder="Search decisions, questions, files" value={searchQuery()} onInput={(e) => setSearchQuery(e.currentTarget.value)} /></label>
    <Show when={normalizedQuery() && visibleDecisions().length + visibleQuestions().length + visibleAttachments().length === 0}><div class="queue-state" role="status"><h3>No matching records</h3><p>Try a different search term or clear your search.</p><button class="text-action" type="button" onClick={() => setSearchQuery('')}>Clear search</button></div></Show>
    <section class="record-library"><header class="pane-heading"><h2>Decisions <small>{searchQuery().trim() ? matchCountLabel(visibleDecisions().length) : decisionRows().length}</small></h2><button class="record-action" onClick={() => setShowDecision(!showDecision())}>＋ Add decision</button></header>
      <Show when={showDecision()}><form class="task-compose" onSubmit={addDecision}><label>Title<input required value={decisionTitle()} onInput={(e) => setDecisionTitle(e.currentTarget.value)} /></label><label>Context<textarea rows={2} value={decisionContext()} onInput={(e) => setDecisionContext(e.currentTarget.value)} /></label><label>Decision<input required value={decisionText()} onInput={(e) => setDecisionText(e.currentTarget.value)} /></label><button class="primary-action" disabled={busy()}>Record proposed decision</button></form></Show>
      <div class="data-list"><For each={visibleDecisions()}>{(row) => <article class="data-row decision-row"><div class="decision-copy"><div class="decision-meta"><span class="record-id">{row.id}</span><span class={`status-tag decision-status ${row.status}`}>{row.status}</span></div><h2>{row.title}</h2><div class="decision-outcome"><span class="decision-field-label">Decision</span><p>{row.decision}</p></div><Show when={row.context}><div class="decision-context"><span class="decision-field-label">Context</span><p>{row.context}</p></div></Show></div><Show when={row.status === 'proposed'}><div class="inline-actions decision-actions"><button class="text-action" disabled={busy()} onClick={async () => { await transitionDecision(row,'accepted'); const p=project(); if(p) await loadRecords(p); }}>Accept</button><button class="text-action" disabled={busy()} onClick={async () => { await transitionDecision(row,'rejected'); const p=project(); if(p) await loadRecords(p); }}>Reject</button></div></Show></article>}</For></div>
    </section>
    <section class="record-library"><header class="pane-heading"><h2>Questions <small>{searchQuery().trim() ? matchCountLabel(visibleQuestions().length) : `${questionRows().filter((q) => q.status === 'open').length} open`}</small></h2><button class="record-action" onClick={() => setShowQuestion(!showQuestion())}>＋ Add question</button></header>
      <Show when={showQuestion()}><form class="task-compose" onSubmit={addQuestion}><label>Question<input required value={questionText()} onInput={(e) => setQuestionText(e.currentTarget.value)} /></label><label>Context<textarea rows={2} value={questionContext()} onInput={(e) => setQuestionContext(e.currentTarget.value)} /></label><button class="primary-action" disabled={busy()}>Add open question</button></form></Show>
      <div class="data-list"><For each={visibleQuestions()}>{(row) => <article class="data-row question-row"><div><span class="mono-label">{row.id} · {row.priority} priority · {row.status}</span><h2>{row.question}</h2><p>{row.context}</p></div><Show when={row.status === 'open'}><details class="resolve-details"><summary>Resolve</summary><label>Accepted decision<input value={resolutionText()[row.id] ?? ''} onInput={(e) => setResolutionText({ ...resolutionText(), [row.id]:e.currentTarget.value })} /></label><label>Consequences<input value={resolutionConsequences()[row.id] ?? ''} onInput={(e) => setResolutionConsequences({ ...resolutionConsequences(), [row.id]:e.currentTarget.value })} /></label><button class="primary-action" disabled={busy() || !resolutionText()[row.id]} onClick={() => void resolve(row)}>Resolve with decision</button></details></Show></article>}</For><Show when={!normalizedQuery() && decisionRows().length + questionRows().length === 0}><p class="empty-message">No decision or question records in this project yet.</p></Show></div>
    </section>
    <section class="record-library"><header class="pane-heading"><h2>Attachments <small>{searchQuery().trim() ? matchCountLabel(visibleAttachments().length) : attachmentRows().length}</small></h2></header>
      <form class="attachment-upload" onSubmit={upload}><label>Choose file<input type="file" required onChange={(e) => setFile(e.currentTarget.files?.[0])} /></label><label>Caption<input value={caption()} onInput={(e) => setCaption(e.currentTarget.value)} placeholder="What should a reader know about this file?" /></label><button class="primary-action" disabled={busy() || !file()}>Upload attachment</button></form>
      <div class="data-list"><For each={visibleAttachments()}>{(row) => <article class="data-row"><div><span class="mono-label">{row.id} · {Math.ceil(row.size / 1024)} KB · {row.mediaType}</span><h2>{row.filename}</h2><p>{row.caption || row.uri}</p></div><div class="inline-actions"><button class="record-action" disabled={busy()} onClick={() => void download(row)}>Download</button><label class="visually-hidden" for={`revise-${row.id}`}>Upload a new revision for {row.filename}</label><input id={`revise-${row.id}`} type="file" hidden onChange={async (e) => { const input=e.currentTarget; const selected=input.files?.[0]; if(!selected) return; setBusy(true); try { await reviseAttachment(row.id,selected,row.caption); const p=project(); if(p) await loadRecords(p); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not revise attachment.'); } finally { setBusy(false); input.value=''; } }} /><button class="record-action" disabled={busy()} onClick={() => document.getElementById(`revise-${row.id}`)?.click()}>New revision</button><button class="text-action destructive-action" disabled={busy()} onClick={async () => { if(!window.confirm(`Delete ${row.id} and its revision chain?`)) return; try { await deleteAttachment(row.id); const p=project(); if(p) await loadRecords(p); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not delete attachment.'); } }}>Delete</button></div></article>}</For><Show when={!searchQuery().trim() && !attachmentRows().length}><p class="empty-message">No project attachments yet.</p></Show></div>
    </section>
  </main>;
}
