import { useState } from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { DataTable } from '../../src/components/kit/DataTable'

function Demo() {
  const rows = [{ id: 'a', name: 'www.example.com' }, { id: 'b', name: 'api.example.com' }]
  const [selected, setSelected] = useState<string[]>([])
  const allChecked = selected.length === rows.length
  return (
    <div data-testid="outer" onClick={() => { (window as unknown as { __outerClicks: number }).__outerClicks++ }}>
      <DataTable
        ariaLabel="演示表格"
        rowKey={(r) => r.id}
        rows={rows}
        columns={[
          {
            key: 'select',
            header: (
              <input
                type="checkbox"
                aria-label="全选演示"
                checked={allChecked}
                onChange={(e) => setSelected(e.target.checked ? rows.map((r) => r.id) : [])}
              />
            ),
            cell: (r) => (
              <input
                type="checkbox"
                aria-label={`勾选 ${r.name}`}
                checked={selected.includes(r.id)}
                onChange={(e) => setSelected((cur) => e.target.checked ? [...cur, r.id] : cur.filter((id) => id !== r.id))}
              />
            )
          },
          { key: 'name', header: '域名' }
        ]}
      />
    </div>
  )
}

describe('DataTable 原生勾选框不被 RAC 网格点击吞掉', () => {
  it('表头全选与单行勾选均保持 checked，且交互点击不冒泡到外层网格容器', () => {
    ;(window as unknown as { __outerClicks: number }).__outerClicks = 0
    render(<Demo />)
    const all = screen.getByLabelText('全选演示') as HTMLInputElement
    const rowA = screen.getByLabelText('勾选 www.example.com') as HTMLInputElement
    fireEvent.click(all)
    expect(all.checked).toBe(true)
    expect(rowA.checked).toBe(true)
    fireEvent.click(rowA)
    expect(rowA.checked).toBe(false)
    expect(all.checked).toBe(false)
    expect((window as unknown as { __outerClicks: number }).__outerClicks).toBe(0)
  })
})
