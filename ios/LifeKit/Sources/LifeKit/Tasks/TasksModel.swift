import Foundation
import LifeAPI
import Observation
import SwiftAppKit

/// Every open task, in the queue order `life tasks list` prints, each completed with a tap.
@MainActor
@Observable
public final class TasksModel {
    public private(set) var list: ShownList<[LifeTask]>
    public private(set) var actionFailure: String?
    public let undo: UndoSlot

    @ObservationIgnored private let api: any APIProtocol
    @ObservationIgnored private let lastReads: LastReads
    @ObservationIgnored private let now: @Sendable () -> Date
    @ObservationIgnored public var onSignInEnded: @MainActor () -> Void = {}

    static let lastReadName = "open-tasks"

    public init(
        api: any APIProtocol, lastReads: LastReads, undo: UndoSlot = UndoSlot(), now: @escaping @Sendable () -> Date = { Date() }
    ) {
        self.api = api
        self.lastReads = lastReads
        self.undo = undo
        self.now = now
        list = ShownList(last: lastReads.load(Self.lastReadName))
    }

    public var tasks: [LifeTask] { list.value ?? [] }

    /// Drops the list this model holds, once the session has cleared the kept lists.
    public func forgetKeptLists() {
        list = ShownList()
    }

    public func read() async {
        do {
            list.last = LastRead(value: try await api.openTasks(), readAt: now())
            list.failure = nil
            keep()
        } catch {
            list.failure = describe(error)
        }
        list.isLoading = false
    }

    public func complete(_ task: LifeTask) async {
        actionFailure = nil
        let index = list.value?.firstIndex { $0.id == task.id }
        list.last?.value.removeAll { $0.id == task.id }
        do {
            _ = try await api.completeTask(task.id)
            keep()
            undo.offer("Completed \(task.name)") { [weak self] in
                await self?.reopen(task)
            }
        } catch {
            if let index, let count = list.value?.count {
                list.last?.value.insert(task, at: min(index, count))
            }
            actionFailure = describe(error)
            await read()
        }
    }

    private func reopen(_ task: LifeTask) async {
        do {
            _ = try await api.reopenTask(task.id)
            await read()
        } catch {
            actionFailure = describe(error)
        }
    }

    private func keep() {
        if let last = list.last {
            lastReads.save(last.value, as: Self.lastReadName, at: last.readAt)
        }
    }

    private func describe(_ error: any Error) -> String {
        FailureText.of(error, signInEnded: onSignInEnded)
    }
}
