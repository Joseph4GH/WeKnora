<!-- frontend/src/views/integrations/AtlassianIntegrationSettings.vue -->
<template>
  <div class="atlassian-settings">
    <div class="section-header">
      <h2>{{ t('integrations.atlassian.title') }}</h2>
      <p class="section-description">{{ t('integrations.atlassian.subtitle') }}</p>
    </div>

    <div class="atlassian-card">
      <div class="atlassian-card__head">
        <h3>{{ t('integrations.atlassian.connectionTitle') }}</h3>
        <span v-if="activeDataSource" class="status-pill" :class="`status-pill--${activeDataSource.status}`">
          {{ statusLabel(activeDataSource.status) }}
        </span>
      </div>
      <p class="atlassian-card__hint">{{ t('integrations.atlassian.connectionHint') }}</p>

      <div class="form-grid">
        <div class="form-item">
          <label class="form-label" for="atlassian-site-url">{{ t('integrations.atlassian.siteUrlLabel') }}</label>
          <t-input
            id="atlassian-site-url"
            v-model="siteUrl"
            placeholder="https://honeywell.atlassian.net"
            clearable
            :disabled="saving || testing"
          />
        </div>

        <div class="form-item">
          <label class="form-label" for="atlassian-pat">{{ t('integrations.atlassian.patLabel') }}</label>
          <t-input
            id="atlassian-pat"
            v-model="pat"
            type="password"
            autocomplete="new-password"
            :placeholder="activeDataSource ? t('integrations.atlassian.patPlaceholderSaved') : t('integrations.atlassian.patPlaceholder')"
            :disabled="saving || testing"
          />
          <p class="form-hint">{{ t('integrations.atlassian.patHint') }}</p>
        </div>

        <div class="form-item">
          <label class="form-label" for="atlassian-email">{{ t('integrations.atlassian.emailLabel') }}</label>
          <t-input
            id="atlassian-email"
            v-model="email"
            placeholder="name@example.com"
            clearable
            :disabled="saving || testing"
          />
          <p class="form-hint">{{ t('integrations.atlassian.emailHint') }}</p>
        </div>

        <div class="form-item">
          <label class="form-label" for="atlassian-target-kb">{{ t('integrations.atlassian.targetKbLabel') }}</label>
          <t-select
            id="atlassian-target-kb"
            v-model="selectedKbId"
            :options="kbOptions"
            :loading="loadingKbs"
            :placeholder="t('integrations.atlassian.targetKbPlaceholder')"
            :disabled="saving || testing || kbOptions.length === 0"
            @change="handleKbChange"
          />
          <p v-if="!loadingKbs && kbOptions.length === 0" class="form-hint form-hint--warning">
            {{ t('integrations.atlassian.noKb') }}
          </p>
        </div>

        <div class="form-item">
          <label class="form-label" for="atlassian-sync-schedule">{{ t('datasource.syncScheduleLabel') }}</label>
          <t-select
            id="atlassian-sync-schedule"
            v-model="syncSchedule"
            :options="scheduleOptions"
            :disabled="saving || testing"
          />
        </div>

        <div class="form-item form-item--products">
          <span class="form-label">{{ t('integrations.atlassian.productsLabel') }}</span>
          <div class="product-checkboxes">
            <t-checkbox
              :checked="selectedProducts.includes('confluence')"
              :disabled="saving || testing"
              @change="(checked: boolean) => toggleProduct('confluence', checked)"
            >
              Confluence
            </t-checkbox>
            <t-checkbox
              :checked="selectedProducts.includes('jira')"
              :disabled="saving || testing"
              @change="(checked: boolean) => toggleProduct('jira', checked)"
            >
              Jira
            </t-checkbox>
          </div>
          <p class="form-hint">{{ t('integrations.atlassian.productsHint') }}</p>
        </div>
      </div>

      <div class="action-row">
        <t-button
          variant="outline"
          :loading="testing"
          :disabled="!canTest"
          @click="testConnection"
        >
          {{ t('integrations.atlassian.testConnection') }}
        </t-button>
        <t-button
          theme="primary"
          :loading="saving"
          :disabled="!canSaveConnection"
          @click="saveConnection"
        >
          {{ t('integrations.atlassian.saveOnly') }}
        </t-button>
        <span v-if="testResult === 'success'" class="action-feedback action-feedback--success">
          <t-icon name="check-circle-filled" />
          {{ t('integrations.atlassian.testSuccess') }}
        </span>
        <span v-else-if="testResult === 'error'" class="action-feedback action-feedback--error" :title="testError">
          <t-icon name="error-circle-filled" />
          {{ testError }}
        </span>
      </div>
    </div>

    <div class="atlassian-card">
      <div class="atlassian-card__head">
        <div>
          <h3>{{ t('integrations.atlassian.resourcesTitle') }}</h3>
          <p class="atlassian-card__hint">{{ t('integrations.atlassian.resourcesHint') }}</p>
        </div>
        <div class="resources-head__actions">
          <div v-if="jiraOnly" class="jql-input">
            <label class="form-label" for="atlassian-jql">{{ t('integrations.atlassian.jqlLabel') }}</label>
            <t-input
              id="atlassian-jql"
              v-model="jql"
              :placeholder="t('integrations.atlassian.jqlPlaceholder')"
              clearable
              :disabled="loadingResources"
              @change="handleJqlChange"
            />
            <p class="form-hint">{{ t('integrations.atlassian.jqlHint') }}</p>
          </div>
          <t-button
            size="small"
            variant="outline"
            :loading="loadingResources"
            :disabled="!canLoadResources"
            @click="loadResources"
          >
            {{ resourcesLoaded ? t('integrations.atlassian.refreshResources') : t('integrations.atlassian.loadResources') }}
          </t-button>
        </div>
      </div>

      <div v-if="!resourcesLoaded" class="empty-hint">
        {{ t('integrations.atlassian.resourcesNotLoaded') }}
      </div>
      <div v-else-if="rootResources.length === 0" class="empty-hint">
        {{ t('integrations.atlassian.resourcesEmpty') }}
      </div>
      <div v-else class="resource-groups">
        <div class="resource-group">
          <div class="resource-group__title">Confluence</div>
          <div v-if="confluenceSpaces.length === 0" class="empty-hint empty-hint--small">
            {{ t('integrations.atlassian.noSpaces') }}
          </div>
          <div v-for="space in confluenceSpaces" :key="space.external_id" class="resource-node">
            <div class="resource-node__row">
              <t-checkbox
                :checked="isSelected(space.external_id)"
                @change="(checked: boolean) => toggleResource(space.external_id, checked)"
              >
                <span class="resource-name" :title="space.name">{{ space.name }}</span>
                <span class="resource-kind">{{ t('integrations.atlassian.selectSpace') }}</span>
              </t-checkbox>
              <t-button
                variant="text"
                size="small"
                class="expand-toggle"
                :loading="Boolean(loadingChildren[space.external_id])"
                @click="toggleExpand(space)"
              >
                <t-icon :name="expandedMap[space.external_id] ? 'chevron-down' : 'chevron-right'" />
                {{ expandedMap[space.external_id] ? t('integrations.atlassian.collapse') : t('integrations.atlassian.loadPages') }}
              </t-button>
            </div>
            <div v-if="expandedMap[space.external_id]" class="resource-node__children">
              <div v-if="loadingChildren[space.external_id]" class="empty-hint empty-hint--small">
                {{ t('integrations.atlassian.loadingChildren') }}
              </div>
              <div
                v-else-if="!childrenMap[space.external_id] || childrenMap[space.external_id].length === 0"
                class="empty-hint empty-hint--small"
              >
                {{ t('integrations.atlassian.noPages') }}
              </div>
              <template v-else>
                <t-checkbox
                  v-for="page in childrenMap[space.external_id]"
                  :key="page.external_id"
                  class="resource-child"
                  :checked="isSelected(page.external_id)"
                  @change="(checked: boolean) => toggleResource(page.external_id, checked)"
                >
                  <span class="resource-name" :title="page.name">{{ page.name }}</span>
                </t-checkbox>
              </template>
            </div>
          </div>
        </div>

        <div class="resource-group">
          <div class="resource-group__title">Jira</div>
          <div v-if="jiraProjects.length === 0" class="empty-hint empty-hint--small">
            {{ t('integrations.atlassian.noProjects') }}
          </div>
          <div v-for="project in jiraProjects" :key="project.external_id" class="resource-node">
            <div class="resource-node__row">
              <div class="project-title">
                <t-icon
                  :name="expandedMap[project.external_id] ? 'chevron-down' : 'chevron-right'"
                  class="project-title__icon"
                />
                <span class="resource-name" :title="project.name">{{ project.name }}</span>
                <span class="resource-kind">{{ project.description || project.metadata?.project_key }}</span>
              </div>
              <t-button
                variant="text"
                size="small"
                class="expand-toggle"
                :loading="Boolean(loadingChildren[project.external_id])"
                @click="toggleExpand(project)"
              >
                {{ expandedMap[project.external_id] ? t('integrations.atlassian.collapse') : t('integrations.atlassian.loadPages') }}
              </t-button>
            </div>
            <div v-if="expandedMap[project.external_id]" class="resource-node__children">
              <div v-if="loadingChildren[project.external_id]" class="empty-hint empty-hint--small">
                {{ t('integrations.atlassian.loadingChildren') }}
              </div>
              <template v-else>
                <t-checkbox
                  v-for="group in childrenMap[project.external_id] || []"
                  :key="group.external_id"
                  class="resource-child"
                  :checked="isSelected(group.external_id)"
                  @change="(checked: boolean) => toggleResource(group.external_id, checked)"
                >
                  <span class="resource-name">{{ resourceLabel(group) }}</span>
                </t-checkbox>
              </template>
            </div>
          </div>
        </div>
      </div>

      <div class="selection-footer">
        <span class="selection-count">
          {{ selectedIds.length > 0
            ? t('integrations.atlassian.selectedCount', { count: selectedIds.length })
            : t('integrations.atlassian.noSelection') }}
        </span>
        <div class="action-row">
          <t-button
            variant="outline"
            :loading="saving"
            :disabled="!canSubmitSelection"
            @click="saveResources(false)"
          >
            {{ t('integrations.atlassian.saveOnly') }}
          </t-button>
          <t-button
            theme="primary"
            :loading="saving"
            :disabled="!canSubmitSelection"
            @click="saveResources(true)"
          >
            {{ t('integrations.atlassian.saveAndSync') }}
          </t-button>
        </div>
      </div>
    </div>

    <div v-if="activeDataSource" class="atlassian-card">
      <div class="atlassian-card__head">
        <div>
          <h3>{{ t('integrations.atlassian.syncTitle') }}</h3>
          <p class="atlassian-card__hint">{{ t('integrations.atlassian.syncHint') }}</p>
        </div>
        <t-button
          size="small"
          variant="outline"
          :loading="syncing && syncRunning"
          :disabled="!canSync"
          @click="triggerSyncNow"
        >
          {{ t('integrations.atlassian.syncNow') }}
        </t-button>
      </div>

      <div v-if="syncRunning" class="sync-progress">
        <div class="sync-progress__bar" aria-hidden="true">
          <div class="sync-progress__bar-fill" />
        </div>
        <div class="sync-progress__text">
          {{ syncRunningText }}
        </div>
      </div>
      <div v-else-if="latestLog" class="sync-result">
        <div class="sync-result__line" :class="`sync-result__line--${latestLog.status}`">
          <t-icon
            :name="latestLog.status === 'success' ? 'check-circle-filled' : latestLog.status === 'failed' ? 'error-circle-filled' : 'info-circle-filled'"
          />
          <span>{{ syncResultText }}</span>
        </div>
        <div class="sync-result__meta">{{ lastSyncLabel }}</div>
      </div>
      <div v-else class="empty-hint">{{ t('integrations.atlassian.syncIdle') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import { listKnowledgeBases } from '@/api/knowledge-base'
import {
  createDataSource,
  listDataSources,
  listResources,
  putDataSourceCredentials,
  triggerSync,
  updateDataSource,
  validateConnection,
  validateCredentials,
  type DataSource,
  type Resource,
} from '@/api/datasource'

const { t } = useI18n()

const DEFAULT_SITE_URL = 'https://honeywell.atlassian.net'
const DEFAULT_SYNC_SCHEDULE = '0 0 */6 * * *'
const DEFAULT_PRODUCTS = ['confluence', 'jira']
const DATASOURCE_NAME = 'Atlassian (Confluence + Jira)'
const POLL_INTERVAL_MS = 2000

const kbOptions = ref<Array<{ label: string; value: string }>>([])
const selectedKbId = ref('')
const loadingKbs = ref(false)

const siteUrl = ref(DEFAULT_SITE_URL)
const pat = ref('')
const email = ref('')
const syncSchedule = ref(DEFAULT_SYNC_SCHEDULE)
const selectedProducts = ref<string[]>([...DEFAULT_PRODUCTS])
const jql = ref('')

// Confluence and Jira apply their own IP restriction policies. Only the
// checked products take part in connection checks, resource listing and sync,
// so a blocked Confluence allowlist cannot prevent a Jira-only integration.
const jiraOnly = computed(() =>
  selectedProducts.value.length === 1 && selectedProducts.value[0] === 'jira',
)

function handleJqlChange() {
  testResult.value = ''
  testError.value = ''
  resetResources()
}

function effectiveJql(): string {
  return jiraOnly.value ? jql.value.trim() : ''
}

function resourceSettings(): { products: string[]; jql?: string } {
  const settings: { products: string[]; jql?: string } = { products: [...selectedProducts.value] }
  const scope = effectiveJql()
  if (scope) settings.jql = scope
  return settings
}

function connectionSettings(): Record<string, unknown> {
  const settings: Record<string, unknown> = {
    base_url: normalizedSiteUrl(),
    email: email.value.trim(),
    products: [...selectedProducts.value],
  }
  const scope = effectiveJql()
  if (scope) settings.jql = scope
  return settings
}

function toggleProduct(product: string, checked: boolean) {
  if (checked) {
    if (!selectedProducts.value.includes(product)) {
      selectedProducts.value = [...selectedProducts.value, product]
    }
  } else {
    if (selectedProducts.value.length === 1) {
      MessagePlugin.warning(t('integrations.atlassian.productRequired'))
      selectedProducts.value = [...selectedProducts.value]
      return
    }
    selectedProducts.value = selectedProducts.value.filter((item) => item !== product)
  }
  testResult.value = ''
  testError.value = ''
  resetResources()
}

// Reuse the same schedule presets and datasource i18n keys as the generic
// data source editor so the Atlassian panel persists the standard
// sync_schedule field with identical values.
const scheduleOptions = computed(() => [
  { label: t('datasource.schedule30min'), value: '0 */30 * * * *' },
  { label: t('datasource.schedule1h'), value: '0 0 * * * *' },
  { label: t('datasource.schedule6h'), value: '0 0 */6 * * *' },
  { label: t('datasource.schedule12h'), value: '0 0 */12 * * *' },
  { label: t('datasource.schedule24h'), value: '0 0 2 * * *' },
])

const testing = ref(false)
const testResult = ref<'' | 'success' | 'error'>('')
const testError = ref('')

const activeDataSource = ref<DataSource | null>(null)

const rootResources = ref<Resource[]>([])
const childrenMap = ref<Record<string, Resource[]>>({})
const expandedMap = ref<Record<string, boolean>>({})
const loadingChildren = ref<Record<string, boolean>>({})
const resourcesLoaded = ref(false)
const loadingResources = ref(false)
const selectedIds = ref<string[]>([])

const saving = ref(false)
const syncing = ref(false)
let pollTimer: number | null = null
// Remember which site the stored PAT belongs to, so changing the site URL
// prompts for the token again (the server validates credentials before saving).
const savedSiteUrl = ref('')

const confluenceSpaces = computed(() => rootResources.value.filter((r) => r.type === 'confluence_space'))
const jiraProjects = computed(() => rootResources.value.filter((r) => r.type === 'jira_project'))
const latestLog = computed(() => activeDataSource.value?.latest_sync_log || null)
const syncRunning = computed(() => latestLog.value?.status === 'running')

const canTest = computed(() =>
  selectedKbId.value !== '' && siteUrl.value.trim() !== '' && selectedProducts.value.length > 0 &&
  (pat.value.trim() !== '' || Boolean(activeDataSource.value)) && !testing.value,
)
const canSaveConnection = computed(() =>
  selectedKbId.value !== '' && siteUrl.value.trim() !== '' && selectedProducts.value.length > 0 &&
  (pat.value.trim() !== '' || Boolean(activeDataSource.value)) && !saving.value && !testing.value,
)
const canLoadResources = computed(() =>
  selectedKbId.value !== '' && siteUrl.value.trim() !== '' && selectedProducts.value.length > 0 &&
  (pat.value.trim() !== '' || Boolean(activeDataSource.value)) && !loadingResources.value,
)
const canSubmitSelection = computed(() =>
  canLoadResources.value && selectedIds.value.length > 0 && !saving.value,
)
const canSync = computed(() =>
  Boolean(activeDataSource.value) &&
  activeDataSource.value?.status === 'active' &&
  selectedIds.value.length > 0 &&
  !syncing.value,
)

const syncRunningText = computed(() => {
  const log = latestLog.value
  if (!log) return t('integrations.atlassian.syncStarting')
  return t('integrations.atlassian.syncRunning', {
    total: log.items_total || 0,
    created: log.items_created || 0,
    updated: log.items_updated || 0,
    skipped: log.items_skipped || 0,
    failed: log.items_failed || 0,
  })
})

const syncResultText = computed(() => {
  const log = latestLog.value
  if (!log) return ''
  const params = {
    total: log.items_total || 0,
    created: log.items_created || 0,
    updated: log.items_updated || 0,
    skipped: log.items_skipped || 0,
    failed: log.items_failed || 0,
  }
  switch (log.status) {
    case 'success':
      return t('integrations.atlassian.syncSuccess', params)
    case 'partial':
      return t('integrations.atlassian.syncPartial', params)
    case 'failed':
      return t('integrations.atlassian.syncFailed')
    case 'canceled':
      return t('integrations.atlassian.syncCanceled')
    default:
      return ''
  }
})

const lastSyncLabel = computed(() => {
  const time = activeDataSource.value?.last_sync_at || latestLog.value?.finished_at
  if (!time) return t('integrations.atlassian.neverSynced')
  const parsed = new Date(time)
  if (Number.isNaN(parsed.getTime())) return t('integrations.atlassian.neverSynced')
  return t('integrations.atlassian.lastSyncAt', { time: parsed.toLocaleString() })
})

function unwrapList<T>(response: unknown): T[] {
  const payload = response as { data?: unknown } | unknown[] | null
  if (Array.isArray(payload)) return payload as T[]
  if (payload && Array.isArray((payload as { data?: unknown }).data)) {
    return (payload as { data: T[] }).data
  }
  return []
}

function extractError(error: unknown, fallback: string): string {
  const err = error as { message?: string; error?: string } | null
  return err?.message || err?.error || fallback
}

function normalizedSiteUrl(): string {
  return siteUrl.value.trim().replace(/\/+$/, '')
}

function statusLabel(status: string): string {
  if (status === 'active') return t('integrations.atlassian.statusActive')
  if (status === 'paused') return t('integrations.atlassian.statusPaused')
  if (status === 'error') return t('integrations.atlassian.statusError')
  return status
}

function isSelected(id: string): boolean {
  return selectedIds.value.includes(id)
}

function toggleResource(id: string, checked: boolean) {
  if (checked) {
    if (!selectedIds.value.includes(id)) selectedIds.value = [...selectedIds.value, id]
  } else {
    selectedIds.value = selectedIds.value.filter((item) => item !== id)
  }
}

function resourceLabel(resource: Resource): string {
  if (resource.external_id.endsWith(':requirements')) {
    return t('integrations.atlassian.requirementsOption')
  }
  if (resource.external_id.endsWith(':defects')) {
    return t('integrations.atlassian.defectsOption')
  }
  return resource.name
}

function resetResources() {
  rootResources.value = []
  childrenMap.value = {}
  expandedMap.value = {}
  loadingChildren.value = {}
  resourcesLoaded.value = false
  selectedIds.value = []
}

function clearPollTimer() {
  if (pollTimer !== null) {
    window.clearTimeout(pollTimer)
    pollTimer = null
  }
}

function schedulePoll() {
  clearPollTimer()
  pollTimer = window.setTimeout(async () => {
    await refreshDataSource()
    if (latestLog.value?.status === 'running') {
      schedulePoll()
    } else {
      syncing.value = false
    }
  }, POLL_INTERVAL_MS)
}

async function refreshDataSource() {
  if (!selectedKbId.value) return
  try {
    const list = unwrapList<DataSource>(await listDataSources(selectedKbId.value))
    const currentId = activeDataSource.value?.id
    const found = (currentId && list.find((item) => item.id === currentId)) ||
      list.find((item) => item.type === 'atlassian') || null
    if (found) activeDataSource.value = found
  } catch (error) {
    console.error('[AtlassianIntegrationSettings] refresh data source failed', error)
  }
}

async function loadKnowledgeBases() {
  loadingKbs.value = true
  try {
    const res = await listKnowledgeBases()
    const list = unwrapList<{ id: string; name?: string; title?: string }>(res)
    kbOptions.value = list.map((kb) => ({
      label: kb.name || kb.title || kb.id,
      value: kb.id,
    }))
    if (!selectedKbId.value && kbOptions.value.length > 0) {
      selectedKbId.value = kbOptions.value[0].value
      await handleKbChange()
    }
  } catch (error) {
    console.error('[AtlassianIntegrationSettings] load knowledge bases failed', error)
  } finally {
    loadingKbs.value = false
  }
}

async function handleKbChange() {
  clearPollTimer()
  syncing.value = false
  testResult.value = ''
  testError.value = ''
  activeDataSource.value = null
  savedSiteUrl.value = ''
  siteUrl.value = DEFAULT_SITE_URL
  pat.value = ''
  email.value = ''
  syncSchedule.value = DEFAULT_SYNC_SCHEDULE
  selectedProducts.value = [...DEFAULT_PRODUCTS]
  jql.value = ''
  resetResources()

  const kbId = selectedKbId.value
  if (!kbId) return
  try {
    const list = unwrapList<DataSource>(await listDataSources(kbId))
    const ds = list.find((item) => item.type === 'atlassian') || null
    activeDataSource.value = ds
    if (!ds) return
    const settings = (ds.config?.settings || {}) as Record<string, unknown>
    const savedSite = typeof settings.base_url === 'string' && settings.base_url
      ? settings.base_url
      : DEFAULT_SITE_URL
    siteUrl.value = savedSite
    savedSiteUrl.value = savedSite
    email.value = typeof settings.email === 'string' ? settings.email : ''
    syncSchedule.value = typeof ds.sync_schedule === 'string' && ds.sync_schedule
      ? ds.sync_schedule
      : DEFAULT_SYNC_SCHEDULE
    if (Array.isArray(settings.products)) {
      const saved = settings.products.filter((item: unknown): item is string =>
        typeof item === 'string' && (item === 'confluence' || item === 'jira'),
      )
      if (saved.length > 0) selectedProducts.value = [...new Set(saved)]
    }
    jql.value = typeof settings.jql === 'string' ? settings.jql : ''
    selectedIds.value = Array.isArray(ds.config?.resource_ids) ? [...ds.config!.resource_ids] : []
    if (selectedIds.value.length > 0) {
      await loadResources()
    }
    if (ds.latest_sync_log?.status === 'running') {
      syncing.value = true
      schedulePoll()
    }
  } catch (error) {
    MessagePlugin.error(extractError(error, t('integrations.atlassian.loadFailed')))
  }
}

function validateConnectionInputs(requireToken: boolean): boolean {
  if (!selectedKbId.value) {
    MessagePlugin.warning(t('integrations.atlassian.selectKbFirst'))
    return false
  }
  if (!normalizedSiteUrl()) {
    MessagePlugin.warning(t('integrations.atlassian.siteUrlRequired'))
    return false
  }
  if (requireToken && !pat.value.trim() && !activeDataSource.value) {
    MessagePlugin.warning(t('integrations.atlassian.tokenRequired'))
    return false
  }
  if (
    activeDataSource.value && savedSiteUrl.value &&
    normalizedSiteUrl() !== savedSiteUrl.value && !pat.value.trim()
  ) {
    MessagePlugin.warning(t('integrations.atlassian.siteChangeNeedsToken'))
    return false
  }
  return true
}

async function testConnection() {
  if (!validateConnectionInputs(false)) return
  testing.value = true
  testResult.value = ''
  testError.value = ''
  try {
    if (pat.value.trim()) {
      await validateCredentials('atlassian', {
        base_url: normalizedSiteUrl(),
        pat: pat.value.trim(),
        email: email.value.trim(),
        products: [...selectedProducts.value],
        jql: effectiveJql(),
      })
    } else if (activeDataSource.value) {
      await validateConnection(activeDataSource.value.id, 'atlassian')
    } else {
      MessagePlugin.warning(t('integrations.atlassian.tokenRequired'))
      return
    }
    testResult.value = 'success'
    MessagePlugin.success(t('integrations.atlassian.testSuccess'))
  } catch (error) {
    testResult.value = 'error'
    testError.value = extractError(error, t('integrations.atlassian.testFailed'))
    MessagePlugin.error(testError.value)
  } finally {
    testing.value = false
  }
}

async function createDraftDataSource(): Promise<DataSource> {
  const site = normalizedSiteUrl()
  const res: any = await createDataSource({
    name: DATASOURCE_NAME,
    knowledge_base_id: selectedKbId.value,
    type: 'atlassian',
    config: {
      type: 'atlassian',
      credentials: { pat: pat.value.trim() },
      settings: connectionSettings(),
      resource_ids: [],
    },
    sync_schedule: syncSchedule.value || DEFAULT_SYNC_SCHEDULE,
    sync_mode: 'incremental',
    conflict_strategy: 'overwrite',
    sync_deletions: false,
    status: 'paused',
  })
  const created = (res?.data || res) as DataSource
  activeDataSource.value = created
  savedSiteUrl.value = site
  pat.value = ''
  return created
}

async function persistCredentialsIfNeeded(ds: DataSource): Promise<void> {
  if (!pat.value.trim()) return
  const site = normalizedSiteUrl()
  await putDataSourceCredentials(ds.id, {
    pat: pat.value.trim(),
    base_url: site,
    email: email.value.trim(),
  }, 'atlassian')
  pat.value = ''
  savedSiteUrl.value = site
}

async function saveConnection() {
  if (!validateConnectionInputs(true)) return
  saving.value = true
  try {
    let ds = activeDataSource.value
    if (!ds) {
      ds = await createDraftDataSource()
    } else {
      if (pat.value.trim()) {
        await persistCredentialsIfNeeded(ds)
      }
    }
    const site = normalizedSiteUrl()
    const status = selectedIds.value.length > 0 ? 'active' : 'paused'
    const res: any = await updateDataSource(ds.id, {
      name: ds.name || DATASOURCE_NAME,
      type: 'atlassian',
      knowledge_base_id: selectedKbId.value,
      config: {
        type: 'atlassian',
        resource_ids: [...selectedIds.value],
        settings: connectionSettings(),
      },
      sync_schedule: syncSchedule.value || ds.sync_schedule || DEFAULT_SYNC_SCHEDULE,
      sync_mode: ds.sync_mode || 'incremental',
      conflict_strategy: ds.conflict_strategy || 'overwrite',
      status,
    } as any)
    activeDataSource.value = (res?.data || res) as DataSource
    savedSiteUrl.value = site
    await refreshDataSource()
    MessagePlugin.success(t('integrations.atlassian.saved'))
    if (!resourcesLoaded.value) {
      await loadResources()
    }
  } catch (error) {
    MessagePlugin.error(extractError(error, t('integrations.atlassian.saveFailed')))
  } finally {
    saving.value = false
  }
}

async function loadResources() {
  if (!selectedKbId.value || !normalizedSiteUrl()) return
  if (!pat.value.trim() && !activeDataSource.value) {
    MessagePlugin.warning(t('integrations.atlassian.tokenRequired'))
    return
  }
  loadingResources.value = true
  try {
    const ds = activeDataSource.value || await createDraftDataSource()
    const list = unwrapList<Resource>(await listResources(ds.id, undefined, resourceSettings()))
    rootResources.value = list
    resourcesLoaded.value = true

    // Restore expansions so previously saved selections stay visible.
    for (const space of list.filter((item) => item.type === 'confluence_space')) {
      const spaceKey = String(space.metadata?.space_key || '')
      if (spaceKey && selectedIds.value.some((id) => id.startsWith(`confluence:page:${spaceKey}:`))) {
        await loadChildren(space, true)
      }
    }
    for (const project of list.filter((item) => item.type === 'jira_project')) {
      if (selectedIds.value.some((id) => id.startsWith(`${project.external_id}:`))) {
        await loadChildren(project, true)
      }
    }
  } catch (error) {
    MessagePlugin.error(extractError(error, t('integrations.atlassian.loadResourcesFailed')))
  } finally {
    loadingResources.value = false
  }
}

async function loadChildren(resource: Resource, silent = false) {
  const ds = activeDataSource.value
  if (!ds) return
  const id = resource.external_id
  if (expandedMap.value[id] && childrenMap.value[id]) return
  expandedMap.value = { ...expandedMap.value, [id]: true }
  loadingChildren.value = { ...loadingChildren.value, [id]: true }
  try {
    const list = unwrapList<Resource>(await listResources(ds.id, id, resourceSettings()))
    childrenMap.value = { ...childrenMap.value, [id]: list }
  } catch (error) {
    expandedMap.value = { ...expandedMap.value, [id]: false }
    if (!silent) {
      MessagePlugin.error(extractError(error, t('integrations.atlassian.loadResourcesFailed')))
    }
  } finally {
    loadingChildren.value = { ...loadingChildren.value, [id]: false }
  }
}

function toggleExpand(resource: Resource) {
  const id = resource.external_id
  if (expandedMap.value[id]) {
    expandedMap.value = { ...expandedMap.value, [id]: false }
    return
  }
  void loadChildren(resource)
}

async function saveResources(triggerSyncAfter: boolean) {
  if (!validateConnectionInputs(true)) return
  if (selectedIds.value.length === 0) {
    MessagePlugin.warning(t('integrations.atlassian.validationRequired'))
    return
  }
  saving.value = true
  try {
    let ds = activeDataSource.value
    if (!ds) {
      ds = await createDraftDataSource()
    } else if (pat.value.trim()) {
      await persistCredentialsIfNeeded(ds)
    }
    const site = normalizedSiteUrl()
    const res: any = await updateDataSource(ds.id, {
      name: ds.name || DATASOURCE_NAME,
      type: 'atlassian',
      knowledge_base_id: selectedKbId.value,
      config: {
        type: 'atlassian',
        resource_ids: [...selectedIds.value],
        settings: connectionSettings(),
      },
      sync_schedule: syncSchedule.value || ds.sync_schedule || DEFAULT_SYNC_SCHEDULE,
      sync_mode: ds.sync_mode || 'incremental',
      conflict_strategy: ds.conflict_strategy || 'overwrite',
      status: 'active',
    } as any)
    activeDataSource.value = (res?.data || res) as DataSource
    savedSiteUrl.value = site
    await refreshDataSource()
    MessagePlugin.success(t('integrations.atlassian.saved'))
    if (triggerSyncAfter) {
      await triggerSyncNow()
    }
  } catch (error) {
    MessagePlugin.error(extractError(error, t('integrations.atlassian.saveFailed')))
  } finally {
    saving.value = false
  }
}

async function triggerSyncNow() {
  const ds = activeDataSource.value
  if (!ds) return
  try {
    syncing.value = true
    await triggerSync(ds.id)
    MessagePlugin.success(t('integrations.atlassian.syncTriggered'))
    await refreshDataSource()
    schedulePoll()
  } catch (error) {
    syncing.value = false
    MessagePlugin.error(extractError(error, t('integrations.atlassian.syncFailed')))
  }
}

onMounted(async () => {
  await loadKnowledgeBases()
})

onBeforeUnmount(() => {
  clearPollTimer()
})
</script>

<style scoped lang="less">
@import (reference) '@/components/css/settings-section.less';

.atlassian-settings {
  display: flex;
  flex-direction: column;
  gap: 20px;
  max-width: 880px;
}

.section-header {
  .settings-section-header();
  margin-bottom: 4px;
}

.atlassian-card {
  padding: 20px 22px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md, 8px);
  background: var(--td-bg-color-container);
}

.atlassian-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 6px;

  h3 {
    margin: 0;
    font-size: var(--app-text-lg);
    font-weight: 600;
    color: var(--td-text-color-primary);
  }
}

.atlassian-card__hint {
  margin: 4px 0 0;
  font-size: var(--app-text-md);
  line-height: 1.5;
  color: var(--td-text-color-secondary);
}

.status-pill {
  flex-shrink: 0;
  padding: 2px 10px;
  border-radius: 999px;
  font-size: var(--app-text-xs);
  line-height: 20px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);

  &--active {
    background: var(--td-success-color-light);
    color: var(--td-success-color);
  }

  &--error {
    background: var(--td-error-color-light);
    color: var(--td-error-color);
  }
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px 20px;
  margin-top: 16px;
}

.form-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.form-label {
  font-size: var(--app-text-md);
  font-weight: 500;
  color: var(--td-text-color-primary);
}

.form-hint {
  margin: 0;
  font-size: var(--app-text-xs);
  line-height: 1.5;
  color: var(--td-text-color-secondary);

  &--warning {
    color: var(--td-warning-color);
  }
}

.product-checkboxes {
  display: flex;
  align-items: center;
  gap: 20px;
  min-height: 32px;
}

.resources-head__actions {
  display: flex;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 10px;
  flex-shrink: 0;
}

.jql-input {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 260px;

  .form-hint {
    margin: 0;
  }
}

.action-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}

.action-feedback {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--app-text-md);

  &--success {
    color: var(--td-success-color);
  }

  &--error {
    color: var(--td-error-color);
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.empty-hint {
  margin-top: 12px;
  font-size: var(--app-text-md);
  line-height: 1.6;
  color: var(--td-text-color-secondary);

  &--small {
    margin: 6px 0 2px 24px;
    font-size: var(--app-text-xs);
  }
}

.resource-groups {
  display: flex;
  flex-direction: column;
  gap: 16px;
  margin-top: 14px;
}

.resource-group {
  padding: 12px 14px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md, 8px);
  background: var(--td-bg-color-secondarycontainer);
}

.resource-group__title {
  margin-bottom: 8px;
  font-size: var(--app-text-md);
  font-weight: 600;
  color: var(--td-text-color-primary);
}

.resource-node {
  padding: 6px 0;

  & + & {
    border-top: 1px dashed var(--td-component-stroke);
  }
}

.resource-node__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.resource-node__children {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 4px 0 2px 24px;
  padding-left: 10px;
  border-left: 1px solid var(--td-component-stroke);
  max-height: 280px;
  overflow-y: auto;
}

.resource-child {
  padding: 2px 0;
}

.resource-name {
  color: var(--td-text-color-primary);
}

.resource-kind {
  margin-left: 6px;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
}

.project-title {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}

.project-title__icon {
  color: var(--td-text-color-secondary);
}

.expand-toggle {
  flex-shrink: 0;
  color: var(--td-brand-color);
}

.selection-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 14px;

  .action-row {
    margin-top: 0;
  }
}

.selection-count {
  font-size: var(--app-text-md);
  color: var(--td-text-color-secondary);
}

.sync-progress {
  margin-top: 14px;
}

.sync-progress__bar {
  position: relative;
  height: 6px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--td-bg-color-component);
}

.sync-progress__bar-fill {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 35%;
  border-radius: 999px;
  background: var(--td-brand-color);
  animation: atlassian-sync-indeterminate 1.4s ease-in-out infinite;
}

@keyframes atlassian-sync-indeterminate {
  0% {
    left: -35%;
  }

  100% {
    left: 100%;
  }
}

.sync-progress__text {
  margin-top: 8px;
  font-size: var(--app-text-md);
  color: var(--td-text-color-secondary);
}

.sync-result {
  margin-top: 14px;
}

.sync-result__line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--app-text-md);
  color: var(--td-text-color-primary);

  &--success {
    color: var(--td-success-color);
  }

  &--failed {
    color: var(--td-error-color);
  }

  &--partial,
  &--canceled {
    color: var(--td-warning-color);
  }
}

.sync-result__meta {
  margin-top: 6px;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-secondary);
}

@media (max-width: 720px) {
  .form-grid {
    grid-template-columns: 1fr;
  }
}
</style>
