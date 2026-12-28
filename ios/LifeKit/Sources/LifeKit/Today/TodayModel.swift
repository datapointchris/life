import Foundation
import LifeAPI
import Observation
import SwiftAppKit

/// The Today screen, carrying the web page's add box and its four blocks: tasks, habits, the shopping count and
/// what is coming up. The shopping count reads the list ``ShoppingModel`` owns, so both tabs show one list.
@MainActor
@Observable
public final class TodayModel {
    public enum AddMode: String, Sendable, CaseIterable {
        case task
        case shopping
    }

    /// A task completed today, which a tap reopens.
    public struct DoneTask: Codable, Sendable, Hashable, Identifiable {
        public let id: Int
        public let name: String
        public let category: String
    }

    public struct TasksPart: Codable, Sendable {
        /// Every open task, in the queue order `life tasks list` prints.
        public var open: [LifeTask]
        public var done: [DoneTask]
    }

    public struct ComingUpPart: Codable, Sendable {
        public var countdowns: [Countdown]
        public var events: [Event]
    }

    /// The habits due today under one category.
    public struct HabitGroup: Sendable, Identifiable {
        public var id: String { category }
        public let category: String
        public let habits: [Habit]
    }

    /// The web page shows the head of each list, and the screen holding the rest is a tap away.
    public static let openTasksShown = 10
    public static let comingUpShown = 5

    public private(set) var tasks: ShownList<TasksPart>
    public private(set) var habits: ShownList<HabitsDay>
    public private(set) var comingUp: ShownList<ComingUpPart>
    /// The category chips, as `life tasks categories list` names them.
    public private(set) var categories: [String]

    public var mode: AddMode {
        didSet {
            addNote = nil
            addRefusal = nil
            choices.set(mode.rawValue, forKey: Self.modeKey)
        }
    }

    /// The chip picked last, which the next open picks again.
    public var category: String? {
        didSet { choices.set(category, forKey: Self.categoryKey) }
    }

    /// What the add box holds. A failed add leaves it, so nothing typed is lost.
    public var typed = ""
    public private(set) var adding = false
    /// Why the last add failed, in the API's words.
    public private(set) var addRefusal: String?
    /// Where the last add landed, as `Bathe Dingo → Dingo`.
    public private(set) var addNote: String?
    /// Why the last task completion, reopen or undo failed.
    public private(set) var actionFailure: String?
    /// Why the last habit check, uncheck or undo failed, shown under Habits.
    public private(set) var habitFailure: String?
    /// The person's calendar, which the app moves to their `timezone` preference once it is read.
    public var calendar: PersonCalendar
    public let undo: UndoSlot
    /// The shopping list both tabs show, whose count the shopping block reads.
    public let shopping: ShoppingModel

    @ObservationIgnored private let api: any APIProtocol
    @ObservationIgnored private let lastReads: LastReads
    @ObservationIgnored private let choices: UserDefaults
    @ObservationIgnored private let now: @Sendable () -> Date
    @ObservationIgnored public var onSignInEnded: @MainActor () -> Void = {}

    static let modeKey = "today-add-mode"
    static let categoryKey = "today-task-category"

    public init(
        api: any APIProtocol,
        lastReads: LastReads,
        shopping: ShoppingModel,
        choices: UserDefaults = .standard,
        calendar: PersonCalendar = PersonCalendar(zone: .current),
        undo: UndoSlot = UndoSlot(),
        now: @escaping @Sendable () -> Date = { Date() }
    ) {
        self.api = api
        self.lastReads = lastReads
        self.choices = choices
        self.calendar = calendar
        self.undo = undo
        self.shopping = shopping
        self.now = now
        tasks = ShownList(last: lastReads.load("today-tasks"))
        habits = ShownList(last: lastReads.load("today-habits"))
        comingUp = ShownList(last: lastReads.load("today-coming-up"))
        categories = lastReads.load("task-categories", as: [String].self)?.value ?? []
        mode = choices.string(forKey: Self.modeKey).flatMap(AddMode.init(rawValue:)) ?? .task
        category = choices.string(forKey: Self.categoryKey)
    }

    // MARK: What the blocks show

    public var today: DayKey { calendar.dayKey(of: now()) }

    public var openTasksShown: [LifeTask] { Array((tasks.value?.open ?? []).prefix(Self.openTasksShown)) }
    public var openTaskCount: Int { tasks.value?.open.count ?? 0 }
    public var doneTasks: [DoneTask] { tasks.value?.done ?? [] }

    /// The habits due today, under their categories in the order the API lists them.
    public var habitsDue: [HabitGroup] {
        var groups: [HabitGroup] = []
        for habit in habits.value?.due ?? [] {
            if let last = groups.last, last.category == habit.category.name {
                groups[groups.count - 1] = HabitGroup(category: last.category, habits: last.habits + [habit])
            } else if let index = groups.firstIndex(where: { $0.category == habit.category.name }) {
                groups[index] = HabitGroup(category: groups[index].category, habits: groups[index].habits + [habit])
            } else {
                groups.append(HabitGroup(category: habit.category.name, habits: [habit]))
            }
        }
        return groups
    }

    public var habitsDone: [HabitCompleted] { habits.value?.completed ?? [] }
    public var habitsLeft: Int { habits.value?.due.count ?? 0 }

    /// Countdowns and events still ahead, merged in the order they arrive, as the web page's Coming up merges them.
    public var comingUpRows: [ComingUpRow] {
        guard let part = comingUp.value else { return [] }
        return ComingUpRow.merge(
            countdowns: part.countdowns, events: part.events, today: today, now: now(), calendar: calendar,
            shown: Self.comingUpShown)
    }

    /// Add stays off until there is a name, and in Task mode a category.
    public var canAdd: Bool {
        let hasName = !typed.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return hasName && !adding && (mode == .shopping || category.map(categories.contains) == true)
    }

    // MARK: Reading

    /// Drops every block's list and the categories, once the session has cleared the kept lists.
    public func forgetKeptLists() {
        tasks = ShownList()
        habits = ShownList()
        comingUp = ShownList()
        categories = []
    }

    /// Reads every block but shopping at once, whose list ``LifeScreens/refresh()`` reads beside it. A block whose
    /// read fails keeps the list it read last, with the failure beside it.
    public func read() async {
        let api = api
        let calendar = calendar
        let moment = now()
        let day = calendar.dayKey(of: moment)
        let window = calendar.window(of: moment)
        async let open = api.openTasks()
        async let done = api.tasksCompleted(since: window.since, until: window.until)
        async let habitsDay = api.habitsDay(day, zone: calendar.zone)
        async let countdowns = api.countdowns()
        async let events = api.upcomingEvents(zone: calendar.zone)
        async let categoryNames = api.taskCategories()

        do {
            let part = try await TasksPart(open: open, done: done.map(DoneTask.init))
            tasks.last = LastRead(value: part, readAt: moment)
            tasks.failure = nil
        } catch {
            tasks.failure = describe(error)
        }
        tasks.isLoading = false

        do {
            habits.last = LastRead(value: try await habitsDay, readAt: moment)
            habits.failure = nil
        } catch {
            habits.failure = describe(error)
        }
        habits.isLoading = false

        do {
            let part = try await ComingUpPart(countdowns: countdowns, events: events)
            comingUp.last = LastRead(value: part, readAt: moment)
            comingUp.failure = nil
        } catch {
            comingUp.failure = describe(error)
        }
        comingUp.isLoading = false

        if let names = try? await categoryNames {
            categories = names
            lastReads.save(names, as: "task-categories", at: moment)
        }
        keep()
    }

    private func readOpenTasks() async {
        do {
            let open = try await api.openTasks()
            tasks.last?.value.open = open
            keep()
        } catch {
            tasks.failure = describe(error)
        }
    }

    // MARK: Adding

    public func add() async {
        let name = typed.trimmingCharacters(in: .whitespacesAndNewlines)
        guard canAdd else { return }
        adding = true
        addRefusal = nil
        addNote = nil
        defer { adding = false }
        do {
            switch mode {
            case .task:
                guard let category else { return }
                let task = try await api.addTask(named: name, category: category)
                typed = ""
                addNote = "\(task.name) → \(task.category)"
                await readOpenTasks()
            case .shopping:
                let item = try await shopping.put(name)
                typed = ""
                addNote = "\(item.name) → \(item.sectionName ?? ShoppingModel.unsortedName)"
            }
        } catch {
            addRefusal = describe(error)
        }
    }

    // MARK: Checking off

    /// Completes the task, which moves it to Done today, and offers to take it back. A failure puts the row back
    /// where it was before reading the list again, so a failed read still leaves it there.
    public func complete(_ task: LifeTask) async {
        actionFailure = nil
        let index = tasks.value?.open.firstIndex { $0.id == task.id }
        tasks.last?.value.open.removeAll { $0.id == task.id }
        do {
            _ = try await api.completeTask(task.id)
            tasks.last?.value.done.insert(DoneTask(id: task.id, name: task.name, category: task.category), at: 0)
            keep()
            undo.offer("Completed \(task.name)") { [weak self] in
                await self?.reopen(DoneTask(id: task.id, name: task.name, category: task.category))
            }
        } catch {
            if let index, let count = tasks.value?.open.count {
                tasks.last?.value.open.insert(task, at: min(index, count))
            }
            actionFailure = describe(error)
            await readOpenTasks()
        }
    }

    /// Reopens a task done today, which puts it back in the open list.
    public func reopen(_ task: DoneTask) async {
        actionFailure = nil
        do {
            _ = try await api.reopenTask(task.id)
            tasks.last?.value.done.removeAll { $0.id == task.id }
            await readOpenTasks()
        } catch {
            actionFailure = describe(error)
        }
    }

    /// Checks the habit off for today, and offers to take it back. A board kept from an earlier day is read again
    /// and nothing is posted, so a tap never records a habit on a day that has passed.
    public func check(_ habit: Habit) async {
        habitFailure = nil
        guard let board = habits.value, board.date == today else {
            await readHabits()
            return
        }
        let index = board.due.firstIndex { $0.id == habit.id }
        habits.last?.value.due.removeAll { $0.id == habit.id }
        do {
            let completion = try await api.checkHabit(habit, on: board.date)
            habits.last?.value.completed.append(completion)
            keep()
            undo.offer("Checked \(habit.name)") { [weak self] in
                await self?.uncheck(completion)
            }
        } catch {
            if let index, let count = habits.value?.due.count {
                habits.last?.value.due.insert(habit, at: min(index, count))
            }
            habitFailure = describe(error)
            await readHabits()
        }
    }

    /// Undoes a habit done today, which puts it back among the habits due.
    public func uncheck(_ completion: HabitCompleted) async {
        habitFailure = nil
        do {
            try await api.uncheckHabit(completion.id)
            await readHabits()
        } catch {
            habitFailure = describe(error)
        }
    }

    private func readHabits() async {
        do {
            let moment = now()
            habits.last = LastRead(value: try await api.habitsDay(calendar.dayKey(of: moment), zone: calendar.zone), readAt: moment)
            habits.failure = nil
            keep()
        } catch {
            habits.failure = describe(error)
        }
    }

    private func keep() {
        if let last = tasks.last { lastReads.save(last.value, as: "today-tasks", at: last.readAt) }
        if let last = habits.last { lastReads.save(last.value, as: "today-habits", at: last.readAt) }
        if let last = comingUp.last { lastReads.save(last.value, as: "today-coming-up", at: last.readAt) }
    }

    private func describe(_ error: any Error) -> String {
        FailureText.of(error, signInEnded: onSignInEnded)
    }
}

extension TodayModel.DoneTask {
    init(_ completed: TaskCompleted) {
        self.init(id: completed.id, name: completed.name, category: completed.category)
    }
}
