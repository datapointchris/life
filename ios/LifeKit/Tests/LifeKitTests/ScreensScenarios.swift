import AppLogin
import Foundation
import LifeKit
import SwiftAppKit
import Testing

/// Every screen's model together, as the app holds them across sign-ins.
@MainActor
struct ScreensScenarios {
    @Test func signingOutLeavesNoScreenHoldingTheLastPersonsLists() async throws {
        let deployment = Deployment(api: URL(string: "https://life.example.com")!, product: LifeScreens.product)
        let store = FileTokenStore(directory: FileManager.default.temporaryDirectory.appending(path: "lifekit-\(UUID().uuidString)"))
        try store.save(
            TokenSet(
                issuer: URL(string: "https://auth.example.com")!, accessToken: "access", refreshToken: "refresh",
                expiresAt: .distantFuture),
            for: deployment.clientID)
        let screens = LifeScreens(
            login: Login(deployment: deployment, store: store, refreshLock: nil), api: FakeLifeAPI(),
            lastReads: .scratch(), choices: UserDefaults(suiteName: "lifekit-\(UUID().uuidString)")!)
        await screens.session.check()
        await screens.refresh()
        await screens.tasks.read()
        #expect(screens.shopping.count > 0)
        #expect(!screens.tasks.tasks.isEmpty)
        #expect(screens.today.tasks.value != nil)

        await screens.session.signOut()
        #expect(screens.shopping.list.value == nil)
        #expect(screens.tasks.list.value == nil)
        #expect(screens.today.tasks.value == nil)
        #expect(screens.today.habits.value == nil)
        #expect(screens.today.comingUp.value == nil)
    }
}
