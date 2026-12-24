// The look of docs/images/how-it-works.excalidraw: a colour per role, for the
// light theme and the dark one. A role is [stroke, fill].

export const FONT = { title: 5, body: 6, code: 8 }; // Excalifont, Nunito, Comic Shanns
export const SIZE = { heading: 28, title: 21, body: 16, small: 15, code: 14.5 };
export const LINE = 1.3;

export const ROLES = ['you', 'api', 'operator', 'git', 'agent', 'ui', 'fence', 'plain'];

export const THEMES = {
  light: {
    page: '#ffffff', ink: '#1e1e1e', text: '#343a40', quiet: '#5c636a', inner: '#ffffff', tile: null,
    code: { page: '#f8f9fa', line: '#868e96', key: '#1864ab', text: '#343a40', comment: '#5c636a', prompt: '#2b8a3e' },
    you: ['#1971c2', '#e7f5ff'], api: ['#0c8599', '#e3fafc'], operator: ['#6741d9', '#f3f0ff'],
    git: ['#2f9e44', '#ebfbee'], agent: ['#e8590c', '#fff4e6'], ui: ['#f08c00', '#fff9db'],
    fence: ['#e03131', '#fff5f5'], plain: ['#868e96', '#f8f9fa'],
    // The same roles as letters: dark enough to read on their own fill.
    letters: { you: '#1864ab', api: '#0b7285', operator: '#5f3dc4', git: '#2b8a3e', agent: '#b8440a', ui: '#8f5200', fence: '#c92a2a', plain: '#495057' },
  },
  dark: {
    page: '#111111', ink: '#f1f3f5', text: '#dee2e6', quiet: '#adb5bd', inner: '#17191c', tile: '#ffffff',
    code: { page: '#1a1d21', line: '#868e96', key: '#74c0fc', text: '#dee2e6', comment: '#adb5bd', prompt: '#69db7c' },
    you: ['#4dabf7', '#10253a'], api: ['#3bc9db', '#0c2a30'], operator: ['#9775fa', '#221b3d'],
    git: ['#51cf66', '#13291a'], agent: ['#ff922b', '#33200f'], ui: ['#fcc419', '#2f270b'],
    fence: ['#ff6b6b', '#371a1a'], plain: ['#868e96', '#1c1f23'],
    letters: { you: '#74c0fc', api: '#66d9e8', operator: '#b197fc', git: '#69db7c', agent: '#ffa94d', ui: '#ffd43b', fence: '#ff8787', plain: '#ced4da' },
  },
};

// The words an author knows for the icons of static/icons.
export const ICONS = {
  person: 'user', people: 'users', you: 'user', pr: 'git-pull-request', 'pull-request': 'git-pull-request',
  issue: 'circle-dot', merge: 'git-merge', branch: 'git-branch', document: 'file-text', doc: 'file-text',
  spec: 'file-text', code: 'file-code', time: 'clock', money: 'coins', coin: 'coins', cost: 'coins', secret: 'key',
  yes: 'circle-check', no: 'circle-x', chat: 'message-circle', comment: 'message-circle', release: 'tag',
  deploy: 'rocket', alert: 'bell', warning: 'triangle-alert', review: 'eye', build: 'hammer', repository: 'folder-git-2',
  repo: 'folder-git-2', loop: 'repeat', retry: 'repeat', test: 'test-tube', ci: 'list-checks', checks: 'list-checks',
  chart: 'chart-column', idea: 'lightbulb', phone: 'smartphone', operator: 'settings', agent: 'bot', web: 'globe',
};

// How wide the site shows a drawing beside its menus on a common screen, and
// on a phone, in pixels. The letters must stay readable at that size.
export const SHOWN = { wide: 672, phone: 342 };
export const WIDTH = { wide: 840, phone: 336 };

// The shapes that only arrange others: nothing is drawn for them.
export const BARE = ['row', 'column', 'space', 'map'];

// What a legend says of each role. Plain is what has none.
export const LEGEND = {
  you: 'You', operator: 'The operator', agent: 'Agents', git: 'Repository and CI', api: 'API', ui: 'UI', fence: 'The fence',
};
export const SMALLEST = 11;
export const MOST_WORDS = 110;
export const MOST_WORDS_IN_BOX = 24;
