export type Project = { id: string; name: string; rootPath: string; description: string };
export type TaskStatus = 'in_progress' | 'awaiting_review' | 'blocked' | 'unassigned' | 'done' | 'cancelled';
export type TaskRecord = {
  id: string; projectId: string; title: string; project: string; parentId: string; status: TaskStatus;
  summary: string; claimedBy: string; createdAt: string; updated: string; updatedAt: string; description: string;
  pathScopes: string[];
  criteria: { text: string; done: boolean }[];
  decisions: { id: string; title: string; status: string }[];
  questions: { id: string; title: string; status: string }[];
};
export type DecisionRecord = { id: string; projectId: string; title: string; context: string; decision: string; consequences: string; status: string; createdAt: string };
export type QuestionRecord = { id: string; projectId: string; question: string; context: string; priority: string; status: string; createdAt: string };
export type ReleaseRecord = { id: string; projectId: string; name: string; versionTag: string; status: string; createdAt: string };
export type AttachmentRecord = { id: string; projectId: string; filename: string; mediaType: string; size: number; caption: string; uri: string; superseded: boolean; createdAt: string };

async function request<T>(path: string, init: RequestInit = {}, reloadOnUnauthorized = true): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  if (init.body) headers.set('Content-Type', 'application/json');
  if (method !== 'GET' && method !== 'HEAD') headers.set('X-Dyad-Request', '1');
  const response = await fetch(path, { ...init, headers, credentials: 'same-origin' });
  if (response.status === 401 && path !== '/api/session') {
    if (reloadOnUnauthorized) window.location.reload();
    throw new Error('Session expired. Refreshing sign-in.');
  }
  if (!response.ok) throw new Error(await response.text() || `Request failed (${response.status})`);
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export const signIn = (code: string) => request<{ authenticated: boolean }>('/api/session', { method: 'POST', body: JSON.stringify({ code }) });
export const projects = () => request<Project[]>('/api/projects');
export const checkSession = () => request<Project[]>('/api/projects', {}, false);
export const tasks = async (project: Project): Promise<TaskRecord[]> => {
  const rows = await request<any[]>(`/api/projects/${encodeURIComponent(project.id)}/tasks`);
  return rows.map((row) => ({
    id: row.id, projectId: row.projectId, title: row.title, project: row.project, parentId: row.parentId ?? '', createdAt: row.createdAt,
    status: row.status, summary: row.lastSummary || row.description || 'No status summary yet.',
    description: row.description, pathScopes: row.pathScopes ?? [], claimedBy: row.claimedBy, updatedAt: row.updatedAt, updated: new Date(row.updatedAt).toLocaleString(),
    criteria: (row.criteria ?? []).map((criterion: any) => ({ text: criterion.text, done: criterion.satisfied })),
    decisions: row.decisions ?? [], questions: row.questions ?? [],
  }));
};
export const addTask = (project: Project, title: string, description: string) => request<TaskRecord>(`/api/projects/${encodeURIComponent(project.id)}`, { method: 'POST', body: JSON.stringify({ title, description }) });
export const updateTask = (task: TaskRecord, title: string, description: string, criteria: { text: string; satisfied: boolean }[], pathScopes: string[]) => request<TaskRecord>(`/api/projects/${encodeURIComponent(task.projectId)}/tasks/${encodeURIComponent(task.id)}`, { method: 'PATCH', body: JSON.stringify({ title, description, criteria, pathScopes }) });
export const changeStatus = (task: TaskRecord, status: TaskStatus, summary = '') => request<TaskRecord>(`/api/projects/${encodeURIComponent(task.projectId)}/tasks/${encodeURIComponent(task.id)}/status`, { method: 'POST', body: JSON.stringify({ status, summary }) });
export const claimTask = (task: TaskRecord, label: string) => request<TaskRecord>(`/api/projects/${encodeURIComponent(task.projectId)}/tasks/${encodeURIComponent(task.id)}/claim`, { method: 'POST', body: JSON.stringify({ label }) });
export const unclaimTask = (task: TaskRecord) => request<TaskRecord>(`/api/projects/${encodeURIComponent(task.projectId)}/tasks/${encodeURIComponent(task.id)}/unclaim`, { method: 'POST', body: '{}' });
export const deleteTask = (task: TaskRecord) => request<void>(`/api/projects/${encodeURIComponent(task.projectId)}/tasks/${encodeURIComponent(task.id)}`, { method: 'DELETE' });
export const updateProject = (project: Project, description: string) => request<Project>(`/api/projects/${encodeURIComponent(project.id)}`, { method: 'PATCH', body: JSON.stringify({ description }) });
export const decisions = (project: Project) => request<DecisionRecord[]>(`/api/projects/${encodeURIComponent(project.id)}/decisions`);
export const createDecision = (project: Project, input: { title: string; context: string; options: string[]; decision: string; consequences: string; pathScopes: string[] }) => request<DecisionRecord>(`/api/projects/${encodeURIComponent(project.id)}?kind=decision`, { method: 'POST', body: JSON.stringify(input) });
export const transitionDecision = (row: DecisionRecord, status: 'accepted' | 'rejected') => request<DecisionRecord>(`/api/projects/${encodeURIComponent(row.projectId)}/decisions/${encodeURIComponent(row.id)}/status`, { method: 'POST', body: JSON.stringify({ status }) });
export const questions = (project: Project) => request<QuestionRecord[]>(`/api/projects/${encodeURIComponent(project.id)}/questions`);
export const createQuestion = (project: Project, input: { question: string; context: string; priority: string; pathScopes: string[] }) => request<QuestionRecord>(`/api/projects/${encodeURIComponent(project.id)}?kind=question`, { method: 'POST', body: JSON.stringify(input) });
export const resolveQuestion = (row: QuestionRecord, decision: string, consequences: string) => request<QuestionRecord>(`/api/projects/${encodeURIComponent(row.projectId)}/questions/${encodeURIComponent(row.id)}/resolve`, { method: 'POST', body: JSON.stringify({ decision, consequences }) });
export const releases = (project: Project) => request<ReleaseRecord[]>(`/api/projects/${encodeURIComponent(project.id)}/releases`);
export const createRelease = (project: Project, name: string, versionTag: string) => request<ReleaseRecord>(`/api/projects/${encodeURIComponent(project.id)}?kind=release`, { method: 'POST', body: JSON.stringify({ name, versionTag }) });
export const cutRelease = (row: ReleaseRecord, force: boolean) => request<ReleaseRecord>(`/api/projects/${encodeURIComponent(row.projectId)}/releases/${encodeURIComponent(row.id)}/cut`, { method: 'POST', body: JSON.stringify({ force }) });
export const attachments = (project: Project) => request<AttachmentRecord[]>(`/api/projects/${encodeURIComponent(project.id)}/attachments`);
export async function uploadAttachment(project: Project, file: File, caption: string) {
  const form = new FormData(); form.set('file', file); form.set('caption', caption);
  const response = await fetch(`/api/projects/${encodeURIComponent(project.id)}/attachments`, { method:'POST', body:form, credentials:'same-origin', headers:{ 'X-Dyad-Request':'1' } });
  if (!response.ok) throw new Error(await response.text()); return response.json() as Promise<AttachmentRecord>;
}
export async function reviseAttachment(id: string, file: File, caption: string) {
  const form = new FormData(); form.set('file', file); form.set('caption', caption);
  const response = await fetch(`/api/attachments/${encodeURIComponent(id)}/update`, { method:'POST', body:form, credentials:'same-origin', headers:{ 'X-Dyad-Request':'1' } });
  if (!response.ok) throw new Error(await response.text()); return response.json() as Promise<AttachmentRecord>;
}
export async function readAttachment(id: string) {
  const record = await request<{ id:string; filename:string; mediaType:string; size:number; content:string }>(`/api/attachments/${encodeURIComponent(id)}/content`);
  const binary = atob(record.content); const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  return { ...record, blob:new Blob([bytes], { type:record.mediaType || 'application/octet-stream' }) };
}
export const deleteAttachment = (id: string) => request<void>(`/api/attachments/${encodeURIComponent(id)}`, { method:'DELETE' });
