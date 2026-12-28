import Foundation
import LifeAPI
import LifeKit
import Testing

@MainActor
struct TodayScenarios {
    let api = FakeLifeAPI()
    let lastReads = LastReads.scratch()
    let choices = UserDefaults(suiteName: "lifekit-\(UUID().uuidString)")!
    let calendar = PersonCalendar(zone: TimeZone(identifier: "America/New_York")!)

    func today() -> TodayModel {
        TodayModel(api: api, lastReads: lastReads, choices: choices, calendar: calendar, now: { FakeLifeAPI.opened })
    }

    @Test func aShoppingAddLandsInUnsortedAndAFailedAddKeepsTheText() async {
        let model = today()
        await model.read()
        model.mode = .shopping
        #expect(model.shoppingCount.value == 7)

        model.typed = "umbrella stand"
        await model.add()
        #expect(model.addNote == "umbrella stand → Unsorted")
        #expect(model.shoppingCount.value == 8)

        await api.set(addsRefusedWith: (status: 400, detail: "A name is at most 200 characters."))
        model.typed = "a name the API refuses"
        await model.add()
        #expect(model.typed == "a name the API refuses")
        #expect(model.addRefusal == "A name is at most 200 characters.")
    }

    @Test func aTaskAddWaitsForACategoryAndTheNextOpenPicksItAgain() async {
        let model = today()
        await model.read()
        #expect(model.categories == ["Chore", "Computer", "Dingo", "Home"])

        model.typed = "Clean gutters"
        #expect(!model.canAdd)
        model.category = "Home"
        #expect(model.canAdd)
        await model.add()
        #expect(await api.createdTasks.map { [$0.name, $0.category] } == [["Clean gutters", "Home"]])
        #expect(model.addNote == "Clean gutters → Home")
        #expect(model.openTasksShown.map(\.name).last == "Clean gutters")

        let reopened = today()
        #expect(reopened.mode == .task)
        #expect(reopened.category == "Home")
        #expect(reopened.categories == ["Chore", "Computer", "Dingo", "Home"])
    }

    @Test func completingATaskMovesItToDoneTodayAndATapReopensIt() async throws {
        let model = today()
        await model.read()
        #expect(model.openTasksShown.map(\.name) == ["Bathe Dingo", "Trim Dingo Nails", "Unprogram Alexas"])

        let nails = model.openTasksShown[1]
        await model.complete(nails)
        #expect(model.openTasksShown.map(\.name) == ["Bathe Dingo", "Unprogram Alexas"])
        #expect(model.doneTasks.map(\.name) == ["Trim Dingo Nails"])
        #expect(model.undo.offer?.text == "Completed Trim Dingo Nails")

        await model.reopen(try #require(model.doneTasks.first))
        #expect(model.openTasksShown.map(\.name) == ["Bathe Dingo", "Trim Dingo Nails", "Unprogram Alexas"])
        #expect(model.doneTasks.isEmpty)
    }

    @Test func aHabitCheckedOffComesBackOnUndo() async throws {
        let model = today()
        await model.read()
        #expect(model.habitsDue.map(\.category) == ["Morning"])

        await model.check(try #require(model.habitsDue.first?.habits.first))
        #expect(model.habitsLeft == 0)
        #expect(model.habitsDone.map(\.name) == ["Journal"])
        #expect(model.undo.offer?.text == "Checked Journal")

        await model.undo.take()
        #expect(model.habitsLeft == 1)
        #expect(model.habitsDone.isEmpty)
    }

    @Test func comingUpMergesCountdownsAndEventsByWhenTheyFall() async throws {
        let transcoder = LifeDateTranscoder()
        await api.set(
            countdowns: [
                Countdown(dueDate: "2026-12-30", id: 1, name: "Renew passport"),
                Countdown(dueDate: "2026-12-20", id: 2, name: "Past due"),
            ],
            events: [
                // 19:00 at a Chicago venue is 20:00 in New York, on the 28th either way.
                Event(
                    attending: true, cost: 0, date: try transcoder.decode("2026-12-28T19:00:00"), id: 5, name: "Concert",
                    timezone: "America/Chicago", venue: "Hall"),
                Event(
                    attending: false, cost: 0, date: try transcoder.decode("2026-12-27T09:00:00"), id: 6, name: "Started already",
                    timezone: "America/New_York", venue: "Park"),
            ])
        let model = today()
        await model.read()
        #expect(model.comingUpRows.map(\.name) == ["Concert", "Renew passport"])
        #expect(model.comingUpRows.map { $0.whenText(today: model.today, calendar: calendar) } == ["Tomorrow", "3 days"])
    }
}
