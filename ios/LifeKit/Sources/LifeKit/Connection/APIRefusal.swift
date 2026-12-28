import AppLogin
import Foundation
import LifeAPI
import OpenAPIRuntime

/// An answer from life's API other than the one the screen asked for, with the reason the API gave.
public struct APIRefusal: Error, Sendable, Equatable {
    public let status: Int
    /// The API's `detail`, which says why it refused, or the status alone where it sent none.
    public let message: String

    public init(status: Int, message: String) {
        self.status = status
        self.message = message
    }

    /// A 422, whose detail lists each field the API refused.
    init(validation: Components.Schemas.HTTPValidationError) {
        let reasons = (validation.detail ?? []).map { problem in
            let field = problem.loc.last.flatMap { $0.value1 }
            return field.map { "\($0): \(problem.msg)" } ?? problem.msg
        }
        self.init(status: 422, message: reasons.isEmpty ? "The API refused the request." : reasons.joined(separator: "; "))
    }

    /// A status the document does not list, whose body FastAPI writes as `{"detail": ...}`.
    init(status: Int, payload: UndocumentedPayload) async {
        var message = "The API answered \(status)."
        if let body = payload.body, let text = try? await String(collecting: body, upTo: 64 * 1024),
            let detail = Self.detail(in: Data(text.utf8))
        {
            message = detail
        }
        self.init(status: status, message: message)
    }

    static func detail(in body: Data) -> String? {
        guard let object = try? JSONSerialization.jsonObject(with: body) as? [String: Any] else {
            return nil
        }
        if let detail = object["detail"] as? String {
            return detail
        }
        if let problems = object["detail"] as? [[String: Any]] {
            let reasons = problems.compactMap { $0["msg"] as? String }
            return reasons.isEmpty ? nil : reasons.joined(separator: "; ")
        }
        return nil
    }
}

/// The sentence a screen shows for a failed request.
public enum FailureText {
    public static func of(_ error: any Error) -> String {
        if let refusal = error as? APIRefusal {
            return refusal.message
        }
        if let login = error as? AppLoginError {
            return login.localizedDescription
        }
        if let client = error as? ClientError {
            return of(client.underlyingError)
        }
        if let described = error as? LocalizedError, let text = described.errorDescription {
            return text
        }
        return String(describing: error)
    }
}
