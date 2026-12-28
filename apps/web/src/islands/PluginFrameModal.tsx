import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { Blocks, X } from "lucide-react"
import { pluginFrameURL, plugins, type InstalledPlugin, type PluginManifest } from "../lib/server"

export function PluginBadge({ manifest }: { manifest: PluginManifest }) {
  const { icon, name, version } = manifest
  return (
    <div className="plugin-badge">
      <span aria-hidden="true">{icon && icon.length <= 12 ? icon : <Blocks size={20} />}</span>
      <strong>{name}</strong>
      <small>v{version}</small>
    </div>
  )
}

type Props = {
  server: string
  plugin: InstalledPlugin
  close: () => void
  onAuth: (retry: boolean) => void
}

export default function PluginFrameModal({ server, plugin, close, onAuth }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const frame = useRef<HTMLIFrameElement>(null)
  const [notice, show] = useState("")
  const src = pluginFrameURL(server, plugin)
  const id = plugin.manifest.id
  useEffect(() => {
    const el = dialog.current!
    el.showModal()
    return () => el.close()
  }, [])
  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => show(""), 3000)
    return () => clearTimeout(timer)
  }, [notice])
  useLayoutEffect(() => {
    // A scripts-only sandbox has an opaque origin. Bind both the window and
    // plugin identity, never taking a route or a target server from a message.
    function receive(event: MessageEvent) {
      if (event.origin !== "null" || !frame.current || event.source !== frame.current.contentWindow) return
      const data = event.data
      if (data?.plugin_id !== id) return
      if (data.type === "noctua-plugin-call") {
        const port = event.ports[0]
        if (!port) return
        const { method, args } = data
        if (typeof method !== "string" || !plugin.methods?.includes(method) || !Array.isArray(args)) {
          port.postMessage({ error: "无效的插件调用" })
          port.close()
          return
        }
        plugins(server)
          .call(id, method, args)
          .then(
            (result) => port.postMessage({ result }),
            (error) => port.postMessage({ error: error instanceof Error ? error.message : "插件调用失败" }),
          )
          .finally(() => port.close())
        return
      }
      if (data.type !== "noctua-plugin") return
      if (data.event === "close") close()
      if (data.event === "auth-changed") onAuth(data.payload?.loggedIn !== false)
      if (data.event === "toast") {
        const text = typeof data.payload === "string" ? data.payload : data.payload?.message
        if (typeof text === "string") show(text.slice(0, 200))
      }
    }
    window.addEventListener("message", receive)
    return () => window.removeEventListener("message", receive)
  }, [server, plugin, id, close, onAuth])
  return (
    <dialog
      className="plugin-frame"
      aria-label={plugin.manifest.name}
      ref={dialog}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <header>
        <PluginBadge manifest={plugin.manifest} />
        <button className="icon" title="关闭插件界面" onClick={close}>
          <X size={19} />
        </button>
      </header>
      {src ? (
        <iframe
          title={plugin.manifest.name}
          src={src}
          ref={frame}
          sandbox="allow-scripts"
          referrerPolicy="no-referrer"
        />
      ) : (
        <p role="alert">插件界面地址无效。</p>
      )}
      {notice && (
        <div className="frame-notice" role="status">
          {notice}
        </div>
      )}
    </dialog>
  )
}
