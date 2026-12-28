import { useEffect, useState } from "react"
import { ArrowUpRight, Check, ChevronRight, CloudOff, RefreshCw, Store, Trash2 } from "lucide-react"
import { plugins, type InstalledPlugin, type RegistryEntry } from "../lib/server"
import PluginFrameModal, { PluginBadge } from "./PluginFrameModal"

export function useInstalledPlugins(server: string) {
  const [state, set] = useState<{ server: string; items: InstalledPlugin[]; error?: string }>()
  const [revision, request] = useState(0)
  useEffect(() => {
    let active = true
    if (!server) set(undefined)
    else
      plugins(server)
        .list()
        .then(
          (items) => {
            if (active) set({ server, items })
          },
          () => {
            if (active) set({ server, items: [], error: "无法读取插件列表，请检查服务器连接。" })
          },
        )
    return () => {
      active = false
    }
  }, [server, revision])
  return {
    items: state?.server === server ? state.items : [],
    error: state?.server === server ? state.error : undefined,
    loading: !!server && state?.server !== server,
    refresh: () => request((v) => v + 1),
  }
}

const labels: Record<string, string> = {
  content_source: "内容书源",
  metadata_provider: "元数据",
  purify_transform: "正文净化",
  export_knowledge: "导出",
  assist: "阅读辅助",
  deliver_book: "图书投递",
}
type Props = {
  server: string
  installed: ReturnType<typeof useInstalledPlugins>
  connect: () => void
}
export default function PluginManager({ server, installed, connect }: Props) {
  const [source, setSource] = useState("registry.json")
  const [entries, setEntries] = useState<RegistryEntry[]>()
  const [address, setAddress] = useState("")
  const [digest, setDigest] = useState("")
  const [busy, setBusy] = useState("")
  const [error, setError] = useState("")
  const [frame, open] = useState<InstalledPlugin>()
  const [confirm, ask] = useState("")
  const client = plugins(server)
  async function run(label: string, task: () => Promise<unknown>) {
    setError("")
    setBusy(label)
    try {
      await task()
      if (label !== "registry") installed.refresh()
    } catch (e) {
      setError(e instanceof Error ? e.message : "操作失败，请检查插件来源")
    } finally {
      setBusy("")
    }
  }
  if (!server)
    return (
      <div className="plugin-manager">
        <div className="plugin-panel plugin-empty">
          <CloudOff size={27} />
          <h3>离线书库</h3>
          <p>插件由 Noctua Server 运行。连接后即可浏览插件市场、管理插件和添加书源。</p>
          <button className="plugin-action primary" onClick={connect}>
            设置服务器 <ArrowUpRight size={15} />
          </button>
        </div>
      </div>
    )
  return (
    <div className="plugin-manager">
      <div className="plugin-heading">
        <h3>插件市场</h3>
        <Store size={18} />
      </div>
      <section className="plugin-panel" aria-label="插件市场">
        <form
          className="plugin-input"
          onSubmit={(e) => {
            e.preventDefault()
            run("registry", async () => setEntries(await client.registry(source.trim())))
          }}
        >
          <input
            aria-label="市场索引"
            placeholder="索引 HTTPS 地址或服务器路径"
            value={source}
            onChange={(e) => {
              setSource(e.target.value)
              setEntries(undefined)
            }}
            required
            disabled={!!busy}
          />
          <button className="plugin-action primary" disabled={!!busy || !source.trim()}>
            {busy === "registry" ? "加载中…" : "加载市场"}
          </button>
        </form>
        {entries?.map((entry) => {
          const exists = installed.items.some((item) => item.manifest.id === entry.id)
          return (
            <article key={entry.id}>
              <div className="plugin-line">
                <PluginBadge manifest={entry} />
                {exists ? (
                  <span className="installed-mark">
                    <Check size={15} />
                    已安装
                  </span>
                ) : (
                  <button
                    className="plugin-action"
                    disabled={!!busy}
                    onClick={() =>
                      run("install:" + entry.id, () => client.install(entry.package_url, entry.sha256))
                    }
                  >
                    {busy === "install:" + entry.id ? "安装中…" : "安装"}
                  </button>
                )}
              </div>
              <p>{entry.description}</p>
              <small>{[entry.author, entry.has_ui ? "独立界面" : null].filter(Boolean).join(" · ")}</small>
            </article>
          )
        })}
        {entries?.length === 0 && <p>此索引暂无插件。</p>}
        <details className="plugin-direct">
          <summary>
            从地址或路径安装
            <ChevronRight size={16} />
          </summary>
          <form
            onSubmit={(e) => {
              e.preventDefault()
              run("direct", async () => {
                await client.install(address.trim(), digest.trim())
                setAddress("")
                setDigest("")
              })
            }}
          >
            <input
              aria-label="插件包地址"
              placeholder="插件包 HTTPS 地址或服务器路径"
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              required
            />
            <input
              aria-label="SHA-256"
              placeholder="SHA-256（远程包必填）"
              pattern="[A-Fa-f0-9]{64}"
              required={address.trim().startsWith("https://")}
              value={digest}
              onChange={(e) => setDigest(e.target.value)}
            />
            <button className="plugin-action primary" disabled={!!busy || !address.trim()}>
              直接安装
            </button>
          </form>
        </details>
      </section>
      <p className="plugin-hint">
        本地路径相对于服务器的 <code>-import-dir</code> 目录。仅安装可信来源的插件。
      </p>
      {error && <p role="alert">{error}</p>}
      <div className="plugin-heading">
        <h3>
          已安装 <small>{installed.items.length}</small>
        </h3>
        <button title="刷新插件列表" onClick={installed.refresh} disabled={!!busy}>
          <RefreshCw size={16} />
        </button>
      </div>
      {installed.items.length === 0 && (
        <div className="plugin-panel">
          <p>{installed.loading ? "正在读取插件…" : installed.error || "还没有安装插件。"}</p>
        </div>
      )}
      {installed.items.map((item) => {
        const { manifest, enabled, has_ui } = item
        const { id } = manifest
        return (
          <article key={id} className="plugin-panel">
            <div className="plugin-line">
              <PluginBadge manifest={manifest} />
              <button
                role="switch"
                aria-label={"启用 " + manifest.name}
                aria-checked={enabled}
                disabled={!!busy}
                onClick={() => run("change", () => client.enable(id, !enabled))}
              >
                <span />
              </button>
            </div>
            <p>
              {[...(manifest.capabilities ?? []).map((c) => labels[c] ?? c), has_ui ? "独立界面" : null]
                .filter(Boolean)
                .join(" · ")}
            </p>
            {confirm === id ? (
              <div className="plugin-line">
                <span>卸载并清除插件数据？</span>
                <button onClick={() => ask("")}>取消</button>
                <button
                  className="remove"
                  disabled={!!busy}
                  onClick={() =>
                    run("change", async () => {
                      await client.uninstall(id)
                      ask("")
                    })
                  }
                >
                  确认卸载
                </button>
              </div>
            ) : (
              <div className="plugin-line">
                {has_ui && (
                  <button
                    className="plugin-action"
                    disabled={!enabled || !!busy}
                    onClick={() => open(item)}
                  >
                    打开界面
                    <ArrowUpRight size={15} />
                  </button>
                )}
                <button className="remove" disabled={!!busy} onClick={() => ask(id)}>
                  <Trash2 size={15} />
                  卸载
                </button>
              </div>
            )}
          </article>
        )
      })}
      {frame && (
        <PluginFrameModal
          server={server}
          plugin={frame}
          close={() => open(undefined)}
          onAuth={() => {
            open(undefined)
            installed.refresh()
          }}
        />
      )}
    </div>
  )
}
