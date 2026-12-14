import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitepress'

const repo = 'https://github.com/davidamunga/tie'
const modules = fileURLToPath(new URL('../node_modules/', import.meta.url))
// The logo, the mark and the demo GIF are served from docs/assets, the folder the README uses.
const assets = fileURLToPath(new URL('../../docs/assets/', import.meta.url))

// The site renders the Markdown in docs/, so the guide has one source: the same files that
// GitHub shows. Edit the pages in docs/, not here.
export default defineConfig({
  title: 'tie',
  description:
    'Keep what a native iOS app and a native Android app share in one place: versions, strings and icons.',
  base: '/tie/',
  srcDir: '../docs',
  srcExclude: ['guide.md', 'spikes/**', 'promo/**', 'demo/**'],
  // GitHub shows a folder's README.md; the site needs index.md.
  rewrites: { 'guide/README.md': 'guide/index.md' },
  cleanUrls: true,
  lastUpdated: true,
  // The pages are in docs/, outside this folder, so imports from them would not find
  // site/node_modules on their own.
  vite: {
    publicDir: assets,
    resolve: {
      alias: [{ find: /^vue(\/.*)?$/, replacement: `${modules}vue$1` }],
    },
  },
  // The site has one look: light, on the paper colour of the logo.
  appearance: false,
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/tie/tie-mark.svg' }],
    ['meta', { name: 'theme-color', content: '#F5F3EE' }],
  ],
  markdown: {
    config(md) {
      // Links from the guide to the repo's own files (README, CHANGELOG) go to GitHub.
      const render = md.renderer.rules.link_open
      md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
        const href = tokens[idx].attrGet('href') ?? ''
        const m = href.match(/^(?:\.\.\/)+([A-Za-z_.-]+\.md)(#.*)?$/)
        if (m && !href.includes('guide/')) {
          tokens[idx].attrSet('href', m[1] === 'README.md' ? `${repo}#readme` : `${repo}/blob/main/${m[1]}${m[2] ?? ''}`)
        }
        return render ? render(tokens, idx, options, env, self) : self.renderToken(tokens, idx, options)
      }
    },
  },
  themeConfig: {
    logo: { src: '/tie-logo.svg', alt: 'tie' },
    siteTitle: false,
    nav: [
      { text: 'Guide', link: '/guide/' },
      { text: 'Changelog', link: `${repo}/blob/main/CHANGELOG.md` },
      { text: 'Releases', link: `${repo}/releases` },
    ],
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Overview', link: '/guide/' },
          { text: 'Set up tie', link: '/guide/setup' },
          { text: 'Versions', link: '/guide/versions' },
          { text: 'Strings', link: '/guide/strings' },
          { text: 'Icons', link: '/guide/icons' },
          { text: 'Generated files and tie check', link: '/guide/check' },
          { text: 'tie.json reference', link: '/guide/reference' },
        ],
      },
    ],
    outline: { level: [2, 3] },
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: repo }],
    editLink: { pattern: `${repo}/edit/main/docs/:path`, text: 'Edit this page on GitHub' },
    footer: { message: 'Released under the MIT License.' },
  },
})
