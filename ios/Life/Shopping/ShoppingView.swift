import LifeKit
import SwiftAppKit
import SwiftUI

/// The shopping list as one list by section, each row checked off with a tap, and the add field at the bottom.
struct ShoppingView: View {
    @Environment(\.look) private var look
    @Bindable var model: ShoppingModel
    let undo: UndoSlot
    let zone: TimeZone

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                HStack(alignment: .firstTextBaseline) {
                    Text("Shopping")
                        .font(look.text(TypeSize.screen, bold: true, relativeTo: .largeTitle))
                        .foregroundStyle(Color(look[.accentLight]))
                    Spacer()
                    if model.list.value != nil {
                        Text("\(model.count)")
                            .font(look.text(TypeSize.block))
                            .foregroundStyle(Color(look.gray(400)))
                    }
                }
                ReadFailure(list: model.list, zone: zone)
                VStack(alignment: .leading, spacing: 0) {
                    if model.list.value == nil {
                        if model.list.isLoading { ProgressView() }
                    } else if model.groups.isEmpty {
                        EmptyLine("Nothing on the list")
                    }
                    ForEach(model.groups) { group in
                        Heading(group.name)
                        ForEach(group.items, id: \.id) { item in
                            CheckRow(name: item.name) {
                                Task { await model.checkOff(item) }
                            }
                            // A link inside the row's button would check the item off, so the note sits under it.
                            if let note = item.note, !note.isEmpty {
                                NoteText(note: note)
                                    .padding(.leading, 34)
                                    .padding(.bottom, 6)
                            }
                        }
                    }
                    ActionFailure(text: model.actionFailure)
                }
                .padding(14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .raised()
            }
            .padding()
        }
        .background(Color(look[.primaryDarker]))
        .refreshable { [model] in await model.read() }
        .safeAreaInset(edge: .bottom) {
            VStack(spacing: 8) {
                UndoBar(slot: undo)
                addField
            }
            .padding(.bottom, 8)
        }
    }

    private var addField: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                TextField("+ add an item", text: $model.typed)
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
            if let refusal = model.addRefusal {
                Text(refusal)
                    .font(look.text(TypeSize.heading, relativeTo: .footnote))
                    .foregroundStyle(Color(look[.error]))
            } else if let added = model.lastAdded {
                Text(added)
                    .font(look.text(TypeSize.heading, relativeTo: .footnote))
                    .foregroundStyle(Color(look.gray(400)))
            }
        }
        .padding(10)
        .background(Color(look[.primaryDarker]))
        .padding(.horizontal)
    }
}
