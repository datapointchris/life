import LifeKit
import SwiftAppKit
import SwiftUI

/// Every open task, in the order `life tasks list` prints, each completed with a tap.
struct TasksView: View {
    @Environment(\.look) private var look
    let model: TasksModel
    let undo: UndoSlot
    let zone: TimeZone

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                ReadFailure(list: model.list, zone: zone)
                if model.list.value == nil {
                    if model.list.isLoading { ProgressView() }
                } else if model.tasks.isEmpty {
                    EmptyLine("No open tasks")
                }
                ForEach(model.tasks, id: \.id) { task in
                    CheckRow(name: task.name, pinned: task.pinned) {
                        Task { await model.complete(task) }
                    } detail: {
                        Text(task.category)
                            .font(look.text(TypeSize.heading, relativeTo: .footnote))
                            .foregroundStyle(Color(look.gray(400)))
                    }
                }
                ActionFailure(text: model.actionFailure)
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .raised()
            .padding()
        }
        .background(Color(look[.primaryDarker]))
        .navigationTitle("Tasks")
        .toolbarBackground(Color(look[.primaryDarker]), for: .navigationBar)
        .task { [model] in await model.read() }
        .refreshable { [model] in await model.read() }
        .safeAreaInset(edge: .bottom) { UndoBar(slot: undo) }
    }
}
