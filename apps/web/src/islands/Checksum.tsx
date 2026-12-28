import { useState } from "react"
import { FileCheck2 } from "lucide-react"

export default function Checksum({ en = false }) {
  const [active, toggle] = useState(false),
    [expected, compare] = useState(""),
    [digest, show] = useState(""),
    [error, fail] = useState(false)
  const match = expected.trim().toLowerCase() === digest
  return (
    <>
      <button className="btn" aria-expanded={active} onClick={() => toggle(!active)}>
        <FileCheck2 size={16} />
        SHA-256 {en ? "verification" : "文件校验"}
      </button>
      {active && (
        <div className="checksum">
          <label>
            {en ? "Published SHA-256" : "发布方提供的 SHA-256"}
            <input
              type="text"
              autoComplete="off"
              spellCheck={false}
              maxLength={64}
              value={expected}
              placeholder={en ? "64 hexadecimal digits" : "粘贴 64 位十六进制摘要"}
              onChange={(e) => compare(e.target.value)}
            />
          </label>
          <label>
            {en ? "Local file" : "本地文件"}
            <input
              type="file"
              onChange={async (e) => {
                const input = e.currentTarget,
                  f = input.files?.[0]
                show("")
                fail(false)
                if (!f) return
                try {
                  const bytes = await crypto.subtle.digest("SHA-256", await f.arrayBuffer())
                  if (input.files?.[0] === f)
                    show(Array.from(new Uint8Array(bytes), (n) => n.toString(16).padStart(2, "0")).join(""))
                } catch {
                  fail(true)
                }
              }}
            />
          </label>
          <output aria-live="polite">
            {error && (en ? "Could not read the file." : "无法计算文件摘要。")}
            {digest && <code>{digest}</code>}
            {digest &&
              expected &&
              (match ? (en ? "Checksums match" : "校验通过") : en ? "Checksums differ" : "摘要不匹配")}
          </output>
        </div>
      )}
    </>
  )
}
