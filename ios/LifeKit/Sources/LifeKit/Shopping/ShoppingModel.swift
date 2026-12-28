import Foundation
import LifeAPI
import Observation
import SwiftAppKit

/// The shopping list as sketch A draws it: every section in one list, a tap on a row checking its item off, and an
/// add field at the bottom.
@MainActor
@Observable
public final class ShoppingModel {
    public struct ShoppingList: Codable, Sendable {
        public var sections: [ShoppingSection]
        public var items: [ShoppingItem]
    }

    /// One section's heading and the items on the list in it.
    public struct Group: Identifiable, Sendable {
        public let id: String
        public let name: String
        public let items: [ShoppingItem]
    }

    public static let unsortedName = "Unsorted"
    static let lastReadName = "shopping"

    public private(set) var list: ShownList<ShoppingList>
    /// What the add field holds. A failed add leaves it, so nothing typed is lost.
    public var typed = ""
    public private(set) var adding = false
    /// Why the last add failed, in the API's words.
    public private(set) var addRefusal: String?
    /// Where the last add landed, as `bar oil → Home Depot`.
    public private(set) var lastAdded: String?
    /// Why the last check-off or undo failed.
    public private(set) var actionFailure: String?
    public let undo: UndoSlot

    @ObservationIgnored private let api: any APIProtocol
    @ObservationIgnored private let lastReads: LastReads
    @ObservationIgnored private let now: @Sendable () -> Date
    /// Called when a request finds the sign-in ended, so the app shows the sign-in again.
    @ObservationIgnored public var onSignInEnded: @MainActor () -> Void = {}

    public init(
        api: any APIProtocol, lastReads: LastReads, undo: UndoSlot = UndoSlot(), now: @escaping @Sendable () -> Date = { Date() }
    ) {
        self.api = api
        self.lastReads = lastReads
        self.undo = undo
        self.now = now
        list = ShownList(last: lastReads.load(Self.lastReadName))
    }

    /// Unsorted first, then each section in rank order, each holding its items in rank order. A section with nothing
    /// on the list is left out.
    public var groups: [Group] {
        guard let value = list.value else { return [] }
        let items = value.items.sorted { $0.rank < $1.rank }
        var groups: [Group] = []
        let unsorted = items.filter { $0.sectionId == nil }
        if !unsorted.isEmpty {
            groups.append(Group(id: "unsorted", name: Self.unsortedName, items: unsorted))
        }
        let sections = value.sections.sorted { $0.rank < $1.rank }
        for section in sections {
            let inSection = items.filter { $0.sectionId == section.id }
            if !inSection.isEmpty {
                groups.append(Group(id: section.id, name: section.name, items: inSection))
            }
        }
        // An item in a section made since the sections were read keeps the name the item carries.
        let known = Set(sections.map(\.id))
        let strays = Dictionary(grouping: items.filter { $0.sectionId.map { !known.contains($0) } ?? false }) {
            $0.sectionId ?? ""
        }
        for (id, inSection) in strays.sorted(by: { $0.key < $1.key }) {
            groups.append(Group(id: id, name: inSection[0].sectionName ?? Self.unsortedName, items: inSection))
        }
        return groups
    }

    /// How many items are on the list.
    public var count: Int { list.value?.items.count ?? 0 }

    public var canAdd: Bool {
        !typed.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !adding
    }

    /// Drops the list this model holds, once the session has cleared the kept lists.
    public func forgetKeptLists() {
        list = ShownList()
    }

    public func read() async {
        do {
            async let sections = api.shoppingSections()
            async let items = api.neededItems()
            let fresh = try await ShoppingList(sections: sections, items: items)
            list.last = LastRead(value: fresh, readAt: now())
            list.failure = nil
            keep()
        } catch {
            list.failure = describe(error)
        }
        list.isLoading = false
    }

    public func add() async {
        let name = typed.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, !adding else { return }
        adding = true
        addRefusal = nil
        defer { adding = false }
        do {
            let item = try await put(name)
            typed = ""
            lastAdded = "\(item.name) → \(item.sectionName ?? Self.unsortedName)"
        } catch {
            addRefusal = describe(error)
        }
    }

    /// Puts a name on the list and places the item the API answers, so every screen counting the list sees it.
    public func put(_ name: String) async throws -> ShoppingItem {
        let item = try await api.addShoppingItem(named: name)
        place(item)
        return item
    }

    /// Takes the row off at once and records the purchase. A 409 says the item was already off the list, so the row
    /// stays gone with no message. Any other failure puts the row back.
    public func checkOff(_ item: ShoppingItem) async {
        actionFailure = nil
        remove(item.id)
        do {
            let purchase = try await api.checkOffShoppingItem(item.id)
            undo.offer("Checked off \(item.name)") { [weak self] in
                await self?.undoPurchase(purchase, of: item)
            }
        } catch  where APIRefusal.of(error)?.status == 409 {
            return
        } catch {
            place(item)
            actionFailure = describe(error)
        }
    }

    /// Deletes the purchase and puts the row back as it was. A failed delete offers the undo again, because no
    /// screen lists purchases. The read after it only refreshes the row, so its failure leaves the row as held.
    private func undoPurchase(_ purchase: ShoppingPurchase, of item: ShoppingItem) async {
        actionFailure = nil
        do {
            try await api.undoPurchase(purchase.id)
        } catch {
            actionFailure = describe(error)
            undo.offer("Checked off \(item.name)") { [weak self] in
                await self?.undoPurchase(purchase, of: item)
            }
            return
        }
        place(item)
        if let fresh = try? await api.shoppingItem(purchase.itemId ?? item.id) {
            place(fresh)
        }
    }

    private func place(_ item: ShoppingItem) {
        guard var value = list.value else { return }
        value.items.removeAll { $0.id == item.id }
        if item.isNeeded {
            value.items.append(item)
        }
        list.last?.value = value
        keep()
    }

    private func remove(_ id: String) {
        list.last?.value.items.removeAll { $0.id == id }
        keep()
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
