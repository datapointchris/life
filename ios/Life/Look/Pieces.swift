import LifeKit
import SwiftUI

/// One row a tap checks off: the circle and the whole row take the tap, at life's touch target.
struct CheckRow<Detail: View>: View {
    @Environment(\.look) private var look
    let name: String
    var pinned = false
    let check: () -> Void
    @ViewBuilder var detail: () -> Detail

    @State private var checking = false

    var body: some View {
        Button {
            checking = true
            check()
        } label: {
            HStack(spacing: 12) {
                Circle()
                    .strokeBorder(Color(checking ? look[.success] : Look.Gray.g600.color), lineWidth: 2)
                    .frame(width: 22, height: 22)
                    .sunken(radius: 11)
                if pinned {
                    Image(systemName: "pin.fill")
                        .font(.caption)
                        .foregroundStyle(Color(look[.accent]))
                        .accessibilityLabel("Pinned")
                }
                VStack(alignment: .leading, spacing: 2) {
                    Text(name)
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(look[.text]))
                        .multilineTextAlignment(.leading)
                    detail()
                }
                Spacer(minLength: 0)
            }
            .frame(minHeight: look.touchTarget)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityHint("Checks it off")
    }
}

extension CheckRow where Detail == EmptyView {
    init(name: String, pinned: Bool = false, check: @escaping () -> Void) {
        self.init(name: name, pinned: pinned, check: check) { EmptyView() }
    }
}

/// One of the Today page's blocks: a heading in the accent's light shade, a count beside it, and its rows.
struct Block<Content: View>: View {
    @Environment(\.look) private var look
    let title: String
    var count: String?
    @ViewBuilder var content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(title.uppercased())
                    .font(look.text(TypeSize.block, bold: true, relativeTo: .headline))
                    .foregroundStyle(Color(look[.accentLight]))
                Spacer()
                if let count {
                    Text(count)
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(Look.Gray.g400.color))
                }
            }
            content()
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .raised()
    }
}

/// The italic gray line a block shows when it holds nothing, as every `{block}__empty` is on the web.
struct EmptyLine: View {
    @Environment(\.look) private var look
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(text)
            .font(look.text(TypeSize.row))
            .italic()
            .foregroundStyle(Color(Look.Gray.g500.color))
            .frame(minHeight: look.touchTarget, alignment: .leading)
    }
}

/// A section's small heading, in the web's gray caps.
struct Heading: View {
    @Environment(\.look) private var look
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(text.uppercased())
            .font(look.text(TypeSize.heading, bold: true, relativeTo: .caption))
            .foregroundStyle(Color(Look.Gray.g400.color))
            .padding(.top, 6)
    }
}

/// The line over a list whose latest read failed: why, and when the list shown was read.
struct ReadFailure<Value: Codable & Sendable>: View {
    @Environment(\.look) private var look
    let list: ShownList<Value>
    let zone: TimeZone

    var body: some View {
        if let failure = list.failure {
            VStack(alignment: .leading, spacing: 2) {
                Text("The read failed: \(failure)")
                    .foregroundStyle(Color(look[.error]))
                if let readAt = list.last?.readAt {
                    Text(
                        "Showing the list read \(readAt.formatted(Date.FormatStyle(date: .abbreviated, time: .shortened, timeZone: zone)))"
                    )
                    .foregroundStyle(Color(Look.Gray.g400.color))
                }
            }
            .font(look.text(TypeSize.heading, relativeTo: .footnote))
        }
    }
}

/// A failure beside a list's rows, such as a check-off the API refused.
struct ActionFailure: View {
    @Environment(\.look) private var look
    let text: String?

    var body: some View {
        if let text {
            Text(text)
                .font(look.text(TypeSize.heading, relativeTo: .footnote))
                .foregroundStyle(Color(look[.error]))
        }
    }
}

/// The bar that takes back the last check-off for a few seconds.
struct UndoBar: View {
    @Environment(\.look) private var look
    let slot: UndoSlot

    var body: some View {
        if let offer = slot.offer {
            HStack {
                Text(offer.text)
                    .font(look.text(TypeSize.row))
                    .foregroundStyle(Color(look[.text]))
                    .lineLimit(1)
                Spacer()
                Button("Undo") {
                    Task { await slot.take() }
                }
                .font(look.text(TypeSize.row, bold: true))
                .foregroundStyle(Color(look[.accent]))
                .frame(minWidth: look.touchTarget, minHeight: look.touchTarget)
            }
            .padding(.horizontal, 14)
            .raised(radius: Radius.pill)
            .padding(.horizontal)
            .transition(.move(edge: .bottom).combined(with: .opacity))
            .id(offer.id)
        }
    }
}

/// A note's text, with each link in it opening where it points.
struct NoteText: View {
    @Environment(\.look) private var look
    let note: String

    var body: some View {
        Text(attributed)
            .font(look.text(TypeSize.heading, relativeTo: .footnote))
            .foregroundStyle(Color(Look.Gray.g400.color))
            .tint(Color(look[.accentLight]))
    }

    private var attributed: AttributedString {
        var text = AttributedString()
        for part in noteParts(note) {
            switch part {
            case .text(let words):
                text += AttributedString(words)
            case .link(let label, let url):
                var link = AttributedString(label)
                link.link = url
                text += link
            }
        }
        return text
    }
}
