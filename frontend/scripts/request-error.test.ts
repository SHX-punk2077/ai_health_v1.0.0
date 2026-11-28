// 纯逻辑回归：不依赖浏览器、Element Plus 或真实请求。
import assert from 'node:assert/strict'
import {
  applyBusinessError,
  resolveBusinessError,
  type BusinessErrorEffects,
} from '../src/utils/request-error.ts'

let passed = 0
function test(name: string, fn: () => void) {
  fn()
  passed += 1
  console.log('ok - ' + name)
}

function recorder() {
  const calls = { clear: 0, redirect: 0, notices: [] as string[] }
  const effects: BusinessErrorEffects = {
    clearToken: () => {
      calls.clear += 1
    },
    redirectToLogin: () => {
      calls.redirect += 1
    },
    notify: (message) => {
      calls.notices.push(message)
    },
  }
  return { calls, effects }
}

test('仅 20001/20002/20003 视为认证失效并清除登录态', () => {
  for (const code of [20001, 20002, 20003]) {
    const { calls, effects } = recorder()
    applyBusinessError(code, '登录状态失效', effects)
    assert.equal(calls.clear, 1)
    assert.equal(calls.redirect, 1)
    assert.deepEqual(calls.notices, ['登录状态失效'])
    assert.equal(resolveBusinessError(code).action, 'logout')
  }
})

test('20005 保留 Token、不跳登录，并显示无权限提示', () => {
  const { calls, effects } = recorder()
  applyBusinessError(20005, '没有权限执行该操作', effects)
  assert.equal(calls.clear, 0)
  assert.equal(calls.redirect, 0)
  assert.deepEqual(calls.notices, ['没有权限执行该操作'])
  assert.deepEqual(resolveBusinessError(20005), {
    action: 'forbidden',
    message: '没有权限执行该操作',
  })
})

test('20004 密码错误属于普通业务错误，不能清除登录态', () => {
  const { calls, effects } = recorder()
  applyBusinessError(20004, '用户名或密码错误', effects)
  assert.equal(calls.clear, 0)
  assert.equal(calls.redirect, 0)
  assert.deepEqual(calls.notices, ['用户名或密码错误'])
  assert.equal(resolveBusinessError(20004).action, 'notice')
})

test('普通业务错误不误清除 Token', () => {
  for (const code of [10001, 40010, 50002]) {
    const { calls, effects } = recorder()
    applyBusinessError(code, '业务提示', effects)
    assert.equal(calls.clear, 0)
    assert.equal(calls.redirect, 0)
    assert.deepEqual(calls.notices, ['业务提示'])
    assert.equal(resolveBusinessError(code).action, 'notice')
  }
})

test('无后端文案时各动作有稳定兜底', () => {
  assert.equal(resolveBusinessError(20001).message, '登录已过期，请重新登录')
  assert.equal(resolveBusinessError(20005).message, '没有权限执行该操作')
  assert.equal(resolveBusinessError(10001).message, '请求失败')
})

console.log('\n' + passed + ' frontend request error checks passed')
