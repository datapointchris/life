import Foundation
import HTTPTypes
import LifeAPI
import OpenAPIRuntime
import SwiftAppKit
import Testing

@testable import LifeKit

/// A transport that answers each request as the deployed API would, so the app's own client reads it.
struct AnsweringTransport: ClientTransport {
    let answer: @Sendable (HTTPRequest) throws -> (HTTPResponse, HTTPBody?)

    func send(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String) async throws -> (HTTPResponse, HTTPBody?) {
        try answer(request)
    }
}

/// The screens over the client the app sends with, where the fake API's scenarios cannot reach: the refusal
/// middleware and a phone with no network.
@MainActor
struct ClientScenarios {
    let fake = FakeLifeAPI()
    let lastReads = LastReads.scratch()
    let calendar = PersonCalendar(zone: TimeZone(identifier: "America/New_York")!)
    let choices = UserDefaults(suiteName: "lifekit-\(UUID().uuidString)")!

    func client(_ answer: @escaping @Sendable (HTTPRequest) throws -> (HTTPResponse, HTTPBody?)) -> any APIProtocol {
        Client(
            ClientSetup(
                serverURL: URL(string: "https://life.example.com")!, transport: AnsweringTransport(answer: answer), signedInBy: nil))
    }

    @Test func aRefusalShowsTheReasonLifeGives() async throws {
        await ShoppingModel(api: fake, lastReads: lastReads).read()
        // life's error handlers answer {"error", "message"}, and its 422 adds "errors".
        let api = client { request in
            if request.path?.hasSuffix("/purchases") == true {
                let body = #"{"error": "Conflict", "message": "'i-umbrellas' is not on the list. Add it before checking it off."}"#
                return (HTTPResponse(status: .conflict), HTTPBody(body))
            }
            let body = #"{"error": "Unprocessable Content", "message": "name: Field required", "errors": []}"#
            return (HTTPResponse(status: .unprocessableContent), HTTPBody(body))
        }
        let model = ShoppingModel(api: api, lastReads: lastReads)

        model.typed = "umbrella stand"
        await model.add()
        #expect(model.addRefusal == "name: Field required")

        // A 409 says another phone already checked it off, so the row stays gone with no message.
        let umbrellas = try #require(model.groups.first { $0.name == "Costco" }?.items.first)
        await model.checkOff(umbrellas)
        #expect(model.actionFailure == nil)
        #expect(!model.groups.contains { $0.name == "Costco" })
    }

    @Test func offlineAFailedCompletionLeavesTheTaskWhereItWasAndSaysWhyInWords() async throws {
        let shopping = ShoppingModel(api: fake, lastReads: lastReads)
        await TodayModel(
            api: fake, lastReads: lastReads, shopping: shopping, choices: choices, calendar: calendar, now: { FakeLifeAPI.opened }
        ).read()

        let offline = client { _ in throw URLError(.notConnectedToInternet) }
        let model = TodayModel(
            api: offline, lastReads: lastReads, shopping: ShoppingModel(api: offline, lastReads: lastReads), choices: choices,
            calendar: calendar, now: { FakeLifeAPI.opened })
        await model.complete(model.openTasksShown[1])
        #expect(model.openTasksShown.map(\.name) == ["Bathe Dingo", "Trim Dingo Nails", "Unprogram Alexas"])
        #expect(model.actionFailure == "The phone is offline, so the API was not reached.")
    }
}
