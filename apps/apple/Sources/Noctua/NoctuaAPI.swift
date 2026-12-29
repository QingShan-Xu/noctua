import Foundation
import KubaiIcons

struct ServiceError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

struct Locator: Codable, Equatable, Sendable {
    var chapterIndex: Int
    var charOffset: Int?
    var progression: Double?
    var totalProgression: Double?
    var quote: Quote?
    struct Quote: Codable, Equatable { let exact: String }
    var offset: Int { max(0, charOffset ?? 0) }
}

struct Position: Codable, Equatable {
    var locator: Locator
    var percent: Double
    var updatedAt: Int64?
}

struct Book: Decodable, Identifiable {
    let id, title: String
    var authors: [String]?
    var collections, tags: [String]?
    var coverHash, ambientColor, description: String?
    var updatedAt: Int64 = 0
    var progress: Position?
    var files: [File]?
    struct File: Decodable { let format: String }
    var author: String { authors?.joined(separator: "、") ?? "佚名" }
    var percent: Double { progress?.percent ?? 0 }
    var activity: Int64 { progress?.updatedAt ?? updatedAt }
}

struct Shelf: Codable, Identifiable { let id, name: String }
struct Chapter: Decodable, Identifiable {
    let chapterIndex: Int
    let title: String
    let wordCount: Int?
    let text: String?
    var id: Int { chapterIndex }
}
struct Annotation: Codable, Identifiable {
    var id: String = ""
    var bookId: String
    var bookTitle: String?
    var kind: String
    var locator: Locator
    var endLocator: Locator?
    var styleColor, styleMode, selectedText, noteMarkdown: String?
    var createdAt: Int64?
}

struct Hit: Decodable, Identifiable {
    let id, kind, title: String
    var subtitle, snippet, bookId: String?
    var locator: Locator?
    var symbol: String {
        switch kind {
        case "annotation": "quote.opening"
        case "passage": "text.alignleft"
        case "ai_ask": "sparkles"
        case "command": "command"
        default: "book.closed"
        }
    }
    var kubaiIcon: KubaiLineName {
        switch kind {
        case "annotation": .quote
        case "passage": .alignLeft
        case "ai_ask": .sparkles
        case "command": .command
        default: .bookOpen
        }
    }
}
struct Stats: Decodable { let totalSeconds, todaySeconds, annotationCount: Int }
struct Entry: Decodable, Identifiable { let id, name: String }
struct PreviewResult: Decodable { let after: String }
struct ModelAnswer: Decodable {
    var text: String?
    var outline: [String]?
    var characters: [CharacterCard]?
    struct CharacterCard: Decodable { let name, summary: String }
    var content: String {
        if let text { return text }
        return ((outline ?? []) + (characters ?? []).map { $0.name + "　" + $0.summary }).joined(
            separator: "\n\n")
    }
}
enum AIAction: String, CaseIterable {
    case ask, recap, gloss, characters
    var label: String {
        switch self {
        case .ask: "问书"
        case .recap: "30 秒回顾"
        case .gloss: "批注"
        case .characters: "人物与大纲"
        }
    }
}

private final class NoRedirect: NSObject, URLSessionTaskDelegate {
    func urlSession(
        _ session: URLSession, task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }
}

struct NoctuaAPI: Sendable {
    let base: URL
    private let token: String
    private static let session = URLSession(
        configuration: .ephemeral, delegate: NoRedirect(), delegateQueue: nil)

    init(address: String, token: String) throws {
        guard let url = URL(string: address), let host = url.host, !host.isEmpty,
            url.user == nil, url.password == nil, url.query == nil, url.fragment == nil,
            url.scheme == "https"
                || (url.scheme == "http" && ["localhost", "127.0.0.1", "[::1]"].contains(host))
        else { throw ServiceError("请使用 HTTPS 或本机回环地址。") }
        self.base = url
        self.token = token
    }

    static func encode(_ body: some Encodable) throws -> Data {
        let encoder = JSONEncoder()
        encoder.keyEncodingStrategy = .convertToSnakeCase
        return try encoder.encode(body)
    }

    static func decode<T: Decodable>(_ type: T.Type, _ data: Data) throws -> T {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(T.self, from: data)
    }

    func request(
        _ path: String, _ method: String = "GET", query: [String: String] = [:],
        body: Data? = nil, mime: String = "application/json"
    ) async throws -> Data {
        let url = base.appending(path: path).appending(queryItems: query.map(URLQueryItem.init))
        var request = URLRequest(url: url, timeoutInterval: path.hasSuffix("health") ? 3 : 120)
        request.httpMethod = method
        if !token.isEmpty { request.setValue("Bearer " + token, forHTTPHeaderField: "Authorization") }
        if let body {
            request.httpBody = body
            request.setValue(mime, forHTTPHeaderField: "Content-Type")
        }
        let (data, response) = try await Self.session.data(for: request)
        guard let http = response as? HTTPURLResponse else { throw ServiceError("无效的服务器响应") }
        guard (200...299).contains(http.statusCode) else {
            if path == "api/v1/plugins" || path.hasPrefix("api/v1/plugins/") {
                throw Self.pluginError(path: path, status: http.statusCode, data: data)
            }
            let message =
                switch http.statusCode {
                case 401: "请检查服务器访问令牌。"
                case 413: "文件过大。"
                case 415: "不支持此文件格式。"
                case 422: "请先阅读一段正文。"
                case 502: "模型暂不可用，请在工作台检查配置。"
                default: "无法完成请求。"
                }
            throw ServiceError("\(message) (HTTP \(http.statusCode))")
        }
        return data
    }

    func get<T: Decodable>(_ path: String, query: [String: String] = [:]) async throws -> T {
        try Self.decode(T.self, await request("api/v1/" + path, query: query))
    }

    func send<T: Decodable>(
        _ path: String, _ body: some Encodable & Sendable, method: String = "POST"
    ) async throws
        -> T
    {
        try Self.decode(T.self, await request("api/v1/" + path, method, body: Self.encode(body)))
    }

    func health() async throws {
        let response: [String: String] = try await get("health")
        guard response["status"] == "ok" else { throw ServiceError("Noctua Core 未就绪。") }
    }
    func books() async throws -> [Book] { try await get("books") }
    func toc(_ id: String) async throws -> [Chapter] {
        try await get("books/\(id)/chapters", query: ["toc": "true"])
    }
    func chapter(_ id: String, _ index: Int) async throws -> Chapter {
        try await get("books/\(id)/chapters/\(index)")
    }
    func notes() async throws -> [Annotation] { try await get("annotations") }
    func stats() async throws -> Stats { try await get("stats") }
    func save(_ position: Position, book: String) async throws -> Position {
        try await send("books/\(book)/progress", position, method: "PUT")
    }
    func record(_ book: String, since date: Date) async throws {
        let body = [
            "started_at": Int64(date.timeIntervalSince1970 * 1000),
            "ended_at": Int64(Date().timeIntervalSince1970 * 1000),
        ]
        _ = try await request("api/v1/books/\(book)/sessions", "POST", body: Self.encode(body))
    }
    func save(_ note: Annotation) async throws -> Annotation {
        if note.id.isEmpty { return try await send("annotations", note) }
        return try await send("annotations/" + note.id, note, method: "PATCH")
    }
    func search(_ query: String, book: String? = nil) async throws -> [Hit] {
        try await get("search", query: ["q": query, "book_id": book ?? ""])
    }
    func ai(
        _ action: AIAction, book: String, through: Locator, question: String = "",
        selection: String = ""
    )
        async throws -> String
    {
        struct Input: Encodable {
            let bookId: String
            let currentChapterIndex, charOffset: Int
            let question, selection: String
        }
        let response: ModelAnswer = try await send(
            "ai/" + action.rawValue,
            Input(
                bookId: book, currentChapterIndex: through.chapterIndex,
                charOffset: through.offset, question: question, selection: selection))
        return response.content
    }
    func upload(_ data: Data, name: String) async throws -> Book {
        let boundary = UUID().uuidString
        let safe = name.components(separatedBy: CharacterSet(charactersIn: "\"\\\r\n/")).joined(
            separator: "_")
        var body = Data(
            "--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"\(safe)\"\r\nContent-Type: application/octet-stream\r\n\r\n"
                .utf8)
        body.append(data)
        body.append(Data("\r\n--\(boundary)--\r\n".utf8))
        return try Self.decode(
            Book.self,
            await request(
                "api/v1/books/import", "POST", body: body, mime: "multipart/form-data; boundary=\(boundary)"
            ))
    }
    func upload(file: URL) async throws -> Book {
        let scoped = file.startAccessingSecurityScopedResource()
        defer { if scoped { file.stopAccessingSecurityScopedResource() } }
        return try await upload(
            Data(contentsOf: file, options: .mappedIfSafe), name: file.lastPathComponent)
    }
}

extension NoctuaAPI {
    static func pluginError(path: String, status: Int, data: Data) -> any Error {
        struct Failure: Decodable {
            let needsAuth: Bool?
            let pluginId, message, error: String?
        }
        let info = try? decode(Failure.self, data)
        if status == 401, info?.needsAuth == true, let id = info?.pluginId, !id.isEmpty,
            path.hasPrefix("api/v1/plugins/\(id)/")
        {
            return PluginAuthRequired(pluginId: id, message: info?.message ?? "请在插件内完成验证。")
        }
        let message: String
        switch status {
        case 401: message = "请检查服务器访问令牌。"
        case 403: message = "服务器不允许访问该路径或操作。"
        case 409: message = "该插件已安装。"
        case 422: message = info?.message ?? info?.error ?? "插件暂时无法完成请求。"
        default: message = "插件请求失败，请检查插件配置和来源。"
        }
        return ServiceError("\(message) (HTTP \(status))")
    }

    private func pluginPath(_ id: String) throws -> String {
        guard !id.isEmpty, id != ".", id != "..",
            id.utf8.allSatisfy({ (97...122).contains($0) || (48...57).contains($0) || [45, 46, 95].contains($0) })
        else { throw ServiceError("无效的插件标识。") }
        return "plugins/" + id
    }
    func plugins() async throws -> [InstalledPlugin] { try await get("plugins") }
    func pluginRegistry(source: String) async throws -> [PluginRegistryEntry] {
        try await get("plugins/registry", query: ["source": source])
    }
    func installPlugin(package: String, sha256: String = "") async throws -> InstalledPlugin {
        let remote = package.hasPrefix("https://")
        guard !package.isEmpty, !package.contains("://") || remote, !remote || sha256.count == 64
        else { throw ServiceError("请选择本地插件或带校验值的 HTTPS 包。") }
        return try await send("plugins/install", [remote ? "url" : "path": package, "sha256": sha256])
    }
    func enablePlugin(_ id: String, enabled: Bool) async throws -> InstalledPlugin {
        try await send(pluginPath(id), ["enabled": enabled], method: "PATCH")
    }
    func removePlugin(_ id: String) async throws {
        _ = try await request("api/v1/" + pluginPath(id), "DELETE")
    }
    func callPlugin(_ id: String, method: String, args: [PluginValue] = []) async throws -> PluginCallResult {
        guard !method.isEmpty, method != ".", method != "..",
            method.rangeOfCharacter(from: CharacterSet(charactersIn: "/\\%?#").union(.controlCharacters)) == nil
        else { throw ServiceError("无效的插件操作。") }
        let payload = try JSONEncoder().encode(["args": args])
        let data = try await request("api/v1/" + pluginPath(id) + "/call/" + method, "POST", body: payload)
        return try JSONDecoder().decode(PluginCallResult.self, from: data)
    }
    func searchPlugin(_ id: String, query: String, page: Int = 1) async throws -> [SourceBook] {
        try await get(pluginPath(id) + "/search", query: ["q": query, "page": String(page)])
    }
    func discoverPlugin(_ id: String, category: String, page: Int = 1) async throws -> [SourceBook] {
        try await get(pluginPath(id) + "/discover", query: ["category": category, "page": String(page)])
    }
    func pluginDetail(_ id: String, ref: String) async throws -> SourceBook {
        try await get(pluginPath(id) + "/detail", query: ["ref": ref])
    }
    func acquirePlugin(_ id: String, ref: String) async throws -> Book {
        try await send(pluginPath(id) + "/acquire", ["ref": ref])
    }
    func deliverPlugin(_ id: String, bookId: String) async throws -> PluginCallResult {
        let data = try await request(
            "api/v1/" + pluginPath(id) + "/deliver", "POST",
            body: Self.encode(["book_id": bookId]))
        return try JSONDecoder().decode(PluginCallResult.self, from: data)
    }
    func pluginUIRequest(_ plugin: InstalledPlugin) throws -> URLRequest {
        let path = try "/api/v1/" + pluginPath(plugin.id) + "/ui/"
        guard plugin.enabled, plugin.hasUi, plugin.uiUrl == path else { throw ServiceError("此插件没有可用界面。") }
        var url = base.appending(path: String(path.dropFirst()), directoryHint: .isDirectory)
        if !token.isEmpty { url = url.appending(queryItems: [URLQueryItem(name: "ui_token", value: token)]) }
        return URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData)
    }
    func isScopedDocument(_ url: URL) -> Bool {
        token.isEmpty
            || URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?
                .contains(where: { $0.name == "ui_token" && $0.value != token && $0.value?.isEmpty == false }) == true
    }
}
