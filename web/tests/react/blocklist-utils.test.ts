import { describe, expect, it } from 'vitest'
import { blockBackendLabel, parseBlocklistInput } from '../../src/pages/SecurityHub/blocklist/blocklist-utils'

describe('blocklist-utils', () => {
  it('parses mixed IPv4 / IPv6 addresses and CIDRs with separators and dedupes', () => {
    const res = parseBlocklistInput('203.0.113.10, 2001:db8::5，192.0.2.0/24; 2001:db8::5\n2408:8000::/32')
    expect(res.valid).toEqual(['203.0.113.10', '2001:db8::5', '192.0.2.0/24', '2408:8000::/32'])
    expect(res.errors).toHaveLength(0)
  })

  it('rejects /0, loopback, unspecified, multicast and malformed addresses', () => {
    const res = parseBlocklistInput('0.0.0.0/0 ::/0 127.0.0.1 ::1 0.0.0.0 :: 224.0.0.1 999.1.1.1 not-an-ip')
    expect(res.valid).toHaveLength(0)
    expect(res.errors.length).toBeGreaterThanOrEqual(8)
  })

  it('blocks the exact current client IP (v4 or v6) on the client side', () => {
    const v4 = parseBlocklistInput('203.0.113.7, 198.51.100.9', '203.0.113.7')
    expect(v4.valid).toEqual(['198.51.100.9'])
    expect(v4.errors).toHaveLength(1)

    const v6 = parseBlocklistInput('2001:DB8::ABCD', '2001:db8::abcd')
    expect(v6.valid).toHaveLength(0)
    expect(v6.errors).toHaveLength(1)
  })

  it('enforces the 100-target batch limit', () => {
    const raw = Array.from({ length: 101 }, (_, i) => `203.0.113.${i % 255}`).join(' ')
    const res = parseBlocklistInput(raw)
    expect(res.errors[0]).toContain('100')
  })

  it('maps backend labels with fallback', () => {
    expect(blockBackendLabel('nftables')).toBe('nftables')
    expect(blockBackendLabel('ufw')).toBe('ufw')
    expect(blockBackendLabel('')).toBe('-')
  })
})
