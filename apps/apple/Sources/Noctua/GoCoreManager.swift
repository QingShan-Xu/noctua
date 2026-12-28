import Foundation

struct ServerSettings: Sendable {
    var address = ""
    var token = ""
    var provider = "ollama"
    var model = ""
    var endpoint = ""
    var key = ""
    var vault = ""
}

@MainActor
final class GoCoreManager {
    static let shared = GoCoreManager()
    private(set) var directory: URL?
    private var temporary = false
    #if os(macOS)
        private var process: Process?
        private var helper: URL?
        private var tasks: [UUID: Process] = [:]

        nonisolated static func binary(_ name: String) -> URL? {
            let files = FileManager.default
            let here = URL(filePath: files.currentDirectoryPath)
            let build = Bundle.main.executableURL?.deletingLastPathComponent().deletingLastPathComponent()
            var candidates = [
                Bundle.main.resourceURL, build, here.appending(path: ".build"),
                here.appending(path: "apps/apple/.build"),
            ]
            .compactMap { $0?.appending(path: name) }
            if name == "noctua-core" {
                candidates.append(URL(filePath: NSTemporaryDirectory()).appending(path: "noctua-server-live"))
                candidates.append(
                    URL(filePath: "/", directoryHint: .isDirectory).appending(path: "tmp/noctua-server-live"))
            }
            return candidates.first { url in
                guard files.isExecutableFile(atPath: url.path),
                    let attr = try? files.attributesOfItem(atPath: url.path),
                    let uid = attr[.ownerAccountID] as? NSNumber, let mode = attr[.posixPermissions] as? NSNumber
                else { return false }
                return (uid.uint32Value == getuid() || uid.uint32Value == 0) && mode.intValue & 0o022 == 0
                    && attr[.type] as? FileAttributeType == .typeRegular
            }
        }

        private func launch(_ settings: ServerSettings, capture: Bool) async throws -> NoctuaAPI {
            guard let url = Self.binary("noctua-core") else { throw ServiceError("找不到 Noctua Core，请运行构建脚本。") }
            helper = Self.binary("noctua-tools")
            let fm = FileManager.default
            let dir =
                capture
                ? fm.temporaryDirectory.appending(path: UUID().uuidString)
                : try fm.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
                    .appending(path: "Noctua")
            try fm.createDirectory(at: dir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            temporary = capture
            directory = dir
            let token = UUID().uuidString + UUID().uuidString
            let child = Process()
            child.executableURL = url
            child.arguments = ["-addr", "127.0.0.1:0", "-data-dir", dir.path]
            child.environment = [
                "NOCTUA_TOKEN": token, "NOCTUA_AI_PROVIDER": settings.provider, "NOCTUA_AI_MODEL": settings.model,
                "NOCTUA_AI_URL": settings.endpoint, "NOCTUA_AI_KEY": settings.key,
                "NOCTUA_OBSIDIAN_DIR": settings.vault,
            ]
            let output = Pipe()
            child.standardOutput = output
            child.standardInput = FileHandle.nullDevice
            try child.run()
            process = child
            // The server reports the OS-assigned port after binding, avoiding a port reservation race.
            let address = try await Task.detached {
                let handle = output.fileHandleForReading
                var pollFD = pollfd(fd: handle.fileDescriptor, events: Int16(POLLIN), revents: 0)
                guard poll(&pollFD, 1, 15000) > 0, let line = String(data: handle.availableData, encoding: .utf8),
                    line.hasPrefix("Noctua listening on http://127.0.0.1:"),
                    let port = UInt16(
                        line.trimmingCharacters(in: .whitespacesAndNewlines).split(separator: ":").last ?? "")
                else { throw ServiceError("无法启动本地书库。") }
                return "http://127.0.0.1:\(port)"
            }.value
            return try NoctuaAPI(address: address, token: token)
        }
    #endif

    var hasTools: Bool {
        #if os(macOS)
            directory != nil && helper != nil
        #else
            false
        #endif
    }

    func connect(_ settings: ServerSettings, capture: Bool = false) async throws -> NoctuaAPI {
        stop()
        do {
            let api: NoctuaAPI
            if settings.address.isEmpty {
                #if os(macOS)
                    api = try await launch(settings, capture: capture)
                #else
                    throw ServiceError("请在工作台连接 Noctua 服务器。")
                #endif
            } else {
                api = try NoctuaAPI(address: settings.address, token: settings.token)
            }
            try await api.health()
            return api
        } catch {
            stop()
            throw error
        }
    }

    func stop() {
        #if os(macOS)
            for task in Array(tasks.values) + [process].compactMap({ $0 }) where task.isRunning {
                task.terminate()
                task.waitUntilExit()
            }
            tasks.removeAll()
            process = nil
            if temporary, let directory { try? FileManager.default.removeItem(at: directory) }
            directory = nil
        #endif
    }

    @discardableResult
    func tool(_ action: String, _ fields: [String: String] = [:]) async throws -> Data {
        #if os(macOS)
            guard let helper, let directory else { throw ServiceError("此操作需要本机书库。") }
            var input = fields
            input["directory"] = directory.path
            input["action"] = action
            let data = try JSONEncoder().encode(input)
            let task = Process()
            let stdin = Pipe()
            let stdout = Pipe()
            task.executableURL = helper
            task.standardInput = stdin
            task.standardOutput = stdout
            task.environment = ["TMPDIR": FileManager.default.temporaryDirectory.path]
            try task.run()
            let id = UUID()
            tasks[id] = task
            defer { tasks[id] = nil }
            return try await Task.detached {
                try stdin.fileHandleForWriting.write(contentsOf: data)
                try stdin.fileHandleForWriting.close()
                let response = try stdout.fileHandleForReading.readToEnd()
                task.waitUntilExit()
                guard task.terminationStatus == 0 else { throw ServiceError("本机书库操作失败，请检查配置。") }
                return response ?? Data()
            }.value
        #else
            throw ServiceError("此操作需要本机书库。")
        #endif
    }
}
