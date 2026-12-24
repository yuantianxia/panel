import { useSecurityModel } from './useSecurityModel'
import { ScanHeaderBar } from './components/ScanHeaderBar'
import { ReportBanner } from './components/ReportBanner'
import { FindingsPanel } from './components/FindingsPanel'
import { HistoryPanel } from './components/HistoryPanel'
import { SettingsPanel } from './components/SettingsPanel'
import { FindingDetailDrawer } from './components/FindingDetailDrawer'
import { FixJobDialog } from './components/FixJobDialog'

export default function SecurityPage() {
  const model = useSecurityModel()

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <ScanHeaderBar model={model} />

      {model.subTab === 'findings' ? (
        <>
          <ReportBanner model={model} />
          <FindingsPanel model={model} />
        </>
      ) : model.subTab === 'history' ? (
        <HistoryPanel model={model} />
      ) : (
        <SettingsPanel model={model} />
      )}

      <FindingDetailDrawer model={model} />
      <FixJobDialog model={model} />
    </div>
  )
}
