import Foundation
import LifeKit
import SwiftAppKit
import Testing

@MainActor
struct ShoppingScenarios {
    let api = FakeLifeAPI()
    let lastReads = LastReads.scratch()

    func names(_ model: ShoppingModel) -> [[String]] {
        model.groups.map { [$0.name] + $0.items.map(\.name) }
    }

    @Test func showsSectionsInOrderAndCheckingAnItemRemovesIt() async throws {
        let model = ShoppingModel(api: api, lastReads: lastReads)
        await model.read()
        #expect(
            names(model) == [
                ["Unsorted", "clothes hamper", "hiking shoes"],
                ["Internet", "Nice headphones", "blueberry green tea"],
                ["Costco", "umbrellas"],
                ["Home Depot", "bark remover", "bar oil"],
            ])
        #expect(model.count == 7)

        let oil = try #require(model.groups.last?.items.last)
        await model.checkOff(oil)
        #expect(names(model).last == ["Home Depot", "bark remover"])
        #expect(await api.checkedOff == ["i-bar-oil"])
        #expect(model.undo.offer?.text == "Checked off bar oil")
        #expect(model.actionFailure == nil)
    }

    @Test func anAddLandsInUnsortedAndAFailedAddKeepsTheTypedText() async throws {
        let model = ShoppingModel(api: api, lastReads: lastReads)
        await model.read()

        model.typed = "umbrella stand"
        await model.add()
        #expect(names(model).first == ["Unsorted", "clothes hamper", "hiking shoes", "umbrella stand"])
        #expect(model.lastAdded == "umbrella stand → Unsorted")
        #expect(model.typed.isEmpty)

        // A name bought before goes back to the section the route keeps it in.
        model.typed = "work gloves"
        await model.add()
        #expect(names(model).last == ["Home Depot", "bark remover", "bar oil", "work gloves"])
        #expect(model.lastAdded == "work gloves → Home Depot")

        await api.set(addsRefusedWith: (status: 400, message: "A name is at most 200 characters."))
        model.typed = "a name the API refuses"
        await model.add()
        #expect(model.typed == "a name the API refuses")
        #expect(model.addRefusal == "A name is at most 200 characters.")
    }

    @Test func aCheckOffAnswered409RemovesTheRowWithNoMessage() async throws {
        let model = ShoppingModel(api: api, lastReads: lastReads)
        await model.read()
        await api.set(checkedOffElsewhere: ["i-umbrellas"])

        let umbrellas = try #require(model.groups.first { $0.name == "Costco" }?.items.first)
        await model.checkOff(umbrellas)
        #expect(!names(model).contains { $0.first == "Costco" })
        #expect(model.actionFailure == nil)
        #expect(model.undo.offer == nil)
    }

    @Test func anUndoRestoresTheItemWithItsNote() async throws {
        let model = ShoppingModel(api: api, lastReads: lastReads)
        await model.read()

        let bark = try #require(model.groups.last?.items.first)
        #expect(bark.note == "see https://example.com/bark.")
        await model.checkOff(bark)
        #expect(names(model).last == ["Home Depot", "bar oil"])

        // No screen lists purchases, so a failed undo is offered again.
        await api.set(writesFailWith: 503)
        await model.undo.take()
        #expect(model.actionFailure == "down")
        #expect(model.undo.offer?.text == "Checked off bark remover")
        #expect(names(model).last == ["Home Depot", "bar oil"])

        await api.set(writesFailWith: nil)
        await model.undo.take()
        #expect(names(model).last == ["Home Depot", "bark remover", "bar oil"])
        #expect(model.groups.last?.items.first?.note == "see https://example.com/bark.")
        #expect(await api.purchases.isEmpty)
    }

    @Test func aFailedReadShowsTheListReadLastWithItsTime() async throws {
        let firstOpen = ShoppingModel(api: api, lastReads: lastReads, now: { FakeLifeAPI.opened })
        await firstOpen.read()

        await api.set(readsFailWith: 503)
        let nextOpen = ShoppingModel(api: api, lastReads: lastReads, now: { FakeLifeAPI.opened + 3600 })
        await nextOpen.read()
        #expect(nextOpen.list.failure == "down")
        #expect(nextOpen.list.last?.readAt == FakeLifeAPI.opened)
        #expect(nextOpen.count == 7)
    }

    @Test func aLinkInANoteOpens() {
        #expect(
            noteParts("see https://example.com/bark.") == [
                .text("see "), .link("https://example.com/bark", URL(string: "https://example.com/bark")!), .text("."),
            ])
    }
}
