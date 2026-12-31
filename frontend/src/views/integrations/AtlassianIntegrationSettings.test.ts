import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { runInNewContext } from 'node:vm'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import { createRenderer, h, nextTick, ref } from 'vue'

const require = createRequire(import.meta.url)
const filename = fileURLToPath(new URL('./AtlassianIntegrationSettings.vue', import.meta.url))
const { descriptor } = parse(readFileSync(filename, 'utf8'), { filename })
const script = compileScript(descriptor, { id: 'atlassian-settings-test' }).content
  .replace('__expose();', '')
  .replace('return __returned__', '__expose(__returned__); return __returned__')
const compiled = ts.transpileModule(script, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText

const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value))

async function flush() {
  for (let i = 0; i < 4; i++) {
    await new Promise(resolve => setImmediate(resolve))
    await nextTick()
  }
}

async function fixture(options: {
  dataSources?: any[]
  resources?: any[]
  children?: Record<string, any[]>
} = {}) {
  const calls: Array<{ method: string; args: any[]; settings?: any }> = []
  const errors: string[] = []
  const warnings: string[] = []
  const store = new Map<string, any>()
  for (const ds of options.dataSources || []) store.set(ds.id, clone(ds))
  const resources = options.resources || []
  const children = options.children || {}

  const api = {
    async createDataSource(data: any) {
      calls.push({ method: 'createDataSource', args: [clone(data)] })
      const created = { id: 'ds-new', ...clone(data), latest_sync_log: null }
      store.set(created.id, created)
      return { data: clone(created) }
    },
    async updateDataSource(id: string, data: any) {
      calls.push({ method: 'updateDataSource', args: [id, clone(data)] })
      const updated = { ...(store.get(id) || { id }), ...clone(data), id }
      store.set(id, updated)
      return { data: clone(updated) }
    },
    async listDataSources() {
      calls.push({ method: 'listDataSources', args: [] })
      return { data: Array.from(store.values()).map(item => clone(item)) }
    },
    async putDataSourceCredentials(id: string, credentials: Record<string, string>, type: string) {
      calls.push({ method: 'putDataSourceCredentials', args: [id, clone(credentials), type] })
    },
    async validateCredentials(type: string, credentials: Record<string, string>) {
      calls.push({ method: 'validateCredentials', args: [type, clone(credentials)] })
    },
    async validateConnection(id: string, type: string) {
      calls.push({ method: 'validateConnection', args: [id, type] })
    },
    async listResources(id: string, parentId?: string, settings?: any) {
      calls.push({ method: 'listResources', args: [id, parentId], settings: clone(settings) })
      return { data: clone(parentId ? (children[parentId] || []) : resources) }
    },
    async triggerSync(id: string) {
      calls.push({ method: 'triggerSync', args: [id] })
    },
  }

  const exports: any = {}
  runInNewContext(compiled, {
    exports,
    require(name: string) {
      if (name === 'vue') return require('vue')
      if (name === 'vue-i18n') return { useI18n: () => ({ t: (key: string) => key }) }
      if (name === 'tdesign-vue-next') {
        return {
          MessagePlugin: {
            success() {},
            error: (message: string) => errors.push(message),
            warning: (message: string) => warnings.push(message),
          },
        }
      }
      if (name === '@/api/knowledge-base') {
        return { listKnowledgeBases: async () => ({ data: [{ id: 'kb-ewas', name: 'EWaS software requirement' }] }) }
      }
      if (name === '@/api/datasource') return api
      return { default: {} }
    },
    console: { error() {} },
    window: { setTimeout: () => 0, clearTimeout: () => {} },
  })

  const component = exports.default
  component.render = () => null
  const renderer = createRenderer<any, any>({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, setElementText() {}, setText() {}, patchProp() {},
    parentNode: () => null, nextSibling: () => null,
  })
  const instance = ref<any>()
  const app = renderer.createApp({ render: () => h(component, { ref: instance }) })
  app.mount({})
  await flush()

  return {
    vm: instance.value,
    calls,
    errors,
    warnings,
    callsOf: (method: string) => calls.filter(call => call.method === method),
    close: () => app.unmount(),
  }
}

const jiraProjectResource = {
  external_id: 'jira:project:EWAS',
  type: 'jira_project',
  name: 'EWaS',
  has_children: true,
  metadata: { project_key: 'EWAS' },
}
const jiraChildren = {
  'jira:project:EWAS': [
    { external_id: 'jira:project:EWAS:requirements', type: 'jira_requirements', name: 'Requirements' },
    { external_id: 'jira:project:EWAS:defects', type: 'jira_defects', name: 'Defects' },
  ],
}

test('saves Atlassian connection parameters and periodic sync schedule with standard datasource fields', async () => {
  const f = await fixture()
  try {
    const { vm } = f
    assert.equal(vm.selectedKbId, 'kb-ewas')
    assert.equal(vm.siteUrl, 'https://honeywell.atlassian.net')
    assert.equal(vm.syncSchedule, '0 0 */6 * * *')
    assert.deepEqual(
      Array.from(vm.scheduleOptions, (option: any) => option.value),
      ['0 */30 * * * *', '0 0 * * * *', '0 0 */6 * * *', '0 0 */12 * * *', '0 0 2 * * *'],
    )
    assert.equal(vm.scheduleOptions[0].label, 'datasource.schedule30min')

    vm.pat = 'test-pat'
    vm.email = 'joseph@example.com'
    vm.siteUrl = 'https://honeywell.atlassian.net/'
    vm.syncSchedule = '0 0 2 * * *'
    await vm.saveConnection()

    const create = f.callsOf('createDataSource')
    assert.equal(create.length, 1)
    assert.equal(create[0].args[0].type, 'atlassian')
    assert.equal(create[0].args[0].knowledge_base_id, 'kb-ewas')
    assert.deepEqual(create[0].args[0].config.credentials, { pat: 'test-pat' })
    assert.deepEqual(create[0].args[0].config.settings, {
      base_url: 'https://honeywell.atlassian.net',
      email: 'joseph@example.com',
      products: ['confluence', 'jira'],
    })
    assert.equal(create[0].args[0].sync_schedule, '0 0 2 * * *')
    assert.equal(create[0].args[0].sync_mode, 'incremental')
    assert.equal(create[0].args[0].conflict_strategy, 'overwrite')
    assert.equal(create[0].args[0].status, 'paused')

    const update = f.callsOf('updateDataSource')
    assert.equal(update.length, 1)
    assert.equal(update[0].args[0], 'ds-new')
    assert.deepEqual(update[0].args[1].config.settings, {
      base_url: 'https://honeywell.atlassian.net',
      email: 'joseph@example.com',
      products: ['confluence', 'jira'],
    })
    assert.equal(update[0].args[1].sync_schedule, '0 0 2 * * *')
    assert.equal(update[0].args[1].status, 'paused')

    // Saving the connection performs a resource load so the picker is ready.
    const loadCalls = f.callsOf('listResources')
    assert.equal(loadCalls.length, 1)
    assert.deepEqual(loadCalls[0].args.slice(0, 1), ['ds-new'])
  } finally {
    f.close()
  }
})

test('loads saved Atlassian parameters and persists a changed periodic sync schedule', async () => {
  const dataSource = {
    id: 'ds-atl',
    name: 'Atlassian (Confluence + Jira)',
    type: 'atlassian',
    status: 'active',
    knowledge_base_id: 'kb-ewas',
    config: {
      type: 'atlassian',
      resource_ids: ['jira:project:EWAS:requirements'],
      settings: { base_url: 'https://honeywell.atlassian.net', email: 'joseph@example.com' },
    },
    sync_schedule: '0 0 */12 * * *',
    sync_mode: 'incremental',
    conflict_strategy: 'overwrite',
    sync_deletions: false,
  }
  const f = await fixture({
    dataSources: [dataSource],
    resources: [jiraProjectResource],
    children: jiraChildren,
  })
  try {
    const { vm } = f
    assert.equal(vm.activeDataSource.id, 'ds-atl')
    assert.equal(vm.siteUrl, 'https://honeywell.atlassian.net')
    assert.equal(vm.email, 'joseph@example.com')
    assert.equal(vm.syncSchedule, '0 0 */12 * * *')
    assert.deepEqual(Array.from(vm.selectedIds), ['jira:project:EWAS:requirements'])
    assert.equal(vm.expandedMap['jira:project:EWAS'], true)
    assert.equal(vm.childrenMap['jira:project:EWAS'].length, 2)

    vm.syncSchedule = '0 0 * * * *'
    await vm.saveResources(false)

    const updates = f.callsOf('updateDataSource')
    const last = updates[updates.length - 1]
    assert.equal(last.args[0], 'ds-atl')
    assert.equal(last.args[1].sync_schedule, '0 0 * * * *')
    assert.equal(last.args[1].sync_mode, 'incremental')
    assert.equal(last.args[1].conflict_strategy, 'overwrite')
    assert.equal(last.args[1].status, 'active')
    assert.deepEqual(last.args[1].config.resource_ids, ['jira:project:EWAS:requirements'])
    assert.deepEqual(last.args[1].config.settings, {
      base_url: 'https://honeywell.atlassian.net',
      email: 'joseph@example.com',
      products: ['confluence', 'jira'],
    })
    assert.equal(f.callsOf('putDataSourceCredentials').length, 0)
  } finally {
    f.close()
  }
})

test('manually loads resources for a saved connection and saves the picked resources', async () => {
  const dataSource = {
    id: 'ds-atl',
    name: 'Atlassian (Confluence + Jira)',
    type: 'atlassian',
    status: 'paused',
    knowledge_base_id: 'kb-ewas',
    config: {
      type: 'atlassian',
      resource_ids: [],
      settings: { base_url: 'https://honeywell.atlassian.net', email: 'joseph@example.com' },
    },
    sync_schedule: '0 */30 * * * *',
    sync_mode: 'incremental',
    conflict_strategy: 'overwrite',
    sync_deletions: false,
  }
  const confluenceSpace = {
    external_id: 'confluence:space:ENG',
    type: 'confluence_space',
    name: 'Engineering',
    has_children: true,
    metadata: { space_key: 'ENG' },
  }
  const f = await fixture({
    dataSources: [dataSource],
    resources: [confluenceSpace, jiraProjectResource],
    children: jiraChildren,
  })
  try {
    const { vm } = f
    assert.equal(vm.resourcesLoaded, false)
    assert.equal(f.callsOf('listResources').length, 0)

    // Manual "load resources" invocation after the connection settings are saved.
    await vm.loadResources()
    const roots = f.callsOf('listResources')
    assert.equal(roots.length, 1)
    assert.equal(roots[0].args[0], 'ds-atl')
    assert.equal(roots[0].args[1], undefined)
    assert.equal(vm.resourcesLoaded, true)
    assert.equal(vm.confluenceSpaces.length, 1)
    assert.equal(vm.jiraProjects.length, 1)

    await vm.loadChildren(vm.jiraProjects[0])
    assert.equal(vm.expandedMap['jira:project:EWAS'], true)
    assert.deepEqual(
      Array.from(vm.childrenMap['jira:project:EWAS'], (item: any) => item.external_id),
      ['jira:project:EWAS:requirements', 'jira:project:EWAS:defects'],
    )

    vm.toggleResource('jira:project:EWAS:requirements', true)
    assert.deepEqual(Array.from(vm.selectedIds), ['jira:project:EWAS:requirements'])
    await vm.saveResources(false)

    const updates = f.callsOf('updateDataSource')
    const last = updates[updates.length - 1]
    assert.equal(last.args[1].sync_schedule, '0 */30 * * * *')
    assert.equal(last.args[1].status, 'active')
    assert.deepEqual(last.args[1].config.resource_ids, ['jira:project:EWAS:requirements'])
    assert.deepEqual(last.args[1].config.settings, {
      base_url: 'https://honeywell.atlassian.net',
      email: 'joseph@example.com',
      products: ['confluence', 'jira'],
    })
  } finally {
    f.close()
  }
})

test('product checkboxes keep at least one product and expose JQL only for Jira-only', async () => {
  const f = await fixture()
  try {
    const { vm } = f
    assert.deepEqual(Array.from(vm.selectedProducts), ['confluence', 'jira'])
    assert.equal(vm.jiraOnly, false)

    vm.toggleProduct('confluence', false)
    assert.deepEqual(Array.from(vm.selectedProducts), ['jira'])
    assert.equal(vm.jiraOnly, true)

    // Unchecking the last product is rejected so an integration always has scope.
    vm.toggleProduct('jira', false)
    assert.deepEqual(Array.from(vm.selectedProducts), ['jira'])
    assert.ok(f.warnings.includes('integrations.atlassian.productRequired'))
    assert.equal(vm.jiraOnly, true)

    vm.toggleProduct('confluence', true)
    assert.deepEqual(Array.from(vm.selectedProducts), ['jira', 'confluence'])
    assert.equal(vm.jiraOnly, false)
    assert.equal(vm.effectiveJql(), '')
  } finally {
    f.close()
  }
})

test('Jira-only connection test and resource load carry products and JQL', async () => {
  const f = await fixture()
  try {
    const { vm } = f
    vm.pat = 'test-pat'
    vm.email = 'joseph@example.com'
    vm.toggleProduct('confluence', false)
    vm.jql = 'project = EWAS AND status != Done'

    await vm.testConnection()
    const validate = f.callsOf('validateCredentials')
    assert.equal(validate.length, 1)
    assert.equal(validate[0].args[0], 'atlassian')
    assert.deepEqual(validate[0].args[1].products, ['jira'])
    assert.equal(validate[0].args[1].jql, 'project = EWAS AND status != Done')
    assert.equal(vm.testResult, 'success')

    await vm.loadResources()
    const create = f.callsOf('createDataSource')
    assert.equal(create.length, 1)
    assert.deepEqual(create[0].args[0].config.settings.products, ['jira'])
    assert.equal(create[0].args[0].config.settings.jql, 'project = EWAS AND status != Done')

    const load = f.callsOf('listResources')
    assert.equal(load.length, 1)
    assert.deepEqual(load[0].settings, {
      products: ['jira'],
      jql: 'project = EWAS AND status != Done',
    })
  } finally {
    f.close()
  }
})

test('loads saved Jira-only settings and drops JQL when Confluence is re-enabled', async () => {
  const dataSource = {
    id: 'ds-atl',
    name: 'Atlassian (Confluence + Jira)',
    type: 'atlassian',
    status: 'active',
    knowledge_base_id: 'kb-ewas',
    config: {
      type: 'atlassian',
      resource_ids: ['jira:project:EWAS:requirements'],
      settings: {
        base_url: 'https://honeywell.atlassian.net',
        email: 'joseph@example.com',
        products: ['jira'],
        jql: 'project = EWAS',
      },
    },
    sync_schedule: '0 0 */6 * * *',
    sync_mode: 'incremental',
    conflict_strategy: 'overwrite',
    sync_deletions: false,
  }
  const f = await fixture({
    dataSources: [dataSource],
    resources: [jiraProjectResource],
    children: jiraChildren,
  })
  try {
    const { vm } = f
    assert.deepEqual(Array.from(vm.selectedProducts), ['jira'])
    assert.equal(vm.jiraOnly, true)
    assert.equal(vm.jql, 'project = EWAS')
    assert.deepEqual(f.callsOf('listResources')[0].settings, {
      products: ['jira'],
      jql: 'project = EWAS',
    })

    vm.toggleProduct('confluence', true)
    assert.equal(vm.jiraOnly, false)
    assert.equal(vm.effectiveJql(), '')
    await vm.saveConnection()

    const updates = f.callsOf('updateDataSource')
    const last = updates[updates.length - 1]
    assert.deepEqual(last.args[1].config.settings.products, ['jira', 'confluence'])
    assert.equal('jql' in last.args[1].config.settings, false)
  } finally {
    f.close()
  }
})
