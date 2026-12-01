export type TaskStatus = 'in_progress' | 'awaiting_review' | 'blocked' | 'unassigned';

export interface TaskRecord {
  id: string;
  title: string;
  project: string;
  status: TaskStatus;
  summary: string;
  claimedBy: string;
  updated: string;
  criteria: { text: string; done: boolean }[];
  decisions: { id: string; title: string }[];
  questions: { id: string; title: string; priority: string }[];
}

export const sampleTasks: TaskRecord[] = [
  {
    id: 'TSK-214',
    title: 'Keep web and TUI task actions aligned',
    project: 'Dyad',
    status: 'in_progress',
    summary: 'Verify status changes and partial completion follow the same service rules across Dyad interfaces.',
    claimedBy: 'codex',
    updated: 'Updated 4 min ago',
    criteria: [
      { text: 'Task status actions use the shared transition rules.', done: true },
      { text: 'Partial work retains a clear remaining-work summary.', done: true },
      { text: 'Changes stay visible in the project ledger.', done: false },
    ],
    decisions: [
      { id: 'DEC-96', title: 'Terminal statuses clear partial tracking.' },
      { id: 'DEC-93', title: 'Claims remain advisory metadata.' },
    ],
    questions: [],
  },
  {
    id: 'TSK-209',
    title: 'Document local network serving',
    project: 'Atlas API',
    status: 'awaiting_review',
    summary: 'Describe how the local web listener starts and what its access code grants.',
    claimedBy: 'review-agent',
    updated: 'Updated 12 min ago',
    criteria: [
      { text: 'The access code is described as a gate, not an identity.', done: true },
      { text: 'The local network address is explained.', done: true },
    ],
    decisions: [{ id: 'DEC-108', title: 'Keep the database local-first.' }],
    questions: [
      { id: 'Q-31', title: 'Should the listener support an explicit bind address?', priority: 'High' },
    ],
  },
  {
    id: 'TSK-207',
    title: 'Add project status filters',
    project: 'Northstar CLI',
    status: 'unassigned',
    summary: 'Let a developer narrow the queue to active, held, or unassigned records.',
    claimedBy: 'Unclaimed',
    updated: 'Updated yesterday',
    criteria: [
      { text: 'Filters show their current selection in text.', done: false },
      { text: 'The queue remains usable at phone width.', done: false },
    ],
    decisions: [],
    questions: [],
  },
  {
    id: 'TSK-203',
    title: 'Resolve the release metadata mismatch',
    project: 'Dyad',
    status: 'blocked',
    summary: 'Find the accepted release metadata contract before changing the record shape.',
    claimedBy: 'agent-07',
    updated: 'Updated 2 hours ago',
    criteria: [
      { text: 'Record the unresolved contract as an open question.', done: true },
      { text: 'Resume only after the question is resolved.', done: false },
    ],
    decisions: [],
    questions: [
      { id: 'Q-28', title: 'Which release field is authoritative?', priority: 'Critical' },
    ],
  },
];

export const sampleProjects = [
  { name: 'Dyad', open: 12, active: 3, held: 2, updated: 'Updated 4 min ago' },
  { name: 'Atlas API', open: 8, active: 2, held: 1, updated: 'Updated 12 min ago' },
  { name: 'Northstar CLI', open: 5, active: 1, held: 0, updated: 'Updated yesterday' },
];

export const sampleReleases = [
  { id: 'REL-12', project: 'Dyad', version: '0.4.0', status: 'Planned', summary: 'Web interface and local network access' },
  { id: 'REL-08', project: 'Atlas API', version: '2.1.0', status: 'Blocked', summary: 'Waiting on the release metadata decision' },
  { id: 'REL-06', project: 'Northstar CLI', version: '1.8.0', status: 'Cut', summary: 'Current stable line' },
];
