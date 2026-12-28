import SwiftAppKit

extension Client {
    /// life's generated client, sending each request as the setup says.
    public init(_ setup: ClientSetup) {
        self.init(
            serverURL: setup.serverURL, configuration: setup.configuration, transport: setup.transport,
            middlewares: setup.middlewares)
    }
}
