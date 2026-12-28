import AppLogin
import Foundation
import LifeAPI
import Observation
import SwiftAppKit

/// Every screen's model over one sign-in, sharing one undo bar, and the reads that refresh them together.
@MainActor
@Observable
public final class LifeScreens {
    public let session: SessionModel
    public let appearance: AppearanceModel
    public let today: TodayModel
    public let shopping: ShoppingModel
    public let tasks: TasksModel
    public let undo: UndoSlot

    /// The product name the sign-in derives its client id from, so the app signs in as `life-cli-iphone`.
    public static let product = "life"

    public convenience init(connection: APIConnection, lastReads: LastReads = .inApplicationSupport(), choices: UserDefaults = .standard) {
        self.init(login: connection.login, api: Client(connection.client), lastReads: lastReads, choices: choices)
    }

    public init(login: Login, api: any APIProtocol, lastReads: LastReads, choices: UserDefaults) {
        let undo = UndoSlot()
        let session = SessionModel(login: login, lastReads: lastReads)
        let appearance = AppearanceModel(api: api, lastReads: lastReads)
        self.undo = undo
        self.session = session
        self.appearance = appearance
        let shopping = ShoppingModel(api: api, lastReads: lastReads, undo: undo)
        self.shopping = shopping
        today = TodayModel(
            api: api, lastReads: lastReads, shopping: shopping, choices: choices, calendar: appearance.calendar, undo: undo)
        tasks = TasksModel(api: api, lastReads: lastReads, undo: undo)

        let ended: @MainActor () -> Void = { [session] in session.signInEnded() }
        appearance.onSignInEnded = ended
        today.onSignInEnded = ended
        shopping.onSignInEnded = ended
        tasks.onSignInEnded = ended
        session.onKeptListsCleared = { [appearance, shopping, today = self.today, tasks = self.tasks] in
            appearance.forgetKeptLists()
            today.forgetKeptLists()
            shopping.forgetKeptLists()
            tasks.forgetKeptLists()
        }
    }

    /// Reads the preferences first, because Today reads its day in the zone they name, then both tabs at once.
    public func refresh() async {
        await appearance.read()
        today.calendar = appearance.calendar
        async let todayRead: Void = today.read()
        async let shoppingRead: Void = shopping.read()
        _ = await (todayRead, shoppingRead)
    }
}
