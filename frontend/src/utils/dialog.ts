import { ElMessageBox } from 'element-plus'

/**
 * 统一的中文确认弹窗，返回用户是否确认。
 * 取消时不抛错，由调用方决定后续动作，避免各页面重复 try/catch。
 */
export async function confirmAction(
  message: string,
  title = '请确认',
  options: { confirmText?: string; cancelText?: string; danger?: boolean } = {},
): Promise<boolean> {
  try {
    await ElMessageBox.confirm(message, title, {
      confirmButtonText: options.confirmText || '确认',
      cancelButtonText: options.cancelText || '取消',
      type: options.danger ? 'warning' : 'info',
      customClass: 'app-confirm-box',
    })
    return true
  } catch {
    return false
  }
}
