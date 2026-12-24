import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock } = vi.hoisted(() => ({
  apiMock: {
    get: vi.fn(),
    post: vi.fn()
  }
}))

vi.mock('../../src/api', () => ({ default: apiMock }))

import { AppBindDialog } from '../../src/components/AppBindDialog'
import { WindowsBindDialog } from '../../src/components/WindowsBindDialog'

beforeEach(() => {
  apiMock.get.mockReset()
  apiMock.post.mockReset()
})

describe('AppBindDialog & WindowsBindDialog separation', () => {
  it('AppBindDialog calls mobile APP bind endpoints and renders QR code without Windows import copy', async () => {
    let generated = false
    apiMock.get.mockImplementation(async (url: string) => {
      if (url === '/auth/bind/status') return { enabled: generated, bound: false }
      if (url === '/auth/app-bind') return { host: 'https://panel.example.com', entrance: 'ent1' }
      return {}
    })
    apiMock.post.mockImplementation(async (url: string) => {
      if (url === '/auth/bind/generate') {
        generated = true
        return { key: 'appkey1234567890' }
      }
      return {}
    })

    render(<AppBindDialog open onOpenChange={() => {}} />)

    await waitFor(() => expect(apiMock.get).toHaveBeenCalledWith('/auth/bind/status'))
    const genBtn = await screen.findByRole('button', { name: '生成 APP 绑定密钥' })
    fireEvent.click(genBtn)

    await waitFor(() => expect(apiMock.post).toHaveBeenCalledWith('/auth/bind/generate'))
    expect(await screen.findByText('appkey1234567890')).toBeTruthy()
    expect(screen.queryByText('复制绑定链接')).toBeNull()
    expect(apiMock.post).not.toHaveBeenCalledWith('/auth/windows-bind/generate')
  })

  it('WindowsBindDialog calls independent Windows bind endpoints and renders clupanel://winbind link', async () => {
    let generated = false
    apiMock.get.mockImplementation(async (url: string) => {
      if (url === '/auth/windows-bind/status') return { enabled: generated, bound: false }
      if (url === '/auth/windows-bind/info') return { host: 'https://panel.example.com:8443', entrance: 'winent' }
      return {}
    })
    apiMock.post.mockImplementation(async (url: string) => {
      if (url === '/auth/windows-bind/generate') {
        generated = true
        return { key: 'winkey9876543210' }
      }
      return {}
    })

    render(<WindowsBindDialog open onOpenChange={() => {}} />)

    await waitFor(() => expect(apiMock.get).toHaveBeenCalledWith('/auth/windows-bind/status'))
    const genBtn = await screen.findByRole('button', { name: '生成 Windows 绑定密钥' })
    fireEvent.click(genBtn)

    await waitFor(() => expect(apiMock.post).toHaveBeenCalledWith('/auth/windows-bind/generate'))
    expect(await screen.findByText(/clupanel:\/\/winbind\?v=1&host=https%3A%2F%2Fpanel\.example\.com%3A8443&entrance=winent&key=winkey9876543210/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '复制绑定链接' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '直接唤起客户端' })).toBeTruthy()
    expect(apiMock.post).not.toHaveBeenCalledWith('/auth/bind/generate')
  })
})
