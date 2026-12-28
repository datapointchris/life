import LifeKit
import SwiftUI

/// Today: the web page's add box, then its blocks for tasks, habits, the shopping count and what is coming up.
struct TodayView: View {
    @Environment(\.look) private var look
    let screens: LifeScreens
    let showShopping: () -> Void
    let showSettings: () -> Void

    private var model: TodayModel { screens.today }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    header
                    AddBox(model: model)
                    tasksBlock
                    habitsBlock
                    shoppingBlock
                    comingUpBlock
                }
                .padding()
            }
            .background(Color(look[.primaryDarker]))
            .refreshable { [screens] in await screens.refresh() }
            .safeAreaInset(edge: .bottom) { UndoBar(slot: screens.undo) }
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(for: TodayRoute.self) { _ in
                TasksView(model: screens.tasks, undo: screens.undo, zone: model.calendar.zone)
                    .onDisappear { Task { await screens.today.read() } }
            }
        }
    }

    private var header: some View {
        HStack(alignment: .firstTextBaseline) {
            Text("Today")
                .font(look.text(TypeSize.screen, bold: true, relativeTo: .largeTitle))
                .foregroundStyle(Color(look[.accentLight]))
            Text(Date.now.formatted(Date.FormatStyle(timeZone: model.calendar.zone).weekday(.abbreviated).month(.abbreviated).day()))
                .font(look.text(TypeSize.row))
                .foregroundStyle(Color(look.gray(400)))
            Spacer()
            Button(action: showSettings) {
                Image(systemName: "gearshape")
                    .frame(width: look.touchTarget, height: look.touchTarget)
            }
            .foregroundStyle(Color(look.gray(400)))
            .accessibilityLabel("Settings")
        }
    }

    private var tasksBlock: some View {
        Block(title: "Tasks", count: model.tasks.value.map { _ in "\(model.openTaskCount)" }) {
            ReadFailure(list: model.tasks, zone: model.calendar.zone)
            if model.tasks.value == nil {
                if model.tasks.isLoading { ProgressView() }
            } else if model.openTasksShown.isEmpty {
                EmptyLine("No open tasks")
            }
            ForEach(model.openTasksShown, id: \.id) { task in
                CheckRow(name: task.name, pinned: task.pinned) {
                    Task { await model.complete(task) }
                }
            }
            if model.openTaskCount > 0 {
                NavigationLink(value: TodayRoute.tasks) {
                    Text("show all \(model.openTaskCount) ›")
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(look[.accent]))
                        .frame(minHeight: look.touchTarget)
                }
            }
            if !model.doneTasks.isEmpty {
                Heading("Done today")
                ForEach(model.doneTasks) { done in
                    DoneRow(name: done.name, undoLabel: "Reopens it") {
                        Task { await model.reopen(done) }
                    }
                }
            }
            ActionFailure(text: model.actionFailure)
        }
    }

    private var habitsBlock: some View {
        Block(title: "Habits", count: model.habits.value.map { _ in "\(model.habitsLeft) left" }) {
            ReadFailure(list: model.habits, zone: model.calendar.zone)
            if model.habits.value == nil {
                if model.habits.isLoading { ProgressView() }
            } else if model.habitsDue.isEmpty {
                EmptyLine(model.habitsDone.isEmpty ? "No habits due" : "All done today")
            }
            ForEach(model.habitsDue) { group in
                Heading(group.category)
                ForEach(group.habits, id: \.id) { habit in
                    CheckRow(name: habit.name) {
                        Task { await model.check(habit) }
                    }
                }
            }
            if !model.habitsDone.isEmpty {
                Heading("Done today")
                ForEach(model.habitsDone, id: \.id) { completion in
                    DoneRow(name: completion.name, undoLabel: "Undoes it") {
                        Task { await model.uncheck(completion) }
                    }
                }
            }
            ActionFailure(text: model.habitFailure)
        }
    }

    private var shoppingBlock: some View {
        Button(action: showShopping) {
            HStack(alignment: .firstTextBaseline) {
                Text("SHOPPING")
                    .font(look.text(TypeSize.block, bold: true, relativeTo: .headline))
                    .foregroundStyle(Color(look[.accentLight]))
                Spacer()
                if model.shopping.list.value != nil {
                    Text("\(model.shopping.count) on the list ›")
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(look.gray(400)))
                } else if let failure = model.shopping.list.failure {
                    Text(failure)
                        .font(look.text(TypeSize.heading))
                        .foregroundStyle(Color(look[.error]))
                }
            }
            .padding(14)
            .frame(maxWidth: .infinity, minHeight: look.touchTarget, alignment: .leading)
            .raised()
        }
        .buttonStyle(.plain)
    }

    private var comingUpBlock: some View {
        Block(title: "Coming up") {
            ReadFailure(list: model.comingUp, zone: model.calendar.zone)
            if model.comingUp.value != nil, model.comingUpRows.isEmpty {
                EmptyLine("Nothing coming up")
            }
            ForEach(model.comingUpRows) { row in
                HStack(alignment: .firstTextBaseline) {
                    Image(systemName: row.kind == .event ? "calendar" : "hourglass")
                        .foregroundStyle(Color(row.attending ? look[.accent] : look.gray(400)))
                    Text(row.name)
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(look[.text]))
                    Spacer()
                    Text(row.whenText(today: model.today, calendar: model.calendar))
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(look.gray(400)))
                }
                .frame(minHeight: look.touchTarget)
            }
        }
    }
}

enum TodayRoute: Hashable {
    case tasks
}

/// A row done today, struck through, which a tap takes back.
struct DoneRow: View {
    @Environment(\.look) private var look
    let name: String
    let undoLabel: String
    let undo: () -> Void

    var body: some View {
        Button(action: undo) {
            HStack(spacing: 12) {
                Image(systemName: "checkmark.circle.fill")
                    .foregroundStyle(Color(look[.success]))
                Text(name)
                    .font(look.text(TypeSize.row))
                    .strikethrough()
                    .foregroundStyle(Color(look.gray(400)))
                Spacer()
                Image(systemName: "arrow.uturn.backward")
                    .foregroundStyle(Color(look.gray(400)))
            }
            .frame(minHeight: look.touchTarget)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityHint(undoLabel)
    }
}

/// The web page's add box: a Task or Shopping mode, the field, and in Task mode the category chips.
struct AddBox: View {
    @Environment(\.look) private var look
    @Bindable var model: TodayModel

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                ForEach(TodayModel.AddMode.allCases, id: \.self) { mode in
                    Chip(text: mode == .task ? "Task" : "Shopping", picked: model.mode == mode) {
                        model.mode = mode
                    }
                }
            }
            HStack(spacing: 8) {
                TextField(model.mode == .task ? "Add a task…" : "Add an item…", text: $model.typed)
                    .font(look.text(TypeSize.row))
                    .foregroundStyle(Color(look[.text]))
                    .submitLabel(.done)
                    .onSubmit { Task { await model.add() } }
                    .padding(.horizontal, 12)
                    .frame(minHeight: look.touchTarget)
                    .sunken(radius: Radius.small)
                Button {
                    Task { await model.add() }
                } label: {
                    Image(systemName: "plus")
                        .frame(width: look.touchTarget, height: look.touchTarget)
                }
                .disabled(!model.canAdd)
                .foregroundStyle(Color(model.canAdd ? look[.accent] : look.gray(600)))
                .raised(radius: Radius.small)
                .accessibilityLabel("Add")
            }
            if model.mode == .task {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(model.categories, id: \.self) { name in
                            Chip(text: name, picked: model.category == name) {
                                model.category = name
                            }
                        }
                    }
                    .padding(.vertical, 4)
                }
            }
            if let refusal = model.addRefusal {
                Text(refusal)
                    .font(look.text(TypeSize.heading, relativeTo: .footnote))
                    .foregroundStyle(Color(look[.error]))
            } else if let note = model.addNote {
                Text(note)
                    .font(look.text(TypeSize.heading, relativeTo: .footnote))
                    .foregroundStyle(Color(look.gray(400)))
            }
        }
    }
}

/// A pill that a tap picks: raised while unpicked, pressed in once picked.
struct Chip: View {
    @Environment(\.look) private var look
    let text: String
    let picked: Bool
    let pick: () -> Void

    var body: some View {
        Button(action: pick) {
            Text(text)
                .font(look.text(TypeSize.row, bold: picked))
                .foregroundStyle(Color(picked ? look[.accent] : look[.text]))
                .padding(.horizontal, 14)
                .frame(minHeight: look.touchTarget)
        }
        .buttonStyle(.plain)
        .modifier(ChipSurface(picked: picked))
        .accessibilityAddTraits(picked ? .isSelected : [])
    }
}

private struct ChipSurface: ViewModifier {
    let picked: Bool

    @ViewBuilder
    func body(content: Content) -> some View {
        if picked {
            content.sunken(radius: Radius.pill)
        } else {
            content.raised(radius: Radius.pill)
        }
    }
}
