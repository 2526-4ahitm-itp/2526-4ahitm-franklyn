<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { DialogClose, DialogTitle } from 'reka-ui'
import UiDialog from './ui/Dialog.vue'
import { useServerInfo } from '@/services/serverInfo'

defineOptions({
  name: 'ChangelogDialog',
})

const PR_URL = 'https://github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/pull/'

const open = defineModel<boolean>('open', { required: true })

const { t, locale } = useI18n()

const appVersion = __APP_VERSION__
// Fetched lazily: only once the dialog has been opened.
const { data: serverInfo, status: serverInfoStatus } = useServerInfo(() => open.value)
const serverVersion = computed(() => {
  if (serverInfo.value) return serverInfo.value.version
  return serverInfoStatus.value === 'error' ? t('common.unavailable') : t('common.loading')
})
const isLts = __APP_CHANGELOG__[appVersion]?.lts === true
const buildMode = import.meta.env.DEV ? t('changelog.development') : t('changelog.production')

const releases = Object.entries(__APP_CHANGELOG__).flatMap(([version, release]) => {
  if (!release.proctor) return []
  const { summary, ...sections } = release.proctor
  return [
    {
      version,
      summary,
      article: release.article === true,
      lts: release.lts === true,
      sections: Object.entries(sections).filter(
        (entry): entry is [string, ChangelogEntry[]] =>
          Array.isArray(entry[1]) && entry[1].length > 0,
      ),
    },
  ]
})

// Hugo is not part of the self-hosted package, so link to the public site.
const RELEASES_URL = 'https://franklyn.htl-leonding.ac.at'
function releaseUrl(version: string) {
  return `${RELEASES_URL}/${locale.value}/releases/v${version.split('.').join('-')}/`
}
</script>

<template>
  <UiDialog
    v-model:open="open"
    class="changelog-dialog"
    :style="{ width: 'min(800px, 90vw)' }"
    :aria-describedby="undefined"
  >
    <header class="changelog-header">
      <DialogTitle class="changelog-title">{{ t('changelog.title') }}</DialogTitle>
      <DialogClose class="changelog-close" :aria-label="t('common.close')">
        <i class="bi bi-x-lg"></i>
      </DialogClose>
    </header>

    <dl class="changelog-info">
      <div class="changelog-info-item">
        <dt>{{ t('changelog.version') }}</dt>
        <dd>{{ appVersion }}</dd>
      </div>
      <div class="changelog-info-item">
        <dt>{{ t('changelog.server_version') }}</dt>
        <dd>{{ serverVersion }}</dd>
      </div>
      <div class="changelog-info-item">
        <dt>{{ t('changelog.build') }}</dt>
        <dd>{{ buildMode }}</dd>
      </div>
      <div class="changelog-info-item">
        <dt>{{ t('changelog.lts') }}</dt>
        <dd>{{ isLts ? t('common.yes') : t('common.no') }}</dd>
      </div>
    </dl>

    <div class="changelog-scroll">
      <p v-if="releases.length === 0" class="changelog-empty">{{ t('changelog.empty') }}</p>

      <article v-for="release in releases" :key="release.version" class="changelog-release">
        <h3 class="changelog-version">
          {{ release.version }}
          <span v-if="release.lts" class="changelog-lts">{{ t('changelog.lts') }}</span>
        </h3>
        <p v-if="release.summary" class="changelog-summary">{{ release.summary }}</p>
        <a
          v-if="release.article"
          :href="releaseUrl(release.version)"
          class="changelog-read-more"
          target="_blank"
          rel="noopener noreferrer"
        >
          {{ t('changelog.read_more') }}
        </a>

        <section
          v-for="[section, entries] in release.sections"
          :key="section"
          class="changelog-section"
        >
          <h4 :class="['changelog-section-label', `changelog-section-label--${section}`]">
            {{ section }}
          </h4>
          <ul class="changelog-list">
            <li v-for="(entry, i) in entries" :key="i">
              <template v-if="typeof entry === 'string'">{{ entry }}</template>
              <template v-else>
                {{ entry.description }}
                <span v-if="entry.pr" class="changelog-pr"
                  >(<a :href="`${PR_URL}${entry.pr}`" target="_blank" rel="noopener noreferrer"
                    >gh-{{ entry.pr }}</a
                  >)</span
                >
              </template>
            </li>
          </ul>
        </section>
      </article>
    </div>
  </UiDialog>
</template>

<!-- DialogContent is rendered inside UiDialog, so its layout rules must be unscoped. -->
<style>
.changelog-dialog {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  height: min(840px, 90vh);
  box-sizing: border-box;
}
</style>

<style scoped>
.changelog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.changelog-title {
  margin: 0;
  font-size: 1.25rem;
  font-weight: 600;
  color: var(--text-primary);
}

.changelog-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
}

.changelog-close:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}

.changelog-close:hover {
  background: var(--bg-subtle);
  color: var(--text-primary);
}

.changelog-info {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3) var(--space-10);
  margin: 0;
  padding: var(--space-4) var(--space-5);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
}

.changelog-info-item dt {
  margin-bottom: var(--space-1);
  font-size: 0.75rem;
  color: var(--text-tertiary);
}

.changelog-info-item dd {
  margin: 0;
  font-size: 0.95rem;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  color: var(--text-primary);
}

.changelog-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding-right: var(--space-2);
  color: var(--text-secondary);
  line-height: 1.6;
}

.changelog-release + .changelog-release {
  margin-top: var(--space-8);
  padding-top: var(--space-8);
  border-top: 1px solid var(--border-default);
}

.changelog-version {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin: 0;
  font-size: 1.15rem;
  font-weight: 600;
  color: var(--text-primary);
}

.changelog-lts {
  padding: 0 var(--space-2);
  border: 1px solid color-mix(in srgb, var(--primary) 40%, transparent);
  border-radius: var(--radius-pill);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: color-mix(in srgb, var(--primary) 85%, var(--text-primary));
  font-size: 0.7rem;
  font-weight: 600;
  letter-spacing: 0.05em;
  line-height: 1.6;
}

.changelog-summary {
  margin: var(--space-2) 0 0;
}

.changelog-read-more {
  display: inline-block;
  margin-top: var(--space-1);
  color: var(--primary);
  font-size: 0.85rem;
  text-decoration: none;
}

.changelog-read-more:hover {
  text-decoration: underline;
}

.changelog-section {
  margin-top: var(--space-5);
}

.changelog-section-label {
  --label-color: var(--text-tertiary);

  margin: 0 0 var(--space-2);
  color: color-mix(in srgb, var(--label-color) 80%, var(--text-primary));
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.changelog-section-label--features {
  --label-color: var(--success);
}

.changelog-section-label--changes {
  --label-color: var(--warning);
}

.changelog-section-label--fixes {
  --label-color: var(--info);
}

.changelog-section-label--performance {
  --label-color: var(--primary);
}

.changelog-section-label--security,
.changelog-section-label--removed {
  --label-color: var(--error);
}

.changelog-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  margin: 0;
  padding-left: var(--space-5);
}

.changelog-pr {
  margin-left: var(--space-1);
  color: var(--text-tertiary);
  white-space: nowrap;
}

.changelog-pr a {
  color: var(--primary);
  text-decoration: none;
}

.changelog-pr a:hover {
  text-decoration: underline;
}

.changelog-empty {
  margin: 0;
  color: var(--text-tertiary);
}
</style>
