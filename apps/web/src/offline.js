// The build prepends a versioned manifest of the reader and local assets.
self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(version)
      .then((cache) => cache.addAll(files))
      .then(() => self.skipWaiting()),
  )
})
self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key.startsWith("noctua-app-") && key !== version)
            .map((key) => caches.delete(key)),
        ),
      )
      .then(() => self.clients.claim()),
  )
})
self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url)
  if (event.request.method !== "GET" || url.origin !== self.location.origin) return
  const path = url.pathname === "/app" ? "/app/" : url.pathname
  if (!files.includes(path)) return
  event.respondWith(
    caches.open(version).then(async (cache) => (await cache.match(path)) || fetch(event.request)),
  )
})
