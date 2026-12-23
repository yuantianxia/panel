import { CornerDownRight, HardDrive, RefreshCw } from 'lucide-react'
import { Alert, Button, DataTable, EmptyState, FormField, Input, Panel, StatusPill, type DataTableColumn } from '../../components/kit'
import { useDiskMountModel, type DiskDevice } from './useDiskMountModel'

function diskSize(bytes: number) {
  const unit = bytes >= 1024 ** 4 ? 'TiB' : 'GiB'
  return `${(bytes / (unit === 'TiB' ? 1024 ** 4 : 1024 ** 3)).toFixed(1)} ${unit}`
}

export function DiskMountPanel() {
  const model = useDiskMountModel()
  const available = model.devices.filter((device) => !device.reason).length
  const columns: DataTableColumn<DiskDevice>[] = [
    {
      key: 'device', header: '硬盘 / 分区', width: 170,
      cell: (device) => (
        <div className={`flex min-w-0 items-center gap-2 ${device.parent ? 'pl-3' : ''}`}>
          {device.parent ? <CornerDownRight className="size-4 shrink-0 text-muted" /> : <HardDrive className="size-4 shrink-0 text-muted" />}
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-sm">{device.name}</b>
            <span className="text-xs text-muted">{device.parent ? `分区 · ${device.parent}` : device.model || '块设备'}</span>
          </div>
        </div>
      )
    },
    { key: 'size', header: '容量', width: 90, align: 'end', cell: (device) => <span className="whitespace-nowrap font-mono tabular-nums">{diskSize(device.size)}</span> },
    { key: 'filesystem', header: '文件系统', width: 90, cell: (device) => <span className="font-mono">{device.filesystem || '未识别'}</span> },
    {
      key: 'status', header: '挂载状态', width: 220,
      cell: (device) => (
        <div className="flex flex-col items-start gap-1">
          <div className="flex flex-wrap items-center gap-1">
            <StatusPill tone={device.system ? 'neutral' : device.mountpoints.length ? 'ok' : device.reason ? 'warn' : 'info'} label={device.system ? '系统盘' : device.mountpoints.length ? '已挂载' : device.reason ? '不可挂载' : '可挂载'} />
            {device.persistent ? <StatusPill tone="neutral" label="开机自动挂载" /> : null}
          </div>
          <span className="break-all text-xs text-muted">{device.mountpoints.join('、') || device.reason || '未挂载，可配置独立空目录'}</span>
        </div>
      )
    },
    {
      key: 'action', header: '操作', width: 100, align: 'end',
      cell: (device) => <Button size="sm" type={model.selected?.name === device.name ? 'primary' : 'text'} disabled={!!device.reason || model.busy || model.loading || !model.canManage} onClick={() => model.select(device)} ariaLabel={`选择 ${device.name}`}>{model.selected?.name === device.name ? '已选择' : '选择'}</Button>
    }
  ]

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <Panel title="硬盘挂载" icon={HardDrive} description="自动检测当前服务器硬盘；选择已有文件系统的空闲设备，配置挂载目录与开机持久化。" actions={<Button size="sm" icon={RefreshCw} loading={model.loading} disabled={model.busy} onClick={() => void model.reload()}>重新检测</Button>}>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
          <StatusPill tone="neutral" label={`${model.devices.filter((device) => !device.parent).length} 块硬盘`} />
          <StatusPill tone={available ? 'info' : 'neutral'} label={`${available} 个可挂载设备`} />
          <span>系统盘、已挂载和被占用设备会自动锁定；不进行格式化。</span>
        </div>
      </Panel>
      {model.error ? <Alert tone="danger">{model.error}</Alert> : null}
      {model.supported === false ? <Alert tone="warn">{model.message}</Alert> : null}
      {model.supported && !model.canManage ? <Alert tone="warn">挂载配置需要管理员账号和服务器 root 权限；当前仅可查看设备。</Alert> : null}
      {model.result ? <Alert tone="ok">已挂载至 {model.result.mount_point}。{model.result.persistent ? '已配置按 UUID 开机自动挂载。' : '仅本次生效，重启后需重新挂载。'}{model.result.backup ? <span className="block break-all font-mono text-xs">fstab 备份：{model.result.backup}</span> : null}</Alert> : null}
      <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_340px]">
        <Panel title="检测到的设备" flush>
          <DataTable columns={columns} rows={model.devices} rowKey={(device) => device.name} loading={model.loading} ariaLabel="服务器硬盘与分区" emptyTitle={model.error ? '未能检测硬盘' : model.supported === false ? '当前系统不支持' : '没有检测到硬盘'} emptyDescription={model.error ? '检查提示后点击「重新检测」。' : '连接数据盘后重新检测；本模块仅操作 Linux 服务器。'} />
        </Panel>
        <Panel title="配置挂载" description={model.selected ? `已选择 ${model.selected.name}` : '在左侧选择可挂载的硬盘或分区'}>
          {model.selected ? (
            <>
              <div className="rounded-lg border border-separator bg-surface-secondary p-3 text-xs">
                <div className="flex justify-between gap-2"><b className="font-mono">{model.selected.name}</b><span className="font-mono">{diskSize(model.selected.size)} · {model.selected.filesystem}</span></div>
                <div className="mt-2 break-all font-mono text-muted">UUID {model.selected.uuid}</div>
              </div>
              <fieldset disabled={model.busy || model.loading} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
                <FormField label="挂载目录" help="必须为不存在或为空的独立目录，例如 /data 或 /mnt/storage。不能覆盖系统目录或已有文件。">
                  <Input value={model.mountPoint} onChange={model.setMountPoint} aria-label="挂载目录" placeholder="/data" />
                </FormField>
                <label className="flex items-start gap-2 text-sm"><input className="mt-1" type="checkbox" checked={model.persistent} onChange={(event) => model.setPersistent(event.target.checked)} />开机自动挂载（UUID + nofail）</label>
                <label className="flex items-start gap-2 text-sm"><input className="mt-1" type="checkbox" checked={model.readonly} onChange={(event) => model.setReadonly(event.target.checked)} />只读挂载</label>
              </fieldset>
              <Alert tone="info">提交前会再次核验设备身份和占用状态；持久化前备份并校验 fstab，不格式化、不覆盖文件。</Alert>
              <Button type="primary" block loading={model.busy} disabled={model.loading} onClick={() => void model.mount()}>{model.busy ? '正在配置挂载' : '确认并挂载'}</Button>
            </>
          ) : <EmptyState compact title="选择一个可挂载设备" description="已有 ext4 / xfs 文件系统可直接挂载；空盘请先准备文件系统，本模块不会清除磁盘数据。" />}
        </Panel>
      </div>
    </div>
  )
}
