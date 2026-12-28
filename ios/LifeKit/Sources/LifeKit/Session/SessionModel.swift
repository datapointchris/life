import AppLogin
import Foundation
import Observation

/// Whether the app is signed in, the device code while a sign-in waits for approval, and what Settings shows.
@MainActor
@Observable
public final class SessionModel {
    public enum State: Sendable, Equatable {
        case checking
        case signedOut(reason: String?)
        case waitingForApproval(DevicePrompt)
        case signedIn(issuer: URL)
    }

    public private(set) var state: State = .checking

    @ObservationIgnored private let login: Login
    @ObservationIgnored private let lastReads: LastReads
    @ObservationIgnored private var signingIn: Task<Void, Never>?

    public init(login: Login, lastReads: LastReads) {
        self.login = login
        self.lastReads = lastReads
    }

    public var api: URL { login.deployment.api }
    public var clientID: String { login.deployment.clientID }

    public var issuer: URL? {
        if case .signedIn(let issuer) = state { issuer } else { nil }
    }

    /// Reads the store and sends nothing, so an app signed in months ago opens with no request.
    public func check() async {
        do {
            state = Self.text(try await login.state())
        } catch {
            state = .signedOut(reason: FailureText.of(error))
        }
    }

    /// Starts the device grant. `open` gets the approval page, and the code shows until the person approves.
    public func signIn(open: @escaping @MainActor @Sendable (URL) -> Void) {
        signingIn?.cancel()
        signingIn = Task { [login] in
            do {
                let signedIn = try await login.signIn { prompt in
                    await self.show(prompt, open: open)
                }
                self.state = Self.text(signedIn)
            } catch AppLoginError.deviceCodeDenied {
                self.state = .signedOut(reason: "The approval was refused. Ask for a new code to try again.")
            } catch AppLoginError.deviceCodeExpired {
                self.state = .signedOut(reason: "The code ran out before it was approved. Ask for a new code.")
            } catch is CancellationError {
                return
            } catch {
                self.state = .signedOut(reason: FailureText.of(error))
            }
        }
    }

    public func signOut() async {
        signingIn?.cancel()
        do {
            try await login.signOut()
            lastReads.clear()
            state = .signedOut(reason: nil)
        } catch {
            state = .signedOut(reason: FailureText.of(error))
        }
    }

    /// A request found the sign-in ended, so the sign-in shows again.
    public func signInEnded() {
        if case .signedIn = state {
            state = .signedOut(reason: "The sign-in ended. Sign in again to carry on.")
        }
    }

    private func show(_ prompt: DevicePrompt, open: @MainActor @Sendable (URL) -> Void) {
        state = .waitingForApproval(prompt)
        open(prompt.browserURL)
    }

    private static func text(_ state: SignInState) -> State {
        switch state {
        case .signedOut: .signedOut(reason: nil)
        case .signedIn(let issuer): .signedIn(issuer: issuer)
        }
    }
}
