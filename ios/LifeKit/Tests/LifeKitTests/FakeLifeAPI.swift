import Foundation
import HTTPTypes
import LifeAPI
import LifeKit
import OpenAPIRuntime
import SwiftAppKit

/// life's API as the scenarios need it: its lists held in memory, each operation answering as the document says.
actor FakeLifeAPI: APIProtocol {
    static let opened = Date(timeIntervalSince1970: 1_798_400_000)

    var tasks: [LifeTask]
    var completed: [TaskCompleted] = []
    var categories: [String]
    var due: [Habit]
    var habitsDone: [HabitCompleted] = []
    var countdowns: [Countdown] = []
    var events: [Event] = []
    var sections: [ShoppingSection]
    /// The whole catalog: what is on the list and what was bought before.
    var items: [ShoppingItem]
    var purchases: [ShoppingPurchase] = []
    var preferences: [String: (any Sendable)?] = [:]

    /// Every read answers this status, as an API that is down does.
    var readsFailWith: Int?
    /// Each add answers this status and message, as the API's refusal.
    var addsRefusedWith: (status: Int, message: String)?
    /// Every task completion, habit check, check-off and undo answers this status, as an API that is down does.
    var writesFailWith: Int?
    /// Items another device has already checked off, whose check-off answers 409.
    var checkedOffElsewhere: Set<String> = []

    private(set) var createdTasks: [Components.Schemas.TaskCreate] = []
    private(set) var checkedOff: [String] = []
    private var nextID = 100

    init() {
        let habitsCategory = Components.Schemas.HabitCategory(id: 1, isCurrent: true, name: "Morning")
        tasks = [
            Self.task(1, "Bathe Dingo", "Dingo", pinned: true),
            Self.task(2, "Trim Dingo Nails", "Dingo"),
            Self.task(3, "Unprogram Alexas", "Home"),
        ]
        categories = ["Chore", "Computer", "Dingo", "Home"]
        due = [Habit(category: habitsCategory, categoryId: 1, id: 7, isCurrent: true, name: "Journal")]
        // The list on 2026-12-27, sections and items out of rank order so a screen must order them.
        sections = [
            ShoppingSection(createdTs: Self.opened, id: "s-home-depot", name: "Home Depot", rank: 3),
            ShoppingSection(createdTs: Self.opened, id: "s-internet", name: "Internet", rank: 1),
            ShoppingSection(createdTs: Self.opened, id: "s-costco", name: "Costco", rank: 2),
        ]
        items = [
            Self.item("i-bar-oil", "bar oil", section: "s-home-depot", "Home Depot", rank: 2),
            Self.item("i-hamper", "clothes hamper", rank: 1),
            Self.item("i-headphones", "Nice headphones", section: "s-internet", "Internet", rank: 1),
            Self.item("i-umbrellas", "umbrellas", section: "s-costco", "Costco", rank: 1),
            Self.item("i-bark", "bark remover", section: "s-home-depot", "Home Depot", rank: 1, note: "see https://example.com/bark."),
            Self.item("i-shoes", "hiking shoes", rank: 2),
            Self.item("i-tea", "blueberry green tea", section: "s-internet", "Internet", rank: 2),
            Self.item("i-gloves", "work gloves", section: "s-home-depot", "Home Depot", rank: 3, needed: false),
        ]
    }

    static func task(_ id: Int, _ name: String, _ category: String, pinned: Bool = false) -> LifeTask {
        LifeTask(
            addDate: opened, category: category, id: id, name: name, pinned: pinned,
            rankAt: opened.addingTimeInterval(Double(id)), windowDays: 7)
    }

    static func item(
        _ id: String, _ name: String, section: String? = nil, _ sectionName: String? = nil, rank: Double,
        note: String? = nil, needed: Bool = true
    ) -> ShoppingItem {
        ShoppingItem(
            createdTs: opened, id: id, isNeeded: needed, name: name, note: note, purchaseCount: needed ? 0 : 3,
            rank: rank, sectionId: section, sectionName: sectionName)
    }

    func set(readsFailWith status: Int?) { readsFailWith = status }
    func set(addsRefusedWith refusal: (status: Int, message: String)?) { addsRefusedWith = refusal }
    func set(writesFailWith status: Int?) { writesFailWith = status }
    func set(checkedOffElsewhere ids: Set<String>) { checkedOffElsewhere = ids }
    func set(preferences: [String: (any Sendable)?]) { self.preferences = preferences }
    func set(countdowns: [Countdown], events: [Event]) {
        self.countdowns = countdowns
        self.events = events
    }

    /// The body life's error handlers write, as `error_response` in `life/api/main.py` does.
    private func refused(_ status: Int, _ message: String) -> UndocumentedPayload {
        let phrase = HTTPResponse.Status(code: status).reasonPhrase
        return UndocumentedPayload(body: HTTPBody(#"{"error": "\#(phrase)", "message": "\#(message)"}"#))
    }

    private func newID() -> Int {
        nextID += 1
        return nextID
    }

    // MARK: APIProtocol

    func meApiV1UsersMeGet(_ input: Operations.MeApiV1UsersMeGet.Input) async throws -> Operations.MeApiV1UsersMeGet.Output {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        let user = Components.Schemas.User(
            createdOn: Self.opened, email: "person@example.com", id: 1, name: "Person",
            preferences: try OpenAPIValueContainer(unvalidatedValue: preferences))
        return .ok(.init(body: .json(user)))
    }

    func readManyApiV1TasksGet(_ input: Operations.ReadManyApiV1TasksGet.Input) async throws -> Operations.ReadManyApiV1TasksGet.Output {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(tasks)))
    }

    func completedApiV1TasksCompletedGet(_ input: Operations.CompletedApiV1TasksCompletedGet.Input) async throws
        -> Operations.CompletedApiV1TasksCompletedGet.Output
    {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(completed)))
    }

    func readCategoriesApiV1TasksCategoriesGet(_ input: Operations.ReadCategoriesApiV1TasksCategoriesGet.Input) async throws
        -> Operations.ReadCategoriesApiV1TasksCategoriesGet.Output
    {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(categories.map { .init(name: $0, windowDays: 7) })))
    }

    func createApiV1TasksPost(_ input: Operations.CreateApiV1TasksPost.Input) async throws -> Operations.CreateApiV1TasksPost.Output {
        guard case .json(let create) = input.body else { throw CancellationError() }
        if let refusal = addsRefusedWith { return .undocumented(statusCode: refusal.status, refused(refusal.status, refusal.message)) }
        createdTasks.append(create)
        let task = Self.task(newID(), create.name, create.category)
        tasks.append(task)
        return .created(.init(body: .json(task)))
    }

    func completeApiV1TasksTaskIdCompletePatch(_ input: Operations.CompleteApiV1TasksTaskIdCompletePatch.Input) async throws
        -> Operations.CompleteApiV1TasksTaskIdCompletePatch.Output
    {
        if let status = writesFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        guard let index = tasks.firstIndex(where: { $0.id == input.path.taskId }) else {
            return .undocumented(statusCode: 404, refused(404, "no such task"))
        }
        var task = tasks.remove(at: index)
        task.completeDate = Self.opened
        completed.insert(
            TaskCompleted(
                addDate: task.addDate, category: task.category, completeDate: Self.opened, id: task.id, name: task.name,
                windowDays: task.windowDays),
            at: 0)
        return .ok(.init(body: .json(task)))
    }

    func reopenApiV1TasksTaskIdReopenPatch(_ input: Operations.ReopenApiV1TasksTaskIdReopenPatch.Input) async throws
        -> Operations.ReopenApiV1TasksTaskIdReopenPatch.Output
    {
        guard let done = completed.first(where: { $0.id == input.path.taskId }) else {
            return .undocumented(statusCode: 404, refused(404, "no such task"))
        }
        completed.removeAll { $0.id == done.id }
        let task = Self.task(done.id, done.name, done.category)
        tasks.append(task)
        tasks.sort { $0.rankAt < $1.rankAt }
        return .ok(.init(body: .json(task)))
    }

    func readDayApiV1HabitsDayGet(_ input: Operations.ReadDayApiV1HabitsDayGet.Input) async throws
        -> Operations.ReadDayApiV1HabitsDayGet.Output
    {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        let day = HabitsDay(
            completed: habitsDone, currentTotal: due.count + habitsDone.count, date: input.query.date ?? "2026-12-27",
            due: due, timezone: input.query.timezone ?? "UTC")
        return .ok(.init(body: .json(day)))
    }

    func createCompletedApiV1HabitsCompletedPost(_ input: Operations.CreateCompletedApiV1HabitsCompletedPost.Input) async throws
        -> Operations.CreateCompletedApiV1HabitsCompletedPost.Output
    {
        if let status = writesFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        guard case .json(let create) = input.body, let habit = due.first(where: { $0.id == create.habitId }) else {
            return .undocumented(statusCode: 404, refused(404, "no such habit"))
        }
        due.removeAll { $0.id == habit.id }
        let completion = HabitCompleted(
            category: habit.category, categoryId: habit.categoryId, completeDate: create.completeDate, habitId: habit.id,
            id: newID(), name: habit.name)
        habitsDone.append(completion)
        return .created(.init(body: .json(completion)))
    }

    func deleteCompletedApiV1HabitsCompletedCompletedIdDelete(
        _ input: Operations.DeleteCompletedApiV1HabitsCompletedCompletedIdDelete.Input
    ) async throws -> Operations.DeleteCompletedApiV1HabitsCompletedCompletedIdDelete.Output {
        guard let completion = habitsDone.first(where: { $0.id == input.path.completedId }) else {
            return .undocumented(statusCode: 404, refused(404, "no such completion"))
        }
        habitsDone.removeAll { $0.id == completion.id }
        due.append(
            Habit(
                category: completion.category, categoryId: completion.categoryId, id: completion.habitId ?? 0, isCurrent: true,
                name: completion.name))
        return .noContent(.init())
    }

    func readManyApiV1CountdownsGet(_ input: Operations.ReadManyApiV1CountdownsGet.Input) async throws
        -> Operations.ReadManyApiV1CountdownsGet.Output
    {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(countdowns)))
    }

    func readManyApiV1EventsGet(_ input: Operations.ReadManyApiV1EventsGet.Input) async throws -> Operations.ReadManyApiV1EventsGet.Output {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(events)))
    }

    func readSectionsApiV1ShoppingSectionsGet(_ input: Operations.ReadSectionsApiV1ShoppingSectionsGet.Input) async throws
        -> Operations.ReadSectionsApiV1ShoppingSectionsGet.Output
    {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(sections)))
    }

    func readItemsApiV1ShoppingItemsGet(_ input: Operations.ReadItemsApiV1ShoppingItemsGet.Input) async throws
        -> Operations.ReadItemsApiV1ShoppingItemsGet.Output
    {
        if let status = readsFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        return .ok(.init(body: .json(items.filter { input.query.status != "needed" || $0.isNeeded })))
    }

    func readItemApiV1ShoppingItemsIdGet(_ input: Operations.ReadItemApiV1ShoppingItemsIdGet.Input) async throws
        -> Operations.ReadItemApiV1ShoppingItemsIdGet.Output
    {
        guard let item = items.first(where: { $0.id == input.path.id }) else {
            return .undocumented(statusCode: 404, refused(404, "no such item"))
        }
        return .ok(.init(body: .json(item)))
    }

    /// As the route does: a known name goes back on the list in its section (200), and a new one lands in Unsorted (201).
    func addItemApiV1ShoppingItemsPost(_ input: Operations.AddItemApiV1ShoppingItemsPost.Input) async throws
        -> Operations.AddItemApiV1ShoppingItemsPost.Output
    {
        guard case .json(let create) = input.body else { throw CancellationError() }
        if let refusal = addsRefusedWith { return .undocumented(statusCode: refusal.status, refused(refusal.status, refusal.message)) }
        if let index = items.firstIndex(where: { $0.name.lowercased() == create.name.lowercased() }) {
            items[index].isNeeded = true
            return .ok(.init(body: .json(items[index])))
        }
        let item = Self.item("i-\(newID())", create.name, rank: 9)
        items.append(item)
        return .created(.init(body: .json(item)))
    }

    func checkOffApiV1ShoppingItemsIdPurchasesPost(_ input: Operations.CheckOffApiV1ShoppingItemsIdPurchasesPost.Input) async throws
        -> Operations.CheckOffApiV1ShoppingItemsIdPurchasesPost.Output
    {
        let id = input.path.id
        if let status = writesFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        guard let index = items.firstIndex(where: { $0.id == id }), items[index].isNeeded, !checkedOffElsewhere.contains(id) else {
            return .undocumented(statusCode: 409, refused(409, "'\(id)' is not on the list. Add it before checking it off."))
        }
        checkedOff.append(id)
        let purchase = ShoppingPurchase(
            id: "p-\(newID())", itemId: id, itemName: items[index].name, note: items[index].note, purchasedTs: Self.opened,
            sectionName: items[index].sectionName)
        purchases.append(purchase)
        items[index].isNeeded = false
        items[index].note = nil
        return .created(.init(body: .json(purchase)))
    }

    /// As the route does: deleting the purchase puts its item back on the list with the note it carried.
    func undoPurchaseApiV1ShoppingPurchasesIdDelete(_ input: Operations.UndoPurchaseApiV1ShoppingPurchasesIdDelete.Input) async throws
        -> Operations.UndoPurchaseApiV1ShoppingPurchasesIdDelete.Output
    {
        if let status = writesFailWith { return .undocumented(statusCode: status, refused(status, "down")) }
        guard let purchase = purchases.first(where: { $0.id == input.path.id }) else {
            return .undocumented(statusCode: 404, refused(404, "no such purchase"))
        }
        purchases.removeAll { $0.id == purchase.id }
        if let index = items.firstIndex(where: { $0.id == purchase.itemId }) {
            items[index].isNeeded = true
            items[index].note = purchase.note
        }
        return .noContent(.init())
    }
}

extension LastReads {
    /// A store of its own in the temporary directory, so no scenario reads another's lists.
    static func scratch() -> LastReads {
        LastReads(directory: FileManager.default.temporaryDirectory.appending(path: "lifekit-\(UUID().uuidString)"))
    }
}
