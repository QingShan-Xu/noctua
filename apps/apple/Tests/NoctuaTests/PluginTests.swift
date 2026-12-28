import CryptoKit
import Foundation
import Testing

@testable import Noctua

@Test func pluginErrorBoundaries() throws {
    let path = "api/v1/plugins/demo/search"
    let data = Data(#"{"needs_auth":true,"plugin_id":"demo","message":"Connect"}"#.utf8)
    let error = NoctuaAPI.pluginError(path: path, status: 401, data: data)
    #expect((error as? PluginAuthRequired)?.pluginId == "demo")
    #expect(NoctuaAPI.pluginError(path: path, status: 401, data: Data()) is ServiceError)
    #expect(NoctuaAPI.pluginError(path: path, status: 422, data: data) is ServiceError)
    #expect(NoctuaAPI.pluginError(path: "api/v1/plugins/other/search", status: 401, data: data) is ServiceError)
    let value = try JSONDecoder().decode(
        PluginCallResult.self,
        from: Data(#"{"result":{"raw_key":true,"nestedList":[null,2]},"message":"","needs_auth":false}"#.utf8))
    #expect(value.result == .object(["raw_key": .bool(true), "nestedList": .array([.null, .number(2)])]))
}

#if os(macOS)
    @Test(.enabled(if: GoCoreManager.binary("noctua-core") != nil))
    @MainActor func embeddedPlugin() async throws {
        let core = GoCoreManager()
        let api = try await core.connect(ServerSettings(), capture: true)
        defer { core.stop() }
        let dir = try #require(core.directory).appending(path: "sample")
        try FileManager.default.createDirectory(at: dir.appending(path: "ui"), withIntermediateDirectories: true)
        let code = """
            import { writeFile } from 'node:fs/promises';
            export function echo(value){return value}
            export function search(q,page){return q==='locked'?{needsAuth:true,message:'Connect'}:[{title:q,book_url:'ref'+page}]}
            export function discover(q,page){return search(q,page)}
            export function getDetail(ref){return {book_url:ref,title:'Fixture',description:'Demo'}}
            export async function download(ref,path){await writeFile(path,'A chapter of sample text.');return {path,format:'txt'}}
            export function deliver(path,meta){return meta.book_id}
            """
        let hash = SHA256.hash(data: Data(code.utf8)).map { String(format: "%02x", $0) }.joined()
        let manifest = """
            {"id":"demo","name":"Demo","version":"1.0.0","description":"Fixture","entrypoint":"index.js","ui":"ui/index.html","capabilities":["content_source","deliver_book"],"permissions":["storage:sandbox","ui:webview"],"sha256":"\(hash)"}
            """
        for (path, text) in [
            "plugin.json": manifest, "index.js": code, "ui/index.html": "<html><head></head><body>Test</body></html>",
        ] {
            try Data(text.utf8).write(to: dir.appending(path: path))
        }
        let plugin = try await api.installPlugin(package: dir.path)
        #expect(plugin.enabled && plugin.hasUi && plugin.isSource)
        #expect(try await api.plugins().count == 1)
        let ui = try api.pluginUIRequest(plugin)
        #expect(ui.url?.path.hasSuffix("/ui") == true)
        #expect(try await api.enablePlugin(plugin.id, enabled: false).isSource == false)
        _ = try await api.enablePlugin(plugin.id, enabled: true)
        let arg = PluginValue.object(["user_setting": .bool(true), "keyName": .number(3)])
        #expect(try await api.callPlugin(plugin.id, method: "echo", args: [arg]).result == arg)
        await #expect(throws: ServiceError.self) { try await api.callPlugin(plugin.id, method: "../other") }
        await #expect(throws: PluginAuthRequired.self) { try await api.searchPlugin(plugin.id, query: "locked") }
        #expect(try await api.callPlugin(plugin.id, method: "search", args: [.string("locked")]).needsAuth)
        #expect(try await api.discoverPlugin(plugin.id, category: "all", page: 2).first?.id == "ref2")
        let hits = try await api.searchPlugin(plugin.id, query: "Fixture")
        let book = try #require(hits.first)
        #expect(try await api.pluginDetail(plugin.id, ref: book.id).description == "Demo")
        let local = try await api.acquirePlugin(plugin.id, ref: book.id)
        #expect(try await api.deliverPlugin(plugin.id, bookId: local.id).result == .string(local.id))
        try await api.removePlugin(plugin.id)
        #expect(try await api.plugins().isEmpty)
    }

    private let env = ProcessInfo.processInfo.environment
    @Test(
        .enabled(
            if: env["NOCTUA_TEST_REGISTRY"] != nil, "Supply an external fixture registry and an isolated test server."))
    @MainActor func externalPluginPipeline() async throws {
        let registry = try #require(env["NOCTUA_TEST_REGISTRY"])
        let action = try #require(env["NOCTUA_TEST_METHOD"])
        let args = try JSONDecoder().decode([PluginValue].self, from: Data((env["NOCTUA_TEST_ARGS"] ?? "[]").utf8))
        let query = env["NOCTUA_TEST_QUERY"] ?? "Fixture"
        let core = GoCoreManager()
        let embedded = try await core.connect(ServerSettings(), capture: true)
        defer { core.stop() }
        let api = try NoctuaAPI(
            address: try #require(env["NOCTUA_TEST_SERVER"]), token: try #require(env["NOCTUA_TEST_TOKEN"]))
        try #require(api.base.host == "127.0.0.1")
        for server in [embedded, api] {
            try #require(try await server.plugins().isEmpty)
            let entries = try await server.pluginRegistry(source: registry)
            let entry = try #require(entries.first(where: { $0.capabilities.contains("content_source") && $0.hasUi }))
            let plugin = try await server.installPlugin(package: entry.packageUrl, sha256: entry.sha256)
            try #require(plugin.supports(action))
            do {
                _ = try await server.searchPlugin(plugin.id, query: query)
                Issue.record("Expected plugin authentication")
            } catch let auth as PluginAuthRequired {
                try #require(auth.pluginId == plugin.id)
            }
            if server.base == embedded.base { continue }
            let rpc = try await api.callPlugin(plugin.id, method: action, args: args)
            try #require(!rpc.needsAuth)
            let results = try await api.searchPlugin(plugin.id, query: query)
            let hit = try #require(results.first)
            let detail = try await api.pluginDetail(plugin.id, ref: hit.id)
            #expect(detail.title == hit.title)
            if plugin.supports("discover") {
                #expect(try await !api.discoverPlugin(plugin.id, category: "").isEmpty)
            }
            let local = try await api.acquirePlugin(plugin.id, ref: hit.id)
            #expect(local.files?.contains { $0.format.uppercased() == "EPUB" } == true)
            #expect(try await api.books().contains { $0.id == local.id })
            let toc = try await api.toc(local.id)
            try #require(!toc.isEmpty)
            let chapter = try await api.chapter(local.id, 0)
            try #require(chapter.text?.isEmpty == false)
            if let phrase = env["NOCTUA_TEST_PHRASE"] {
                #expect(try await api.search(phrase, book: local.id).contains { $0.kind == "passage" })
            }
        }
    }
#endif
