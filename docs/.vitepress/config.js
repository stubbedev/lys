import { readdirSync } from 'node:fs'
import { defineConfig } from 'vitepress'

const repo = 'https://github.com/stubbedev/lys'

const generatedPages = (section, dir, skip = []) =>
  readdirSync(new URL(`../${section}/${dir}`, import.meta.url))
    .filter((f) => f.endsWith('.md'))
    .map((f) => f.slice(0, -3))
    .filter((name) => !skip.includes(name))
    .sort()
    .map((name) => ({ text: name, link: `/${dir}${name}` }))

const install = {
  text: 'Install',
  items: [
    { text: 'Overview', link: '/install/' },
    { text: 'NixOS', link: '/install/nixos' },
    { text: 'Debian and Ubuntu', link: '/install/debian' },
    { text: 'Fedora', link: '/install/fedora' },
    { text: 'Other systems', link: '/install/other' },
    { text: "What's new", link: '/install/whats-new' },
  ],
}

const sections = [
  {
    dir: 'shell',
    name: 'Shell',
    blurb: 'bar, launcher, notifications',
    sidebar: [
      {
        text: 'Everyday',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Everyday use', link: '/guide/everyday' },
          { text: 'NixOS', link: '/guide/getting-started-nixos' },
        ],
      },
      {
        text: 'Make it yours',
        items: [
          { text: 'Bars and layouts', link: '/guide/bars-and-layouts' },
          { text: 'Themes', link: '/guide/themes' },
          { text: 'Custom modules', link: '/guide/custom-modules' },
          { text: 'Custom icons', link: '/guide/custom-icons' },
          { text: 'Custom styles', link: '/guide/custom-styles' },
          { text: 'Editing the config', link: '/guide/editing-config' },
        ],
      },
      {
        text: 'Launcher',
        items: [
          { text: 'The search panel', link: '/guide/launcher' },
          { text: 'Files and mail', link: '/guide/launcher-files' },
          { text: 'Answers and text', link: '/guide/launcher-answers' },
          { text: 'Windows and sound', link: '/guide/launcher-desktop' },
          { text: 'AI chat', link: '/guide/launcher-ai' },
          { text: 'Scripts and rofi mode', link: '/guide/launcher-scripts' },
          { text: 'What it searches', link: '/guide/launcher-sources' },
        ],
      },
      {
        text: 'Config',
        collapsed: true,
        items: [
          { text: 'Overview', link: '/config/' },
          { text: 'Types', link: '/config/types' },
        ],
      },
      { text: 'Top-level sections', collapsed: true, items: generatedPages('shell', 'config/', ['index', 'types']) },
      { text: 'Bar modules', collapsed: true, items: generatedPages('shell', 'config/modules/') },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How the launcher works', link: '/guide/launcher-internals' },
          { text: 'D-Bus interfaces', link: '/guide/dbus' },
        ],
      },
    ],
  },
  {
    dir: 'wm',
    name: 'Window manager',
    blurb: 'tiling and workspaces',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'First steps', link: '/guide/getting-started' },
          { text: 'Arrange windows', link: '/guide/windows' },
          { text: 'Workspaces', link: '/guide/workspaces' },
          { text: 'Keys and gestures', link: '/guide/keys' },
          { text: 'Displays', link: '/guide/displays' },
          { text: 'Window rules', link: '/guide/rules' },
          { text: 'Look and motion', link: '/guide/look' },
          { text: 'Screen shaders', link: '/shaders' },
        ],
      },
      {
        text: 'Install and run',
        items: [
          { text: 'Install', link: '/guide/install' },
          { text: 'Starting it', link: '/guide/command-line' },
          { text: 'Upgrading in place', link: '/guide/upgrade' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'Config', link: '/config' },
          { text: 'Actions', link: '/actions' },
          { text: 'IPC', link: '/ipc' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'Scope', link: '/guide/scope' },
          { text: 'Architecture', link: '/architecture' },
          { text: 'Frame pacing', link: '/frame-pacing' },
          { text: 'Development', link: '/guide/contributing' },
        ],
      },
    ],
  },
  {
    dir: 'ctl',
    name: 'CLI',
    blurb: 'the desktop from a terminal',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'First steps', link: '/guide/getting-started' },
          { text: 'Keys, clicks and the bar', link: '/guide/keys-and-clicks' },
          { text: 'Scripts', link: '/guide/scripts' },
          { text: 'Moving from the old commands', link: '/reference/former-commands' },
        ],
      },
      { text: 'Reference', items: [{ text: 'Overview', link: '/reference/' }] },
      { text: 'Nouns', collapsed: true, items: generatedPages('ctl', 'reference/', ['index', 'former-commands']) },
    ],
  },
  {
    dir: 'login',
    name: 'Login',
    blurb: 'login and lock screen',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Change the login screen', link: '/guide/configuration' },
          { text: 'The lock screen', link: '/guide/lock-screen' },
          { text: 'Fingerprint, autologin', link: '/guide/sign-in' },
        ],
      },
      {
        text: 'Install',
        items: [
          { text: 'NixOS', link: '/install/nixos' },
          { text: 'Debian, Ubuntu and Fedora', link: '/install/packages' },
          { text: 'Other systems', link: '/install/other' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'PAM services', link: '/guide/pam' },
          { text: 'Command line', link: '/reference/cli' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/reference/architecture' },
          { text: 'The lock screen inside', link: '/reference/lock-screen' },
          { text: 'Development', link: '/reference/development' },
        ],
      },
    ],
  },
  {
    dir: 'settings',
    name: 'Settings',
    blurb: 'everything in one window',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Window manager settings', link: '/guide/window-manager' },
          { text: 'All pages', link: '/guide/pages' },
          { text: 'Install', link: '/guide/install' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/guide/how-it-works' },
          { text: 'Development', link: '/guide/development' },
        ],
      },
    ],
  },
  {
    dir: 'viewer',
    name: 'Viewer',
    blurb: 'pictures, videos, documents',
    sidebar: [
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'files',
    name: 'Files',
    blurb: 'file manager',
    sidebar: [
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'accounts',
    name: 'Accounts',
    blurb: 'mail, calendar and contacts accounts',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'The accounts file', link: '/file' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'calendar',
    name: 'Calendar',
    blurb: 'calendars, todos and reminders',
    sidebar: [
      {
        text: 'Use it',
        items: [
          { text: 'See and plan your days', link: '/window' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'contacts',
    name: 'Contacts',
    blurb: 'the people you write to and call',
    sidebar: [
      {
        text: 'Use it',
        items: [
          { text: 'Find and change contacts', link: '/window' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'notes',
    name: 'Notes',
    blurb: 'notes in plain Markdown files',
    sidebar: [
      {
        text: 'Use it',
        items: [
          { text: 'Write and find notes', link: '/window' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'agents',
    name: 'Agents',
    blurb: 'coding agents',
    sidebar: [
      {
        text: 'Use it',
        items: [
          { text: 'Work with agents', link: '/window' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'mail',
    name: 'Mail',
    blurb: 'mail service and client',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Read and write mail', link: '/client' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/service' },
        ],
      },
    ],
  },
  {
    dir: 'polkit',
    name: 'Polkit',
    blurb: 'admin password dialogs',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Install', link: '/guide/install' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'Configuration', link: '/guide/configuration' },
          { text: 'How it works', link: '/guide/how-it-works' },
          { text: 'Development', link: '/guide/development' },
        ],
      },
    ],
  },
  {
    dir: 'power',
    name: 'Power',
    blurb: 'battery and power profiles',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Battery use and sleep', link: '/energy' },
          { text: 'Automatic brightness', link: '/brightness' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'secrets',
    name: 'Secrets',
    blurb: 'keyring and Bitwarden',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'SSH and GnuPG', link: '/guide/ssh-and-gnupg' },
          { text: 'Bitwarden', link: '/guide/bitwarden' },
          { text: 'Options', link: '/guide/configuration' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How secrets are protected', link: '/guide/security' },
          { text: 'How it works', link: '/guide/how-it-works' },
          { text: 'Development', link: '/guide/development' },
        ],
      },
    ],
  },
  {
    dir: 'splash',
    name: 'Splash',
    blurb: 'the picture while it boots',
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Install', link: '/guide/install' },
          { text: 'Change how it looks', link: '/guide/configuration' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'Command line', link: '/guide/command-line' },
          { text: 'How it works', link: '/guide/how-it-works' },
          { text: 'Development', link: '/guide/development' },
        ],
      },
    ],
  },
  {
    dir: 'mcp',
    name: 'MCP',
    blurb: 'the desktop for AI assistants',
    sidebar: [
      {
        text: 'Reference',
        items: [
          { text: 'Tools', link: '/tools' },
        ],
      },
      {
        text: 'Internals',
        collapsed: true,
        items: [
          { text: 'How it works', link: '/how-it-works' },
        ],
      },
    ],
  },
  {
    dir: 'lib',
    name: 'Lib',
    blurb: 'rendering, Wayland, media',
    library: true,
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Overview and package map', link: '/overview' },
          { text: 'Development', link: '/development' },
        ],
      },
      {
        text: 'Packages',
        items: [
          { text: 'Rendering and GPU', link: '/rendering' },
          { text: 'Wayland', link: '/wayland' },
          { text: 'Media', link: '/media' },
          { text: 'System services', link: '/system' },
          { text: 'Archives', link: '/archives' },
          { text: 'Calendars and address books', link: '/dav' },
          { text: 'xkb', link: '/xkb' },
        ],
      },
      {
        text: 'Third party',
        collapsed: true,
        items: [
          { text: 'Patch policy', link: '/third-party/' },
          { text: 'argon2', link: '/third-party/argon2' },
          { text: 'godbus', link: '/third-party/godbus' },
          { text: 'gomath', link: '/third-party/gomath' },
          { text: 'jxl', link: '/third-party/jxl' },
          { text: 'libraw', link: '/third-party/libraw' },
          { text: 'oksvg', link: '/third-party/oksvg' },
          { text: 'onehtml', link: '/third-party/onehtml' },
          { text: 'onerender', link: '/third-party/onerender' },
          { text: 'rasterx', link: '/third-party/rasterx' },
          { text: 'smb2', link: '/third-party/smb2' },
          { text: 'typesetting', link: '/third-party/typesetting' },
          { text: 'vector', link: '/third-party/vector' },
          { text: 'vk', link: '/third-party/vk' },
          { text: 'wayland', link: '/third-party/wayland' },
        ],
      },
    ],
  },
  {
    dir: 'ui',
    name: 'UI',
    blurb: 'widget toolkit',
    library: true,
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Getting started', link: '/guide/getting-started' },
          { text: 'Widgets', link: '/widgets' },
          { text: 'Demos', link: '/guide/demos' },
          { text: 'Development', link: '/guide/development' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'Architecture', link: '/architecture' },
          { text: 'Application model', link: '/application-model' },
          { text: 'Components', link: '/components' },
          { text: 'Threading', link: '/threading' },
          { text: 'Input model', link: '/input-model' },
          { text: 'CSS', link: '/css' },
          { text: 'Appearance', link: '/appearance' },
          { text: 'Icons', link: '/icons' },
          { text: 'Accessibility', link: '/a11y' },
          { text: 'Inspector', link: '/inspector' },
          { text: 'Completeness', link: '/completeness' },
        ],
      },
    ],
  },
  {
    dir: 'desktop',
    name: 'Desktop',
    blurb: 'what the apps share',
    library: true,
    sidebar: [],
  },
]

const sectionSidebar = ({ dir, name, sidebar }) => [
  { text: name, items: [{ text: 'Overview', link: `/${dir}/` }] },
  ...sidebar.map((group) => ({
    ...group,
    items: group.items.map((item) => ({ ...item, link: `/${dir}${item.link}` })),
  })),
]

const menu = (text, list) => ({
  text,
  items: list.map(({ dir, name, blurb }) => ({ text: `${name}: ${blurb}`, link: `/${dir}/` })),
  activeMatch: `^/(${list.map(({ dir }) => dir).join('|')})/`,
})

const apps = sections.filter((s) => !s.library)
const libraries = sections.filter((s) => s.library)

export default defineConfig({
  title: 'lys',
  description: 'A Wayland desktop in pure Go: shell, compositor, login, settings and apps for files, mail, calendar, contacts, notes and coding agents.',
  base: '/lys/',
  cleanUrls: true,
  lastUpdated: true,
  srcExclude: ['node_modules/**'],
  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: '/lys/lys.svg' }]],
  markdown: { theme: { light: 'github-light', dark: 'tokyo-night' } },
  vite: { ssr: { noExternal: ['lys-docs-theme'] } },
  themeConfig: {
    logo: '/lys.svg',
    nav: [
      { text: 'Tour', link: '/tour' },
      { text: 'Install', link: '/install/', activeMatch: '^/install/' },
      menu('Apps', apps),
      menu('Libraries', libraries),
      { text: 'Development', link: '/development/', activeMatch: '^/development/' },
    ],
    sidebar: {
      '/install/': [install],
      ...Object.fromEntries(sections.map((s) => [`/${s.dir}/`, sectionSidebar(s)])),
    },
    socialLinks: [{ icon: 'github', link: repo }],
    footer: {
      message: 'Released under the MIT License.',
      copyright: 'Copyright 2026 lys contributors',
    },
    editLink: { pattern: `${repo}/edit/main/docs/:path`, text: 'Edit this page on GitHub' },
    outline: { level: [2, 3] },
    search: { provider: 'local' },
  },
})
