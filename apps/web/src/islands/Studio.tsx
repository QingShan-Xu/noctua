import { useState } from "react"
import { ArrowUpRight, Check, Cloud, Database, HardDrive, Server } from "lucide-react"
import { Sheet } from "./Spaces"
import { base, defaultAI, defaultServer, type AI } from "../lib/server"
import PluginManager, { type useInstalledPlugins } from "./PluginManager"
import CatalogLinks from "./CatalogLinks"
type Props = {
  installed: ReturnType<typeof useInstalledPlugins>
  url: string
  connected: boolean
  connect: (s: string, token?: string) => Promise<boolean>
  clean: boolean
  toggle: () => void
  ai?: AI
  setAI: (ai?: AI) => void
  close: () => void
  pick: () => void
}
export default function Studio({
  installed,
  url,
  connected,
  connect,
  clean,
  toggle,
  ai,
  setAI,
  close,
  pick,
}: Props) {
  const [tab, setTab] = useState(0),
    [server, setServer] = useState(url || defaultServer)
  const [token, setToken] = useState("")
  const [model, edit] = useState(ai || defaultAI),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("")
  return (
    <Sheet title="工作台" close={close}>
      <div className="segments">
        {["书源与净化", "同步与 OPDS", "AI 模型", "插件"].map((s, i) => (
          <button
            key={s}
            onClick={() => {
              setTab(i)
              setError("")
            }}
            aria-pressed={tab === i}
          >
            {s}
          </button>
        ))}
      </div>
      <div className="studio">
        {tab === 3 && (
          <PluginManager
            key={connected ? url : ""}
            server={connected ? url : ""}
            installed={installed}
            connect={() => setTab(1)}
          />
        )}
        {tab === 0 && (
          <>
            <h3>内容来源</h3>
            <div className="device flex items-center gap-4">
              <HardDrive size={24} />
              <div>
                本地书库<p>IndexedDB · 离线可读</p>
              </div>
              <Check className="ml-auto" size={18} />
            </div>
            <button className="row w-full" onClick={pick}>
              导入 EPUB、TXT 或 Markdown
              <ArrowUpRight size={16} />
            </button>
            <h3>正文净化</h3>
            <div className="row">
              移除重复章节标题
              <button role="switch" aria-label="移除重复章节标题" aria-checked={clean} onClick={toggle}>
                <span />
              </button>
            </div>
            <p>下次导入时生效。自动整理空行，按中文章回或 Markdown 标题分章，并清除 EPUB 内嵌样式。</p>
            <button className="row w-full mt-8" onClick={() => setTab(1)}>
              <span className="flex gap-2 items-center">
                <Server size={16} />
                Noctua Server
              </span>
              {connected ? "已连接" : "设置连接"} ↗
            </button>
          </>
        )}
        {tab === 1 && (
          <>
            <h3>自托管书库</h3>
            <div className="device flex items-center gap-4">
              <Database size={23} />
              <div>
                Noctua Server<p>{connected ? "已连接 · 已缓存远程书籍" : "离线模式 · 使用本地书库"}</p>
              </div>
            </div>
            <form
              onSubmit={async (e) => {
                e.preventDefault()
                setBusy(true)
                setError("")
                try {
                  if (!(await connect(base(server), token.trim())))
                    setError("连接失败，已保留离线书库。请检查地址、令牌和跨域设置。")
                } catch {
                  setError("请输入 HTTPS 地址或本机回环地址。")
                } finally {
                  setBusy(false)
                }
              }}
            >
              <label>
                服务器地址
                <input
                  className="line-input"
                  type="url"
                  required
                  value={server}
                  onChange={(e) => {
                    setServer(e.target.value)
                    setToken("")
                  }}
                />
              </label>
              <label>
                访问令牌（可选）
                <input
                  className="line-input"
                  type="password"
                  autoComplete="off"
                  value={token}
                  placeholder="仅用于本次会话"
                  onChange={(e) => setToken(e.target.value)}
                />
              </label>
              <button className="btn primary w-full" disabled={busy}>
                {busy ? "正在连接…" : connected ? "刷新书库" : "连接服务器"}
              </button>
              {url && (
                <button
                  className="btn w-full mt-2"
                  type="button"
                  onClick={() => {
                    connect("")
                    setToken("")
                    setError("")
                  }}
                >
                  断开连接
                </button>
              )}
            </form>
            {error && <p role="status">{error}</p>}
            <h3>OPDS 目录</h3>
            <CatalogLinks server={server} />
            <div className="row">
              <Cloud size={16} />
              <span>WebDAV · S3 · iCloud 由客户端配置</span>
            </div>
          </>
        )}
        {tab === 2 && (
          <>
            <h3>自带模型 · BYOK</h3>
            <p>
              仅在主动提问、释义或回顾时，将问题、选文及有关的已读片段发送给所选服务。密钥仅在本页内存中使用。
            </p>
            <form
              onSubmit={(e) => {
                e.preventDefault()
                try {
                  setAI({ ...model, url: base(model.url) })
                  setError("本次会话已启用 " + model.provider)
                } catch {
                  setError("请检查模型地址。")
                }
              }}
            >
              <label className="row">
                服务
                <select
                  value={model.provider}
                  onChange={(e) =>
                    edit(
                      e.target.value === "Ollama"
                        ? defaultAI
                        : { provider: "OpenAI", model: "gpt-4o-mini", key: "", url: "" },
                    )
                  }
                >
                  <option>Ollama</option>
                  <option>OpenAI</option>
                </select>
              </label>
              <label>
                API 基础地址
                <input
                  className="line-input"
                  type="url"
                  placeholder="https://ai.example/v1"
                  required
                  value={model.url}
                  onChange={(e) => edit({ ...model, url: e.target.value })}
                />
              </label>
              <label>
                模型
                <input
                  className="line-input"
                  required
                  value={model.model}
                  onChange={(e) => edit({ ...model, model: e.target.value })}
                />
              </label>
              <label>
                API Key
                <input
                  className="line-input"
                  type="password"
                  autoComplete="off"
                  required={model.provider === "OpenAI"}
                  value={model.key}
                  onChange={(e) => edit({ ...model, key: e.target.value })}
                />
              </label>
              <button className="btn primary w-full">本次会话启用</button>
              {ai && (
                <button
                  className="btn w-full mt-2"
                  type="button"
                  onClick={() => {
                    edit(defaultAI)
                    setAI()
                    setError("已停用")
                  }}
                >
                  停用并清除密钥
                </button>
              )}
            </form>
            <p role="status">{error}</p>
          </>
        )}
      </div>
    </Sheet>
  )
}
