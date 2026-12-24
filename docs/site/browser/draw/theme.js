// The look: even lines, neutral boxes on the page, and a role's colour as an
// accent on them. A role is [edge, tint, accent]: the line round a box, the fill
// of what a drawing lights, and icons, numbers and coloured words.

// Excalidraw's own numbers: 6 is Nunito and 3 Cascadia in its editor. In the
// pictures 6 is the site's Inter (draw.mjs). TITLE is 6 too, set heavier.
export const FONT = { body: 6, code: 3, title: 60 };
export const WEIGHT = { [FONT.title]: 600 };
export const SIZE = { heading: 24, title: 18.5, lesser: 16.5, body: 15, small: 15, code: 15 };
export const LINE = 1.35;
export const ROUND = 8;

export const ROLES = ['you', 'api', 'operator', 'git', 'agent', 'ui', 'fence', 'plain'];

export const THEMES = {
  light: {
    page: '#ffffff', ink: '#16191d', text: '#454c54', quiet: '#5c646d', surface: '#ffffff', panel: '#f6f7f9', edge: '#d3d8de', arrow: '#6b747e', tile: null,
    code: { page: '#f6f7f9', line: '#d3d8de', key: '#1f5fa8', text: '#2f353b', comment: '#5c646d', prompt: '#2b7a3f' },
    you: ['#9cc3ea', '#eaf3fc', '#1b66b3'], api: ['#93cdd6', '#e6f6f8', '#0b7285'], operator: ['#bfb0ee', '#f2effd', '#5f3dc4'],
    git: ['#9fd0ac', '#eaf7ed', '#2b7a3f'], agent: ['#efb793', '#fdf1e8', '#b0440d'], ui: ['#e3c476', '#fdf6e0', '#855000'],
    fence: ['#efabab', '#fdeeee', '#c22f2f'], plain: ['#d3d8de', '#f1f3f5', '#525a63'],
  },
  dark: {
    page: '#111111', ink: '#f2f4f6', text: '#c5cbd2', quiet: '#a3abb4', surface: '#1b1d20', panel: '#161719', edge: '#3b4047', arrow: '#8d96a0', tile: '#ffffff',
    code: { page: '#161719', line: '#3b4047', key: '#85bdf5', text: '#d9dde2', comment: '#a3abb4', prompt: '#7fd197' },
    you: ['#2f5f8f', '#15293d', '#7db8f0'], api: ['#28626c', '#10292e', '#6ccbd9'], operator: ['#5c4a99', '#251e3f', '#b09df5'],
    git: ['#34694a', '#152a1c', '#7fd197'], agent: ['#8a5230', '#33200f', '#f5a76c'], ui: ['#75601f', '#2c250d', '#ecc75a'],
    fence: ['#8c4040', '#371a1a', '#f28d8d'], plain: ['#3b4047', '#24272b', '#c5cbd2'],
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
export const WIDTH = { wide: 880, phone: 336 };

// The shapes that only arrange others: nothing is drawn for them.
export const BARE = ['row', 'column', 'space', 'map'];

// What a legend says of each role. Plain is what has none.
export const LEGEND = {
  you: 'You', operator: 'The operator', agent: 'Agents', git: 'Repository and CI', api: 'API', ui: 'UI', fence: 'The fence',
};
export const SMALLEST = 11;
export const MOST_WORDS = 110;
export const MOST_WORDS_IN_BOX = 24;
