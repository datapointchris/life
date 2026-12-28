import Foundation
import LifeAPI
import OpenAPIRuntime

public typealias LifeTask = Components.Schemas.Task
public typealias TaskCompleted = Components.Schemas.TaskCompleted
public typealias Habit = Components.Schemas.Habit
public typealias HabitCompleted = Components.Schemas.HabitCompleted
public typealias HabitsDay = Components.Schemas.HabitsDay
public typealias Countdown = Components.Schemas.Countdown
public typealias Event = Components.Schemas.Event
public typealias ShoppingItem = Components.Schemas.ShoppingItem
public typealias ShoppingSection = Components.Schemas.ShoppingSection
public typealias ShoppingPurchase = Components.Schemas.ShoppingPurchase

/// Each call a screen makes, with the answer it asked for returned and every other answer thrown as an
/// ``APIRefusal`` that carries the API's reason.
extension APIProtocol {
    func person() async throws -> Components.Schemas.User {
        switch try await meApiV1UsersMeGet() {
        case .ok(let ok): return try ok.body.json
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    /// Every open task, in the queue order `life tasks list` prints.
    func openTasks() async throws -> [LifeTask] {
        switch try await readManyApiV1TasksGet() {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func tasksCompleted(since: Date, until: Date) async throws -> [TaskCompleted] {
        switch try await completedApiV1TasksCompletedGet(query: .init(since: since, until: until)) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func taskCategories() async throws -> [String] {
        switch try await readCategoriesApiV1TasksCategoriesGet() {
        case .ok(let ok): return try ok.body.json.map(\.name)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func addTask(named name: String, category: String) async throws -> LifeTask {
        switch try await createApiV1TasksPost(body: .json(.init(category: category, name: name))) {
        case .created(let created): return try created.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func completeTask(_ id: Int) async throws -> LifeTask {
        switch try await completeApiV1TasksTaskIdCompletePatch(path: .init(taskId: id)) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func reopenTask(_ id: Int) async throws -> LifeTask {
        switch try await reopenApiV1TasksTaskIdReopenPatch(path: .init(taskId: id)) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func habitsDay(_ day: DayKey, zone: TimeZone) async throws -> HabitsDay {
        switch try await readDayApiV1HabitsDayGet(query: .init(date: day, timezone: zone.identifier)) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func checkHabit(_ habit: Habit, on day: DayKey) async throws -> HabitCompleted {
        let body = Components.Schemas.HabitCompletedCreate(
            categoryId: habit.categoryId, completeDate: day, habitId: habit.id, name: habit.name)
        switch try await createCompletedApiV1HabitsCompletedPost(body: .json(body)) {
        case .created(let created): return try created.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func uncheckHabit(_ completionID: Int) async throws {
        switch try await deleteCompletedApiV1HabitsCompletedCompletedIdDelete(path: .init(completedId: completionID)) {
        case .noContent: return
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func countdowns() async throws -> [Countdown] {
        switch try await readManyApiV1CountdownsGet() {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func upcomingEvents(zone: TimeZone) async throws -> [Event] {
        switch try await readManyApiV1EventsGet(query: .init(when: .upcoming, timezone: zone.identifier)) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func shoppingSections() async throws -> [ShoppingSection] {
        switch try await readSectionsApiV1ShoppingSectionsGet() {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    /// The items on the list now.
    func neededItems() async throws -> [ShoppingItem] {
        switch try await readItemsApiV1ShoppingItemsGet(query: .init(status: "needed")) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    func shoppingItem(_ id: String) async throws -> ShoppingItem {
        switch try await readItemApiV1ShoppingItemsIdGet(path: .init(id: id)) {
        case .ok(let ok): return try ok.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    /// Puts a name on the list. The API keeps a known item in its section, and puts a new one in Unsorted.
    func addShoppingItem(named name: String) async throws -> ShoppingItem {
        switch try await addItemApiV1ShoppingItemsPost(body: .json(.init(name: name))) {
        case .created(let created): return try created.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    /// Records the purchase, as `life shopping check` does. A 409 means the item was already off the list.
    func checkOffShoppingItem(_ id: String) async throws -> ShoppingPurchase {
        switch try await checkOffApiV1ShoppingItemsIdPurchasesPost(path: .init(id: id)) {
        case .created(let created): return try created.body.json
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }

    /// Deletes the purchase, which puts its item back on the list with its note.
    func undoPurchase(_ id: String) async throws {
        switch try await undoPurchaseApiV1ShoppingPurchasesIdDelete(path: .init(id: id)) {
        case .noContent: return
        case .unprocessableContent(let refused): throw APIRefusal(validation: try refused.body.json)
        case .undocumented(let status, let payload): throw await APIRefusal(status: status, payload: payload)
        }
    }
}
