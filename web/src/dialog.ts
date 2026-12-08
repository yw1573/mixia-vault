export interface DialogOptions {
  title: string
  message?: string
  fieldLabel?: string
  defaultValue?: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}

export interface DialogApi {
  prompt(o: DialogOptions): Promise<string | null>
  confirm(o: DialogOptions): Promise<boolean>
}

let impl: DialogApi | null = null

export function setDialogApi(api: DialogApi | null): void {
  impl = api
}

// 未注册实现时（例如单测中未挂载 AppDialog）走安全默认值
export const dialog: DialogApi = {
  prompt: (o) => (impl ? impl.prompt(o) : Promise.resolve(null)),
  confirm: (o) => (impl ? impl.confirm(o) : Promise.resolve(false)),
}
