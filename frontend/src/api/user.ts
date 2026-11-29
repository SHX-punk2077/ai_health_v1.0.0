import { http } from '@/utils/request'
import type { UserInfo } from '@/types/api'

export interface UserUpdatePayload {
  nickname?: string
  email?: string
  phone?: string
  avatar?: string
}

export interface RoleItem {
  id: string
  roleCode: string
  roleName: string
  description: string
  status: number
}

export function getProfile() {
  return http<UserInfo>({ url: '/users/profile', method: 'get' })
}

export function updateProfile(data: UserUpdatePayload) {
  return http<UserInfo>({ url: '/users/profile', method: 'put', data })
}

export function listRoles() {
  return http<RoleItem[]>({ url: '/users/roles', method: 'get' })
}
