import AppLogin
import Foundation
import HTTPTypes
import LifeAPI
import OpenAPIRuntime

/// An answer from life's API other than the one the screen asked for, with the reason the API gave.
public struct APIRefusal: Error, Sendable, Equatable {
    public let status: Int
    /// The API's `message`, which says why it refused, or the status alone where it sent none.
    public let message: String

    public init(status: Int, message: String) {
        self.status = status
        self.message = message
    }

    /// A refusal whose body was never read, so its status is all it can say.
    init(status: Int) {
        self.init(status: status, message: "The API answered \(status).")
    }

    /// A refusal whose body life writes as `{"error": <status phrase>, "message": <reason>}`.
    init(status: Int, body: HTTPBody?) async {
        var reason: String?
        if let body, let text = try? await String(collecting: body, upTo: 64 * 1024) {
            reason = Self.reason(in: Data(text.utf8))
        }
        self.init(status: status, message: reason ?? "The API answered \(status).")
    }

    static func reason(in body: Data) -> String? {
        let object = try? JSONSerialization.jsonObject(with: body) as? [String: Any]
        return object?["message"] as? String
    }

    /// The refusal inside an error the client threw. The client wraps a middleware's error in a `ClientError`.
    public static func of(_ error: any Error) -> APIRefusal? {
        if let refusal = error as? APIRefusal {
            return refusal
        }
        if let client = error as? ClientError {
            return of(client.underlyingError)
        }
        return nil
    }
}

/// Throws every answer outside 2xx as an ``APIRefusal`` before the generated client decodes it. The document
/// declares FastAPI's default 422 shape, and life answers its own.
struct RefusalMiddleware: ClientMiddleware {
    func intercept(
        _ request: HTTPRequest,
        body: HTTPBody?,
        baseURL: URL,
        operationID: String,
        next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?)
    ) async throws -> (HTTPResponse, HTTPBody?) {
        let (response, responseBody) = try await next(request, body, baseURL)
        guard response.status.kind == .successful else {
            throw await APIRefusal(status: response.status.code, body: responseBody)
        }
        return (response, responseBody)
    }
}

/// The sentence a screen shows for a failed request.
public enum FailureText {
    public static func of(_ error: any Error) -> String {
        if let refusal = APIRefusal.of(error) {
            return refusal.message
        }
        if let login = error as? AppLoginError {
            return login.localizedDescription
        }
        if let client = error as? ClientError {
            return of(client.underlyingError)
        }
        if let unreached = error as? URLError {
            switch unreached.code {
            case .notConnectedToInternet, .networkConnectionLost, .dataNotAllowed:
                return "The phone is offline, so the API was not reached."
            case .timedOut:
                return "The API did not answer in time."
            default:
                return unreached.localizedDescription
            }
        }
        if let described = error as? LocalizedError, let text = described.errorDescription {
            return text
        }
        return String(describing: error)
    }
}
