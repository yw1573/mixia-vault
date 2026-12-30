import { computed, ref } from 'vue'

export type Locale = 'zh-CN' | 'en-US'
// 'auto' 表示跟随宿主（NAS 系统语言）；显式选择则固定为该语言
export type LocaleSetting = Locale | 'auto'

// 语言选项名称使用各自的本族语写法，不随当前界面语言变化
export const LOCALES: { value: LocaleSetting; label: string }[] = [
  { value: 'auto', label: '跟随系统' },
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en-US', label: 'English' },
]

const STORAGE_KEY = 'locale'

const zh = {
  'app.name': '密匣',

  'common.confirm': '确定',
  'common.cancel': '取消',
  'common.save': '保存',
  'common.delete': '删除',
  'common.edit': '编辑',
  'common.back': '返回',
  'common.copy': '复制',
  'common.copied': '已复制',
  'common.show': '显示',
  'common.hide': '隐藏',
  'common.create': '创建',
  'common.group': '分组',
  'common.groups': '分组',
  'common.title': '标题',
  'common.username': '用户名',
  'common.url': '网址',
  'common.password': '密码',
  'common.notes': '备注',
  'common.notSet': '未设置',
  'common.locked': '密码库已锁定',
  'common.chooseFile': '选择文件',
  'common.noFileChosen': '未选择任何文件',

  'clipboard.unsupported': '当前环境不支持剪贴板',

  'unlock.title': '解锁密码库',
  'unlock.subtitle': '输入主密码以访问保存在 NAS 上的密码库。',
  'unlock.masterPassword': '主密码',
  'unlock.submit': '解锁',
  'unlock.restoreNeedPassword': '请先在上方输入主密码，恢复时需要验证',
  'unlock.restoreConfirmTitle': '从备份恢复密码库',
  'unlock.restoreConfirmMessage': '将使用备份文件 vault.kdbx.bak 恢复密码库。当前损坏的文件会另存为 vault.kdbx.corrupt 以保留原件，备份文件保持不变。恢复前需验证主密码可以解开备份。',
  'unlock.restoreConfirmOk': '同意并恢复',
  'unlock.restoreConfirmCancel': '暂不恢复',
  'unlock.restoring': '正在恢复…',
  'unlock.restoreFromBackup': '从备份恢复…',

  'setup.title': '创建密码库',
  'setup.subtitle': '设置一个主密码，用于加密保存在 NAS 上的密码库。',
  'setup.confirmPassword': '确认主密码',
  'setup.submit': '创建',
  'setup.passwordTooShort': '主密码至少 8 个字符',
  'setup.passwordMismatch': '两次输入的主密码不一致',
  'setup.importHeading': '导入已有 .kdbx',
  'setup.replaceExisting': '替换现有密码库',
  'setup.importHint': '导入后需使用原密码库的主密码解锁。',

  'vault.searchPlaceholder': '搜索标题、用户名、网址',
  'vault.newEntry': '新建条目',
  'vault.newGroup': '新建分组',
  'vault.settings': '设置',
  'vault.lock': '锁定',
  'vault.count': '共 {count} 条',
  'vault.prevPage': '上一页',
  'vault.nextPage': '下一页',
  'vault.noEntries': '没有条目',
  'vault.selectEntryHint': '选择条目查看详情',
  'vault.totalEntries': '总条目',
  'vault.autoLock': '自动锁定',
  'vault.groupNameLabel': '分组名称',
  'vault.deleteGroupTitle': '删除分组',
  'vault.deleteGroupMessage': '删除该分组及其所有子分组和条目？',
  'vault.deleteEntryTitle': '删除条目',
  'vault.deleteEntryMessage': '删除该条目？',

  'detail.modifiedAt': '修改于 {time}',
  'detail.createdAt': '创建于 {time}',
  'detail.editTitle': '编辑条目',
  'entryForm.togglePasswordTitle': '显示/隐藏密码',
  'entryForm.copyPasswordTitle': '复制密码',
  'entryList.unsetUsername': '未设置用户名',

  'generator.expand': '使用密码生成器',
  'generator.collapse': '收起密码生成器',
  'generator.title': '密码生成器',
  'generator.length': '长度',
  'generator.lower': '小写',
  'generator.upper': '大写',
  'generator.digits': '数字',
  'generator.symbols': '符号',
  'generator.avoidRepeats': '避免重复字符',
  'generator.excludeAmbiguous': '排除易混淆字符',
  'generator.placeholder': '点击「生成」创建随机密码',
  'generator.generate': '生成',
  'generator.use': '使用',

  'settings.title': '设置',
  'settings.languageSection': '语言',
  'settings.languageLabel': '界面语言',
  'settings.languageHint': '切换后立即生效，无需刷新页面。',
  'settings.localeAuto': '跟随系统',
  'settings.session': '会话',
  'settings.idleLabel': '空闲自动锁定秒数',
  'settings.idleHint': '范围 30–86400 秒，默认 120，修改后立即生效。',
  'settings.idleInvalid': '请输入 30 到 86400 之间的整数',
  'settings.saved': '已保存',
  'settings.clipboard': '剪贴板',
  'settings.copySecondsLabel': '复制密码后自动清除秒数',
  'settings.copySecondsHint': '范围 3–60 秒。',
  'settings.copySecondsInvalid': '请输入 3 到 60 之间的整数',
  'settings.backup': '备份',
  'settings.backupDesc': '导出当前密码库为加密的 .kdbx 文件，可用于离线保存或迁移。',
  'settings.exportBackup': '导出加密库备份',
  'settings.uninstallWarning': '卸载应用可能删除数据，请定期导出备份。',
  'settings.csvExport': 'CSV 导出',
  'settings.includePassword': '包含密码明文',
  'settings.exportCsv': '导出 CSV',
  'settings.csvHint': '（CSV 为未加密格式，包含密码时将导出明文，请妥善保管。）',
  'settings.csvImport': 'CSV 导入',
  'settings.csvFile': 'CSV 文件',
  'settings.conflictStrategy': '冲突策略',
  'settings.strategySkip': '跳过',
  'settings.strategyOverwrite': '覆盖',
  'settings.strategyRename': '重命名',
  'settings.targetGroup': '目标分组',
  'settings.rootGroup': '根分组',
  'settings.rootGroupOption': '根分组（{name}）',
  'settings.importing': '导入中…',
  'settings.importBtn': '导入',
  'settings.importResult': '已导入 {imported} 条，跳过 {skipped} 条，失败 {failed} 条，新建分组 {createdGroups} 个',
  'settings.chooseCsv': '请选择要导入的 CSV 文件',
  'settings.readFailed': '读取文件失败',
  'settings.dangerZone': '危险区',
  'settings.dangerDesc': '锁定后将清除当前会话，需要重新输入主密码。',
  'settings.lockVault': '锁定密码库',
  'settings.exportCsvDialogTitle': '导出 CSV',
  'settings.exportCsvDialogMessage': '导出的 CSV 包含明文密码，请妥善保管。继续？',
  'settings.exportCsvDialogConfirm': '继续导出',
} as const

export type MessageKey = keyof typeof zh

const en: Record<MessageKey, string> = {
  'app.name': 'Mixia Vault',

  'common.confirm': 'OK',
  'common.cancel': 'Cancel',
  'common.save': 'Save',
  'common.delete': 'Delete',
  'common.edit': 'Edit',
  'common.back': 'Back',
  'common.copy': 'Copy',
  'common.copied': 'Copied',
  'common.show': 'Show',
  'common.hide': 'Hide',
  'common.create': 'Create',
  'common.group': 'Group',
  'common.groups': 'Groups',
  'common.title': 'Title',
  'common.username': 'Username',
  'common.url': 'URL',
  'common.password': 'Password',
  'common.notes': 'Notes',
  'common.notSet': 'Not set',
  'common.locked': 'Vault is locked',
  'common.chooseFile': 'Choose File',
  'common.noFileChosen': 'No file chosen',

  'clipboard.unsupported': 'Clipboard is not supported in this environment',

  'unlock.title': 'Unlock Vault',
  'unlock.subtitle': 'Enter your master password to access the vault stored on the NAS.',
  'unlock.masterPassword': 'Master password',
  'unlock.submit': 'Unlock',
  'unlock.restoreNeedPassword': 'Enter your master password above first; it is required for recovery.',
  'unlock.restoreConfirmTitle': 'Restore Vault from Backup',
  'unlock.restoreConfirmMessage': 'The vault will be restored from the backup file vault.kdbx.bak. The damaged file will be saved as vault.kdbx.corrupt to keep the original, and the backup file stays unchanged. Your master password must unlock the backup before recovery.',
  'unlock.restoreConfirmOk': 'Agree and Restore',
  'unlock.restoreConfirmCancel': "Don't Restore",
  'unlock.restoring': 'Restoring…',
  'unlock.restoreFromBackup': 'Restore from backup…',

  'setup.title': 'Create Vault',
  'setup.subtitle': 'Set a master password to encrypt your vault stored on the NAS.',
  'setup.confirmPassword': 'Confirm master password',
  'setup.submit': 'Create',
  'setup.passwordTooShort': 'Master password must be at least 8 characters',
  'setup.passwordMismatch': 'Passwords do not match',
  'setup.importHeading': 'Import existing .kdbx',
  'setup.replaceExisting': 'Replace existing vault',
  'setup.importHint': 'After importing, unlock with the original vault master password.',

  'vault.searchPlaceholder': 'Search title, username, URL',
  'vault.newEntry': 'New Entry',
  'vault.newGroup': 'New Group',
  'vault.settings': 'Settings',
  'vault.lock': 'Lock',
  'vault.count': '{count} items',
  'vault.prevPage': 'Previous',
  'vault.nextPage': 'Next',
  'vault.noEntries': 'No entries',
  'vault.selectEntryHint': 'Select an entry to view details',
  'vault.totalEntries': 'Total entries',
  'vault.autoLock': 'Auto-lock',
  'vault.groupNameLabel': 'Group name',
  'vault.deleteGroupTitle': 'Delete Group',
  'vault.deleteGroupMessage': 'Delete this group and all its subgroups and entries?',
  'vault.deleteEntryTitle': 'Delete Entry',
  'vault.deleteEntryMessage': 'Delete this entry?',

  'detail.modifiedAt': 'Modified {time}',
  'detail.createdAt': 'Created {time}',
  'detail.editTitle': 'Edit Entry',
  'entryForm.togglePasswordTitle': 'Show/hide password',
  'entryForm.copyPasswordTitle': 'Copy password',
  'entryList.unsetUsername': 'No username',

  'generator.expand': 'Use password generator',
  'generator.collapse': 'Hide password generator',
  'generator.title': 'Password generator',
  'generator.length': 'Length',
  'generator.lower': 'Lowercase',
  'generator.upper': 'Uppercase',
  'generator.digits': 'Digits',
  'generator.symbols': 'Symbols',
  'generator.avoidRepeats': 'Avoid repeated characters',
  'generator.excludeAmbiguous': 'Exclude ambiguous characters',
  'generator.placeholder': 'Click "Generate" to create a password',
  'generator.generate': 'Generate',
  'generator.use': 'Use',

  'settings.title': 'Settings',
  'settings.languageSection': 'Language',
  'settings.languageLabel': 'Interface language',
  'settings.languageHint': 'Takes effect immediately; no page reload needed.',
  'settings.localeAuto': 'Follow system',
  'settings.session': 'Session',
  'settings.idleLabel': 'Idle auto-lock (seconds)',
  'settings.idleHint': 'Range 30–86400 seconds, default 120; takes effect immediately.',
  'settings.idleInvalid': 'Enter an integer between 30 and 86400',
  'settings.saved': 'Saved',
  'settings.clipboard': 'Clipboard',
  'settings.copySecondsLabel': 'Clear copied password after (seconds)',
  'settings.copySecondsHint': 'Range 3–60 seconds.',
  'settings.copySecondsInvalid': 'Enter an integer between 3 and 60',
  'settings.backup': 'Backup',
  'settings.backupDesc': 'Export this vault as an encrypted .kdbx file for offline backup or migration.',
  'settings.exportBackup': 'Export encrypted backup',
  'settings.uninstallWarning': 'Uninstalling the app may delete data. Export backups regularly.',
  'settings.csvExport': 'CSV Export',
  'settings.includePassword': 'Include plaintext passwords',
  'settings.exportCsv': 'Export CSV',
  'settings.csvHint': '(CSV is unencrypted; plaintext passwords will be exported if included. Keep the file safe.)',
  'settings.csvImport': 'CSV Import',
  'settings.csvFile': 'CSV file',
  'settings.conflictStrategy': 'Conflict strategy',
  'settings.strategySkip': 'Skip',
  'settings.strategyOverwrite': 'Overwrite',
  'settings.strategyRename': 'Rename',
  'settings.targetGroup': 'Target group',
  'settings.rootGroup': 'Root group',
  'settings.rootGroupOption': 'Root group ({name})',
  'settings.importing': 'Importing…',
  'settings.importBtn': 'Import',
  'settings.importResult': 'Imported {imported}, skipped {skipped}, failed {failed}, created groups {createdGroups}',
  'settings.chooseCsv': 'Please choose a CSV file to import',
  'settings.readFailed': 'Failed to read file',
  'settings.dangerZone': 'Danger Zone',
  'settings.dangerDesc': 'Locking clears the current session; you will need to enter your master password again.',
  'settings.lockVault': 'Lock Vault',
  'settings.exportCsvDialogTitle': 'Export CSV',
  'settings.exportCsvDialogMessage': 'The exported CSV will contain plaintext passwords. Keep it safe. Continue?',
  'settings.exportCsvDialogConfirm': 'Continue Export',
}

const dictionaries: Record<Locale, Record<MessageKey, string>> = { 'zh-CN': zh, 'en-US': en }

function readStoredSetting(): LocaleSetting | null {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    return v === 'zh-CN' || v === 'en-US' || v === 'auto' ? v : null
  } catch {
    return null
  }
}

// 宿主（NAS）系统语言，由 UGOS CloudWindow ready 动作回传；可能晚于首屏到达
const hostLocale = ref<Locale | null>(null)

// 用户偏好：显式选择固定语言；auto 表示跟随宿主（NAS）系统语言
const setting = ref<LocaleSetting>(readStoredSetting() ?? 'auto')

// 语言判定优先级：用户显式选择 > 宿主（NAS）系统语言 > 浏览器语言。
// 浏览器语言在 PC 客户端场景下反映的是"访问端电脑"的语言，与 NAS 系统语言无关，
// 因此宿主语言优先。不支持的语言一律回退英语（平台要求）。
function mapLocale(raw: string): Locale {
  const tag = raw.trim().toLowerCase().replace('_', '-')
  if (tag.startsWith('zh')) return 'zh-CN'
  return 'en-US'
}

function browserLocale(): Locale {
  try {
    const lang = (typeof navigator !== 'undefined' && navigator.language) || ''
    return mapLocale(lang)
  } catch {
    return 'en-US'
  }
}

function resolveLocale(): Locale {
  if (setting.value === 'zh-CN' || setting.value === 'en-US') return setting.value
  if (hostLocale.value) return hostLocale.value
  return browserLocale()
}

export function detectLocale(): Locale {
  return resolveLocale()
}

export const locale = ref<Locale>(resolveLocale())

// 当前语言偏好（auto 表示跟随系统），供设置页下拉框回显
export const localeSetting = computed<LocaleSetting>(() => setting.value)

export function setLocale(next: LocaleSetting) {
  setting.value = next
  try {
    if (next === 'auto') localStorage.removeItem(STORAGE_KEY)
    else localStorage.setItem(STORAGE_KEY, next)
  } catch {
    /* 存储不可用时仅在当前会话生效 */
  }
  locale.value = resolveLocale()
  applyDocumentLang()
}

// setHostLocale 接收 UGOS 宿主回传的系统语言；仅在"跟随系统"偏好下改变界面语言。
export function setHostLocale(raw: string) {
  const next = mapLocale(raw)
  if (hostLocale.value === next) return
  hostLocale.value = next
  if (setting.value === 'auto') {
    locale.value = next
    applyDocumentLang()
  }
}

// clearHostLocale 清除已知的宿主语言（仅供测试与宿主不可用时回退到浏览器语言）。
export function clearHostLocale() {
  hostLocale.value = null
  if (setting.value === 'auto') locale.value = resolveLocale()
}

export function t(key: MessageKey, params?: Record<string, string | number>): string {
  const dict = dictionaries[locale.value] ?? en
  let text: string = dict[key] ?? en[key] ?? key
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.replaceAll(`{${name}}`, String(value))
    }
  }
  return text
}

export function applyDocumentLang() {
  if (typeof document === 'undefined') return
  document.documentElement.lang = locale.value
  document.title = t('app.name')
}

// 供测试断言字典完整性使用
export const messages = dictionaries
