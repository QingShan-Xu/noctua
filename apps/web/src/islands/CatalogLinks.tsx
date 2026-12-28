import { useEffect, useRef, useState } from "react"
import { Check, Copy } from "lucide-react"
import { opdsCatalogs } from "../lib/server"
import "../styles/catalog.css"

type Catalog = ReturnType<typeof opdsCatalogs>[number]

function CatalogRow({ version, format, href, en }: Catalog & { en: boolean }) {
  const link = useRef<HTMLAnchorElement>(null)
  const [status, setStatus] = useState("")
  const copied = en ? "Copied" : "已复制"
  const label = en ? `Copy OPDS ${version} URL` : `复制 OPDS ${version} 地址`
  useEffect(() => {
    if (!status) return
    const timer = setTimeout(() => setStatus(""), 2200)
    return () => clearTimeout(timer)
  }, [status])
  async function copy() {
    try {
      await navigator.clipboard.writeText(href)
      setStatus(copied)
    } catch {
      if (link.current) window.getSelection()?.selectAllChildren(link.current)
      setStatus(en ? "Copy manually" : "请手动复制")
    }
  }
  return (
    <div className="catalog-row">
      <div>
        <div className="catalog-version">
          OPDS {version} · {format} <span role="status">{status}</span>
        </div>
        <a ref={link} href={href} target="_blank" rel="noreferrer">
          {href}
        </a>
      </div>
      <button type="button" className="icon" aria-label={label} title={label} onClick={copy}>
        {status === copied ? <Check size={17} /> : <Copy size={16} />}
      </button>
    </div>
  )
}

export default function CatalogLinks({ server, en = false }: { server?: string; en?: boolean }) {
  const catalogs = opdsCatalogs(server)
  if (!catalogs.length) return <p>{en ? "Enter a valid server URL." : "请输入有效的服务器地址。"}</p>
  return catalogs.map((catalog) => <CatalogRow key={catalog.href} {...catalog} en={en} />)
}
