import Foundation

struct PluginManifest: Decodable, Identifiable, Sendable {
    let id, name, version, description: String
    let icon, author, ui, entrypoint, license, sha256: String?
    let capabilities: [String]
    let permissions: [String]?
}

struct InstalledPlugin: Decodable, Identifiable, Sendable {
    let manifest: PluginManifest
    let enabled, hasUi: Bool
    let uiUrl: String?
    let methods: [String]?
    let installedAt: Int64
    var id: String { manifest.id }
    var isSource: Bool { enabled && manifest.capabilities.contains("content_source") }
    func supports(_ method: String) -> Bool { methods?.contains(method) == true }
}

struct PluginRegistryEntry: Decodable, Identifiable, Sendable {
    let id, name, version, description: String
    let author, icon: String?
    let capabilities: [String]
    let packageUrl, sha256: String
    let hasUi: Bool
}

struct SourceBook: Decodable, Identifiable, Sendable {
    let sourceId, bookUrl, title: String
    let sourceName, tocUrl, coverUrl, description, format, latestChapter, wordCount, downloadUrl: String?
    let authors, tags: [String]?
    var id: String { bookUrl }
    var author: String { (authors ?? []).joined(separator: "、") }
    var metadata: String {
        ([format?.uppercased()].compactMap { $0 } + (tags ?? [])).filter { !$0.isEmpty }.joined(separator: "  ·  ")
    }
}

struct PluginAuthRequired: LocalizedError, Sendable {
    let pluginId, message: String
    var errorDescription: String? { message }
}

// RPC arguments and results belong to the extension. Never convert their object keys.
enum PluginValue: Codable, Equatable, Sendable {
    case null
    case bool(Bool)
    case number(Double)
    case string(String)
    case array([Self])
    case object([String: Self])
    init(from decoder: Decoder) throws {
        let value = try decoder.singleValueContainer()
        if value.decodeNil() {
            self = .null
        } else if let flag = try? value.decode(Bool.self) {
            self = .bool(flag)
        } else if let n = try? value.decode(Double.self) {
            self = .number(n)
        } else if let s = try? value.decode(String.self) {
            self = .string(s)
        } else if let list = try? value.decode([Self].self) {
            self = .array(list)
        } else {
            self = .object(try value.decode([String: Self].self))
        }
    }
    func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        switch self {
        case .null: try c.encodeNil()
        case .bool(let b): try c.encode(b)
        case .number(let n): try c.encode(n)
        case .string(let s): try c.encode(s)
        case .array(let a): try c.encode(a)
        case .object(let obj): try c.encode(obj)
        }
    }
}

struct PluginCallResult: Decodable, Sendable {
    let result: PluginValue
    let needsAuth: Bool
    let message: String
    enum CodingKeys: String, CodingKey {
        case result, message
        case needsAuth = "needs_auth"
    }
}
