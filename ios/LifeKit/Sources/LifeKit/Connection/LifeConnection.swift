import AppLogin
import Foundation
import LifeAPI
import OpenAPIRuntime
import OpenAPIURLSession

/// The app's sign-in to life's API, and the generated client that sends each request with its token.
public struct LifeConnection: Sendable {
    /// The product name the sign-in derives its client id from, so the app signs in as `life-cli-iphone`.
    public static let product = "life"

    public let login: Login
    public let api: any APIProtocol

    /// - Parameters:
    ///   - api: The API's address, which the app's Info.plist carries from the `LIFE_API_URL` build setting.
    ///   - store: Where the tokens persist: the Keychain in the app, a file in a test.
    ///   - refreshLock: The lock an extension would share. The app alone uses the store, so nil serves until one is added.
    public init(api: URL, store: any TokenStore, refreshLock: RefreshLock?) {
        let login = Login(deployment: Deployment(api: api, product: Self.product), store: store, refreshLock: refreshLock)
        self.login = login
        self.api = Self.client(api: api, transport: URLSessionTransport(), signedInBy: BearerMiddleware(login: login))
    }

    /// The generated client as the app sends with it: life's dates, and every refusal read for its reason.
    static func client(api: URL, transport: any ClientTransport, signedInBy bearer: (any ClientMiddleware)?) -> Client {
        Client(
            serverURL: api,
            configuration: Configuration(dateTranscoder: LifeDateTranscoder()),
            transport: transport,
            middlewares: [RefusalMiddleware()] + (bearer.map { [$0] } ?? [])
        )
    }
}

#if canImport(Security)
    extension LifeConnection {
        /// The phone app's connection: its tokens in the app's own Keychain group, and its refresh lock in Application
        /// Support, where an extension's lock moves once the app shares an App Group.
        public static func onThisPhone(api: URL) -> LifeConnection {
            let lockDirectory = URL.applicationSupportDirectory.appending(path: "sign-in", directoryHint: .isDirectory)
            // RefreshLock refreshes unlocked where its directory is missing.
            try? FileManager.default.createDirectory(at: lockDirectory, withIntermediateDirectories: true)
            return LifeConnection(
                api: api, store: KeychainTokenStore(accessGroup: nil), refreshLock: RefreshLock(directory: lockDirectory))
        }
    }
#endif
