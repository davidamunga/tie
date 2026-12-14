<script setup lang="ts">
import { ref } from 'vue'
import { withBase } from 'vitepress'

const brew = 'brew install davidamunga/tap/tie'
const copied = ref(false)

async function copy() {
  await navigator.clipboard.writeText(brew)
  copied.value = true
  setTimeout(() => (copied.value = false), 1600)
}

// What the user edits, and what tie writes from it on each platform. The same table as the
// README's "What tie does".
const rows = [
  {
    name: 'Versions',
    link: '/guide/versions',
    edit: ['versions.json'],
    ios: ['Version.xcconfig'],
    android: ['version.properties'],
    note: 'Bump both apps with one command, or fix one app alone with --platform.',
  },
  {
    name: 'Strings',
    link: '/guide/strings',
    edit: ['strings/<locale>/<area>.json'],
    ios: ['Tie.xcstrings'],
    android: ['values*/tie_strings.xml', 'xml/tie_locales_config.xml'],
    note: 'i18next JSON with plurals, placeholders and comments for translators.',
  },
  {
    name: 'Icons',
    link: '/guide/icons',
    edit: ['icons/<app>.png'],
    ios: ['AppIcon.appiconset', 'an icon set for each badge'],
    android: ['launcher icons', 'badged icons per build type', 'the Play Store icon'],
    note: 'One 1024 px image. Badges mark debug and internal builds.',
  },
]

const steps = [
  { cmd: 'tie init', text: 'Finds the apps by their project files and writes tie.json.' },
  { cmd: 'tie sync', text: 'Writes the version files, the strings and the icons.' },
  { cmd: 'tie doctor', text: 'Names the project settings that still need a change, with the fix.' },
  { cmd: 'tie check', text: 'Goes in CI. It fails when a generated file drifts from its source.' },
]
</script>

<template>
  <div class="tie-home">
    <!-- Hero: the headline on the left, the mark on the right. -->
    <section class="hero">
      <div class="hero-text">
        <p class="eyebrow">For a native iOS app and a native Android app</p>
        <h1 class="title">Two native apps,<br />in&nbsp;step.</h1>
        <p class="lead">
          Keep the versions, strings and icons that your apps share in one place at the root of
          the repository. tie writes the files that Xcode and Gradle read, and
          <code>tie check</code> fails CI when they drift.
        </p>

        <div class="install">
          <span class="prompt" aria-hidden="true">$</span>
          <code>{{ brew }}</code>
          <button type="button" class="copy" @click="copy" :aria-label="copied ? 'Copied' : 'Copy the command'">
            {{ copied ? 'Copied' : 'Copy' }}
          </button>
        </div>

        <div class="actions">
          <a class="btn primary" :href="withBase('/guide/setup')">Get started</a>
          <a class="btn" :href="withBase('/guide/')">Read the guide</a>
          <a class="text-link" href="https://github.com/davidamunga/tie">GitHub ↗</a>
        </div>
      </div>

      <figure class="mark" aria-label="The tie mark: a blue wing for iOS and a green wing for Android, tied by the sources in the middle.">
        <svg viewBox="0 0 120 120" role="img" aria-hidden="true">
          <path class="wing ios" d="M11 34C11 27.3333 14 25.3333 20 28C28.6667 36.6667 36 42.3333 42 45C44.6667 46 46 48 46 51V69C46 72 44.6667 74 42 75C36 77.6667 28.6667 83.3333 20 92C14 94.6667 11 92.6667 11 86V34Z" />
          <path class="wing android" d="M109 34C109 27.3333 106 25.3333 100 28C91.3333 36.6667 84 42.3333 78 45C75.3333 46 74 48 74 51V69C74 72 75.3333 74 78 75C84 77.6667 91.3333 83.3333 100 92C106 94.6667 109 92.6667 109 86V34Z" />
          <path class="knot" d="M62 45H58C53.5817 45 50 48.5817 50 53V67C50 71.4183 53.5817 75 58 75H62C66.4183 75 70 71.4183 70 67V53C70 48.5817 66.4183 45 62 45Z" />
        </svg>
        <figcaption class="mark-labels">
          <span class="l-ios">Xcode</span>
          <span class="l-src">your sources</span>
          <span class="l-android">Gradle</span>
        </figcaption>
      </figure>
    </section>

    <!-- The ledger: what you edit, and what tie writes on each side. -->
    <section class="ledger" aria-labelledby="ledger-title">
      <header class="section-head">
        <h2 id="ledger-title">You edit one copy. tie writes both.</h2>
        <p>
          The generated files are in each platform's own format, exactly as Xcode and the Android
          plugin write them. You commit them, so a build needs nothing but the project.
        </p>
      </header>

      <div class="table" role="table">
        <div class="tr th" role="row">
          <span role="columnheader"></span>
          <span role="columnheader">You edit</span>
          <span role="columnheader" class="h-ios">tie writes for iOS</span>
          <span role="columnheader" class="h-android">tie writes for Android</span>
        </div>
        <div v-for="row in rows" :key="row.name" class="tr" role="row">
          <span class="area" role="cell">
            <a :href="withBase(row.link)">{{ row.name }}</a>
            <small>{{ row.note }}</small>
          </span>
          <span class="files src" role="cell" data-label="You edit">
            <code v-for="f in row.edit" :key="f">{{ f }}</code>
          </span>
          <span class="files ios" role="cell" data-label="iOS">
            <code v-for="f in row.ios" :key="f">{{ f }}</code>
          </span>
          <span class="files android" role="cell" data-label="Android">
            <code v-for="f in row.android" :key="f">{{ f }}</code>
          </span>
        </div>
      </div>
    </section>

    <!-- tie check in CI, with its real output. -->
    <section class="check" aria-labelledby="check-title">
      <div class="check-text">
        <h2 id="check-title">Drift stops the build, with the fix.</h2>
        <p>
          <code>tie check</code> compares each generated file with its source. A stale file, a
          missing file or a hand edit fails CI, and each line names the file and the command that
          fixes it.
        </p>
        <ul>
          <li>Every command has <code>--json</code>, for scripts and coding agents.</li>
          <li>Exit code 0 when all is current, 1 when something needs a fix.</li>
          <li>One platform, or only versions, is a full use of tie.</li>
        </ul>
        <a class="text-link" :href="withBase('/guide/check')">How tie check works →</a>
      </div>

      <pre class="terminal" aria-label="Output of tie check with three problems"><span class="t-prompt">$</span> tie check
<span class="t-bad">✗</span> android/app/src/main/res/values/tie_strings.xml  <span class="t-dim">stale: the sources changed since it was written</span>
  <span class="t-fix">→ run tie sync strings</span>
<span class="t-bad">✗</span> ios/Notes/Resources/Tie.xcstrings  <span class="t-dim">stale: the sources changed since it was written</span>
  <span class="t-fix">→ run tie sync strings</span>
<span class="t-bad">✗</span> ios/Notes/Version.xcconfig  <span class="t-dim">edited: changed by hand since tie wrote it; edit the sources instead</span>
  <span class="t-fix">→ run tie sync versions</span>

3 problems to fix.</pre>
    </section>

    <!-- The demo. -->
    <section class="demo" aria-labelledby="demo-title">
      <h2 id="demo-title" class="visually-hidden">tie in a terminal</h2>
      <img
        :src="withBase('/demo.gif')"
        width="1280"
        height="720"
        loading="lazy"
        alt="tie init finds an iOS app and an Android app, and tie sync writes their files. After a change to a string, tie check names the two stale files and tie sync strings updates them. tie bump minor moves both apps to 2.4.0, then tie bump patch --platform android moves only Android to 2.4.1. A hand edit to Version.xcconfig fails tie check with the fix, and tie sync versions makes the check pass."
      />
    </section>

    <!-- Get started. -->
    <section class="start" aria-labelledby="start-title">
      <header class="section-head">
        <h2 id="start-title">Four commands, at the root of your repository.</h2>
        <p>
          Install with <code>{{ brew }}</code>, <code>mise use -g github:davidamunga/tie</code>,
          <code>go install github.com/davidamunga/tie/cmd/tie@latest</code>, or a file from the
          <a href="https://github.com/davidamunga/tie/releases">releases</a>.
        </p>
      </header>
      <ol class="steps">
        <li v-for="(s, i) in steps" :key="s.cmd">
          <span class="n">{{ String(i + 1).padStart(2, '0') }}</span>
          <code class="cmd">{{ s.cmd }}</code>
          <p>{{ s.text }}</p>
        </li>
      </ol>
      <p class="closing">
        tie is not a cross-platform framework. Your apps stay native, with their own code and
        their own projects.
        <a class="text-link" :href="withBase('/guide/setup')">Set up tie →</a>
      </p>
    </section>
  </div>
</template>

<style scoped>
.tie-home {
  --gutter: clamp(20px, 4vw, 48px);
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 var(--gutter) 96px;
  color: var(--tie-ink);
}

code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.9em;
  background: rgba(21, 23, 28, 0.06);
  border-radius: 5px;
  padding: 0.1em 0.38em;
}

a {
  color: inherit;
}

.text-link {
  font-weight: 600;
  text-decoration: underline;
  text-decoration-color: var(--tie-rule);
  text-underline-offset: 4px;
  transition: text-decoration-color 0.2s;
}
.text-link:hover {
  text-decoration-color: currentColor;
}

/* Hero */
.hero {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 0.7fr);
  align-items: center;
  gap: clamp(24px, 5vw, 72px);
  padding: clamp(40px, 7vw, 88px) 0 clamp(24px, 4vw, 48px);
}

.eyebrow {
  font-size: 14px;
  font-weight: 600;
  color: var(--tie-ink-2);
  margin: 0 0 20px;
  display: inline-flex;
  align-items: center;
  gap: 10px;
}
.eyebrow::before {
  content: '';
  width: 28px;
  height: 2px;
  background: linear-gradient(90deg, var(--tie-ios) 50%, var(--tie-android) 50%);
}

.title {
  font-family: var(--tie-font-display);
  font-weight: 750;
  font-size: clamp(44px, 6.2vw, 78px);
  line-height: 0.98;
  letter-spacing: -0.04em;
  margin: 0;
  text-wrap: balance;
}

.lead {
  font-size: clamp(17px, 1.6vw, 20px);
  line-height: 1.55;
  color: var(--tie-ink-2);
  max-width: 34em;
  margin: 28px 0 32px;
}
.lead code {
  color: var(--tie-ink);
}

.install {
  display: inline-flex;
  align-items: center;
  gap: 12px;
  max-width: 100%;
  background: #fbfaf7;
  border: 1px solid var(--tie-rule);
  border-radius: 12px;
  padding: 8px 8px 8px 16px;
  font-family: var(--vp-font-family-mono);
  font-size: 15px;
}
.install code {
  background: none;
  padding: 0;
  font-size: inherit;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.prompt {
  color: var(--tie-ink-3);
  user-select: none;
}
.copy {
  font-family: var(--vp-font-family-base);
  font-size: 13px;
  font-weight: 600;
  padding: 6px 12px;
  border-radius: 8px;
  background: var(--tie-paper-2);
  color: var(--tie-ink);
  transition: background 0.2s;
  min-width: 68px;
}
.copy:hover {
  background: var(--tie-paper-3);
}
.copy:focus-visible,
.btn:focus-visible,
.text-link:focus-visible {
  outline: 2px solid var(--tie-ios);
  outline-offset: 2px;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 20px;
  margin-top: 24px;
}
.btn {
  display: inline-flex;
  align-items: center;
  height: 46px;
  padding: 0 22px;
  border-radius: 999px;
  font-weight: 600;
  font-size: 15px;
  border: 1px solid rgba(21, 23, 28, 0.2);
  transition: background 0.2s, transform 0.2s;
}
.btn:hover {
  background: rgba(21, 23, 28, 0.05);
}
.btn.primary {
  background: var(--tie-ink);
  border-color: var(--tie-ink);
  color: var(--tie-paper);
}
.btn.primary:hover {
  background: #2b2e36;
}
.btn:active {
  transform: translateY(1px);
}

/* The mark: the wings come together around the knot when the page opens. */
.mark {
  margin: 0;
  justify-self: center;
  width: min(100%, 380px);
}
.mark svg {
  display: block;
  width: 100%;
  height: auto;
  overflow: visible;
}
.wing.ios {
  fill: var(--tie-ios);
}
.wing.android {
  fill: var(--tie-android);
}
.knot {
  fill: var(--tie-ink);
}
.mark-labels {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  margin-top: -2%;
  font-family: var(--vp-font-family-mono);
  font-size: 13px;
  color: var(--tie-ink-3);
  text-align: center;
  white-space: nowrap;
}
.l-ios {
  color: var(--tie-ios-text);
}
.l-android {
  color: var(--tie-android-text);
}

@media (prefers-reduced-motion: no-preference) {
  .hero-text > * {
    animation: rise 0.8s cubic-bezier(0.16, 1, 0.3, 1) both;
  }
  .hero-text > :nth-child(2) { animation-delay: 0.06s; }
  .hero-text > :nth-child(3) { animation-delay: 0.12s; }
  .hero-text > :nth-child(4) { animation-delay: 0.18s; }
  .hero-text > :nth-child(5) { animation-delay: 0.24s; }

  .wing,
  .knot {
    transform-box: fill-box;
    transform-origin: center;
  }
  .wing.ios {
    animation: from-left 1.1s cubic-bezier(0.16, 1, 0.3, 1) 0.15s both;
  }
  .wing.android {
    animation: from-right 1.1s cubic-bezier(0.16, 1, 0.3, 1) 0.15s both;
  }
  .knot {
    animation: tie 0.7s cubic-bezier(0.16, 1, 0.3, 1) 0.75s both;
  }
  .mark-labels {
    animation: fade 0.8s ease-out 1s both;
  }
}

@keyframes rise {
  from { opacity: 0; transform: translateY(14px); }
}
@keyframes from-left {
  from { opacity: 0; transform: translateX(-28%) rotate(-6deg); }
}
@keyframes from-right {
  from { opacity: 0; transform: translateX(28%) rotate(6deg); }
}
@keyframes tie {
  from { opacity: 0; transform: scale(0.4); }
}
@keyframes fade {
  from { opacity: 0; }
}

/* Section heads */
section + section {
  margin-top: clamp(64px, 9vw, 112px);
}
.section-head {
  max-width: 46em;
  margin-bottom: 36px;
}
h2 {
  font-family: var(--tie-font-display);
  font-weight: 700;
  font-size: clamp(28px, 3.4vw, 42px);
  line-height: 1.08;
  letter-spacing: -0.03em;
  margin: 0 0 16px;
  text-wrap: balance;
}
.section-head p,
.check-text p {
  font-size: 17px;
  line-height: 1.6;
  color: var(--tie-ink-2);
  margin: 0;
}

/* Ledger */
.table {
  border-top: 2px solid var(--tie-ink);
}
.tr {
  display: grid;
  grid-template-columns: 1.1fr 1fr 1fr 1.1fr;
  gap: 24px;
  padding: 22px 0;
  border-bottom: 1px solid var(--tie-rule);
  align-items: start;
}
.tr.th {
  padding: 12px 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--tie-ink-3);
}
.h-ios,
.h-android {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.h-ios::before,
.h-android::before {
  content: '';
  width: 10px;
  height: 10px;
  border-radius: 3px;
  background: var(--tie-ios);
}
.h-android::before {
  background: var(--tie-android);
}
.area a {
  font-family: var(--tie-font-display);
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.02em;
  text-decoration: none;
}
.area a:hover {
  color: var(--tie-ios-text);
}
.area small {
  display: block;
  margin-top: 6px;
  font-size: 14px;
  line-height: 1.5;
  color: var(--tie-ink-3);
  max-width: 22em;
}
.files {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  padding-top: 4px;
}
.files code {
  font-size: 13.5px;
  padding: 3px 8px;
}
.files.src code {
  background: var(--tie-ink);
  color: var(--tie-paper);
}
.files.ios code {
  background: rgba(0, 122, 255, 0.09);
  color: var(--tie-ios-text);
}
.files.android code {
  background: rgba(61, 220, 132, 0.16);
  color: var(--tie-android-text);
}

/* tie check */
.check {
  display: grid;
  grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr);
  gap: clamp(28px, 5vw, 64px);
  align-items: center;
}
.check-text ul {
  margin: 20px 0 24px;
  padding: 0;
  list-style: none;
  display: grid;
  gap: 10px;
  font-size: 15.5px;
  color: var(--tie-ink-2);
}
.check-text li {
  padding-left: 22px;
  position: relative;
}
.check-text li::before {
  content: '✓';
  position: absolute;
  left: 0;
  color: var(--tie-android-text);
  font-weight: 700;
}
.terminal {
  margin: 0;
  background: var(--tie-ink);
  color: #e9e7e1;
  border-radius: 16px;
  padding: 24px 26px;
  font-family: var(--vp-font-family-mono);
  font-size: 13px;
  line-height: 1.75;
  overflow-x: auto;
  white-space: pre;
  box-shadow: 0 1px 0 rgba(255, 255, 255, 0.04) inset, 0 30px 60px -30px rgba(21, 23, 28, 0.45);
}
.t-prompt,
.t-dim {
  color: #8d8f95;
}
.t-bad {
  color: #ff6b6b;
}
.t-fix {
  color: #67d4f0;
}

/* Demo */
.demo img {
  display: block;
  width: 100%;
  height: auto;
  border-radius: 16px;
  background: var(--tie-ink);
  box-shadow: 0 40px 80px -40px rgba(21, 23, 28, 0.5);
}
.visually-hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
}

/* Get started */
.start .section-head code {
  font-size: 0.82em;
}
.start .section-head a {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.steps {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border-top: 2px solid var(--tie-ink);
}
.steps li {
  padding: 22px 24px 8px 0;
}
.steps li + li {
  padding-left: 24px;
  border-left: 1px solid var(--tie-rule);
}
.n {
  display: block;
  font-family: var(--vp-font-family-mono);
  font-size: 12px;
  color: var(--tie-ink-3);
  margin-bottom: 14px;
}
.cmd {
  background: none;
  padding: 0;
  font-size: 19px;
  font-weight: 600;
}
.steps p {
  margin: 10px 0 0;
  font-size: 15px;
  line-height: 1.55;
  color: var(--tie-ink-2);
}
.closing {
  margin: 48px 0 0;
  font-size: 17px;
  color: var(--tie-ink-2);
  max-width: 44em;
}
.closing .text-link {
  color: var(--tie-ink);
  margin-left: 6px;
  white-space: nowrap;
}

/* Narrow screens */
@media (max-width: 960px) {
  .hero {
    grid-template-columns: minmax(0, 1fr);
  }
  .mark {
    order: -1;
    width: min(56%, 240px);
    justify-self: start;
  }
  .check {
    grid-template-columns: minmax(0, 1fr);
  }
  .steps {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .steps li:nth-child(3) {
    padding-left: 0;
    border-left: none;
  }
  .steps li:nth-child(n + 3) {
    border-top: 1px solid var(--tie-rule);
  }
}

@media (max-width: 720px) {
  .mark-labels {
    display: none;
  }
  .mark {
    width: min(44%, 180px);
  }
  .tr.th {
    display: none;
  }
  .tr {
    grid-template-columns: 1fr;
    gap: 14px;
  }
  .files {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
  }
  .files::before {
    content: attr(data-label);
    width: 100%;
    font-size: 12px;
    font-weight: 600;
    color: var(--tie-ink-3);
  }
  .install {
    display: flex;
  }
  .steps {
    grid-template-columns: 1fr;
  }
  .steps li,
  .steps li + li {
    padding: 18px 0 6px;
    border-left: none;
  }
  .steps li + li {
    border-top: 1px solid var(--tie-rule);
  }
}
</style>
