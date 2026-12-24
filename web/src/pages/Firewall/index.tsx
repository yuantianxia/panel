import { useFirewallModel } from './useFirewallModel'
import { FirewallOverview } from './components/FirewallOverview'
import { LocalRulesPanel } from './components/LocalRulesPanel'
import { CloudSGPanel } from './components/CloudSGPanel'
import { FirewallDialogs } from './components/FirewallDialogs'

export default function FirewallPage() {
  const model = useFirewallModel()
  const cloudFirst = model.fw.tool === 'none' && Boolean(model.cloudSG?.supported)

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <FirewallOverview model={model} />

      {cloudFirst ? (
        <CloudSGPanel model={model} />
      ) : (
        <>
          <LocalRulesPanel model={model} />
          <CloudSGPanel model={model} />
        </>
      )}

      <FirewallDialogs model={model} />
    </div>
  )
}
