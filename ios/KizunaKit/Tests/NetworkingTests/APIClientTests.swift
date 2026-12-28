import Core
@testable import Networking
import XCTest

final class MemoryStore: TokenStore, @unchecked Sendable {
    private let lock = NSLock()
    private var tokens: Tokens?
    init(_ t: Tokens?) { tokens = t }
    func read() -> Tokens? { lock.withLock { tokens } }
    func write(_ t: Tokens?) { lock.withLock { tokens = t } }
}

/// Intercepte les requêtes de URLSession. `handler` renvoie nil pour simuler une coupure.
final class Stub: URLProtocol {
    static let lock = NSLock()
    static var handler: ((URLRequest) -> (Int, String)?)?
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        guard let (status, body) = Self.lock.withLock({ Self.handler?(request) }) else {
            client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost)); return
        }
        client?.urlProtocol(self, didReceive: HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: nil)!, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
    override func stopLoading() {}
}

extension URLRequest {
    var bodyText: String {
        guard let s = httpBodyStream else { return "" }
        s.open(); defer { s.close() }
        var out = Data(), buffer = [UInt8](repeating: 0, count: 4096)
        while case let n = s.read(&buffer, maxLength: buffer.count), n > 0 { out.append(contentsOf: buffer[0..<n]) }
        return String(decoding: out, as: UTF8.self)
    }
}

final class APIClientTests: XCTestCase {
    private func client(_ store: TokenStore) -> APIClient {
        let c = URLSessionConfiguration.ephemeral
        c.protocolClasses = [Stub.self]
        return APIClient(base: URL(string: "http://x.test")!, store: store, session: URLSession(configuration: c))
    }

    func testSimultaneousCallsRefreshOnce() async throws {
        var refreshes = 0
        Stub.handler = { r in
            if r.url!.path.hasSuffix("/auth/refresh") { refreshes += 1; return (200, #"{"access_token":"new","refresh_token":"r2","expires_in":900}"#) }
            return r.value(forHTTPHeaderField: "Authorization") == "Bearer new" ? (200, #"{"status":"idle","duel_id":null,"waited_ms":0}"#) : (401, #"{"error":{"code":"unauthorized","message":""}}"#)
        }
        let store = MemoryStore(Tokens(accessToken: "old", refreshToken: "r1")), api = client(store)
        try await withThrowingTaskGroup(of: Void.self) { g in
            for _ in 0..<10 { g.addTask { _ = try await api.queue() } }
            try await g.waitForAll()
        }
        XCTAssertEqual(refreshes, 1)
        XCTAssertEqual(store.read()?.refreshToken, "r2")
    }

    func testOutageKeepsSessionButRefusalEndsIt() async {
        var refusal = 503
        Stub.handler = { r in r.url!.path.hasSuffix("/auth/refresh") ? (refusal, refusal == 401 ? #"{"error":{"code":"invalid_refresh_token"}}"# : "") : (401, #"{"error":{"code":"unauthorized"}}"#) }
        let store = MemoryStore(Tokens(accessToken: "old", refreshToken: "r1")), api = client(store)
        do { _ = try await api.queue(); XCTFail() } catch { XCTAssertTrue(error is NetworkError) }
        XCTAssertNotNil(store.read())
        refusal = 401
        do { _ = try await api.queue(); XCTFail() } catch { XCTAssertEqual((error as? APIError)?.code, "invalid_refresh_token") }
        XCTAssertNil(store.read())
    }

    func testAnswerIsRetriedButCreationIsNot() async {
        var calls = 0
        Stub.handler = { _ in calls += 1; return nil }
        let api = client(MemoryStore(Tokens(accessToken: "a", refreshToken: "r")))
        do { _ = try await api.answer(session: "s", index: 0, answer: nil); XCTFail() } catch { XCTAssertTrue(error is NetworkError) }
        XCTAssertEqual(calls, 4)
        calls = 0
        do { _ = try await api.invite(friend: nil); XCTFail() } catch { XCTAssertTrue(error is NetworkError) }
        XCTAssertEqual(calls, 1)
    }

    func testSkippingSendsAnExplicitNull() async {
        var body = ""
        Stub.handler = { r in body = r.bodyText; return (409, #"{"error":{"code":"already_answered"}}"#) }
        _ = try? await client(MemoryStore(Tokens(accessToken: "a", refreshToken: "r"))).answer(session: "s", index: 3, answer: nil)
        XCTAssertTrue(body.contains(#""answer":null"#), body)
        XCTAssertTrue(body.contains(#""index":3"#), body)
    }

    func testUnknownHomeSectionIsIgnored() throws {
        let json = #"{"progress":{"level":1,"xp":0,"xp_into_level":0,"xp_for_next":100,"streak":{"current":0,"longest":0,"played_today":false}},"sections":[{"type":"futur","data":{"x":1}},{"type":"duel","data":{"rating":1000,"games":0,"wins":0,"division":"Bronze"}}]}"#
        let home = try APIClient.decoder.decode(HomeContent.self, from: Data(json.utf8))
        guard case .unknown = home.sections[0], case .duel(let d) = home.sections[1] else { return XCTFail() }
        XCTAssertEqual(d.rating, 1000)
    }
}
